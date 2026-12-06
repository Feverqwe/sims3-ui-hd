package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
)

type compactMaskSources struct {
	stock   textureLayers
	doubled map[string]bool
	special map[string]pngExtent
}

func newCompactMaskSources(game string) (*compactMaskSources, error) {
	masks := &compactMaskSources{
		stock:   textureLayers{game: game, sources: make(map[string]layoutSource)},
		doubled: make(map[string]bool),
		special: make(map[string]pngExtent),
	}
	priorities := make(map[string]int)
	for _, profile := range []string{"standalone-texture-profile.json.gz", "hit-mask-profile.json.gz"} {
		data, err := installerInputs.ReadFile("installer/" + profile)
		if err != nil {
			return nil, err
		}
		textures, err := decodeTextureRecipes(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", profile, err)
		}
		for _, texture := range textures {
			masks.doubled[texture.Key] = true
			priorities[texture.Key] = max(priorities[texture.Key], texture.Priority)
		}
	}
	data, err := installerInputs.ReadFile("installer/special-texture-profile.zip")
	if err != nil {
		return nil, err
	}
	bundle, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	manifest, err := fs.ReadFile(bundle, "manifest.json")
	if err != nil {
		return nil, err
	}
	var textures []textureRecipe
	if err := json.Unmarshal(manifest, &textures); err != nil {
		return nil, err
	}
	for _, texture := range textures {
		if priority, ok := priorities[texture.Key]; !ok || texture.Priority > priority {
			delete(masks.doubled, texture.Key)
			masks.special[texture.Key] = texture.Pixels
			priorities[texture.Key] = texture.Priority
		}
	}
	return masks, nil
}

func (masks *compactMaskSources) isDoubled(name string) (bool, error) {
	if doubled, found := masks.doubled[name]; found {
		return doubled, nil
	}
	physical, found := masks.special[name]
	if !found {
		return false, nil
	}
	key, err := parseResourceKey(name)
	if err != nil {
		return false, err
	}
	// An alias can be generated from an atlas crop. Compare the output extent
	// with the standalone PNG loaded under the original hit-mask key.
	for _, path := range [...]string{
		"Game/Bin/UI/UI.package",
		"GameData/Shared/Packages/DeltaBuild0.package",
		"GameData/Shared/Packages/FullBuild0.package",
	} {
		source, err := masks.stock.source(path)
		if err != nil {
			return false, err
		}
		entry, found := source.index[key]
		if !found {
			continue
		}
		data, err := readPackageResource(source.file, source.size, entry)
		if err != nil {
			return false, err
		}
		size, valid := imageExtent(data)
		masks.doubled[name] = valid && physical == (pngExtent{size[0] * 2, size[1] * 2})
		return masks.doubled[name], nil
	}
	masks.doubled[name] = false
	return false, nil
}
