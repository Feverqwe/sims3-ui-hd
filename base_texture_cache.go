package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sync"
)

type textureRecipe struct {
	Key         string            `json:"key"`
	Source      string            `json:"source"`
	Path        string            `json:"path"`
	Priority    int               `json:"priority"`
	Stock       string            `json:"stock"`
	Pixels      pngExtent         `json:"pixels"`
	Mask        string            `json:"hit_mask"`
	Alpha       json.RawMessage   `json:"alpha"`
	Coverage    string            `json:"coverage"`
	EdgePadding bool              `json:"edge_padding"`
	Tiles       [][4]int          `json:"tiles"`
	Edges       []json.RawMessage `json:"edges"`
	raw         json.RawMessage
}

type textureLayers struct {
	mu      sync.Mutex
	sources map[string]layoutSource
	game    string
}

func (layers *textureLayers) close() {
	for _, source := range layers.sources {
		source.file.Close()
	}
}

func (layers *textureLayers) source(path string) (layoutSource, error) {
	layers.mu.Lock()
	defer layers.mu.Unlock()
	source, found := layers.sources[path]
	if found {
		return source, nil
	}
	full, err := stockPath(layers.game, path)
	if err != nil {
		return layoutSource{}, err
	}
	source, err = openLayoutSource(full)
	if err == nil {
		layers.sources[path] = source
	}
	return source, err
}

func (layers *textureLayers) payload(path, stockHash string, key [4]uint32) ([]byte, error) {
	source, err := layers.source(path)
	if err != nil {
		return nil, err
	}
	entry, found := source.index[key]
	if !found {
		return nil, fmt.Errorf("missing stock texture %s in %s", resourceKeyText(key), path)
	}
	data, err := readPackageResource(source.file, source.size, entry)
	if err != nil {
		return nil, err
	}
	if layoutDigest(data) != stockHash {
		return nil, fmt.Errorf("stock texture changed at %s in %s", resourceKeyText(key), path)
	}
	return data, nil
}

func readTextureRecipes(name string) ([]textureRecipe, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return decodeTextureRecipes(file)
}

func decodeTextureRecipes(input io.Reader) ([]textureRecipe, error) {
	reader, err := gzip.NewReader(input)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var rows []json.RawMessage
	if err := json.NewDecoder(reader).Decode(&rows); err != nil {
		return nil, err
	}
	result := make([]textureRecipe, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal(row, &result[i]); err != nil {
			return nil, err
		}
		result[i].raw = row
	}
	return result, nil
}

func decodeTexture(data []byte) (*image.NRGBA, error) {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if straight, ok := decoded.(*image.NRGBA); ok {
		return straight, nil
	}
	result := image.NewNRGBA(decoded.Bounds())
	for y := range result.Rect.Dy() {
		for x := range result.Rect.Dx() {
			result.SetNRGBA(x, y, color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA))
		}
	}
	return result, nil
}

func atlasRecipeKey(row json.RawMessage) string {
	// The released profile already has sorted keys. Match the existing
	// cache's JSON representation by expanding only structural separators.
	var canonical bytes.Buffer
	var quoted, escaped bool
	for _, char := range bytes.TrimSpace(row) {
		if !quoted && (char == ' ' || char == '\t' || char == '\r' || char == '\n') {
			continue
		}
		canonical.WriteByte(char)
		if quoted {
			if escaped {
				escaped = false
			} else if char == '\\' {
				escaped = true
			} else if char == '"' {
				quoted = false
			}
		} else if char == '"' {
			quoted = true
		} else if char == ',' || char == ':' {
			canonical.WriteByte(' ')
		}
	}
	return "atlas-v1:" + layoutDigest(canonical.Bytes())
}

func coverageBitmap(encoded string, width, height int) ([]byte, error) {
	if encoded == "" {
		return nil, nil
	}
	input, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	stream, err := zlib.NewReader(bytes.NewReader(input))
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	expected := int64((width+7)/8) * int64(height)
	mask, err := io.ReadAll(io.LimitReader(stream, expected+1))
	if err != nil {
		return nil, err
	}
	if int64(len(mask)) != expected {
		return nil, fmt.Errorf("invalid texture coverage dimensions")
	}
	return mask, nil
}

func checkTextureCoverage(img *image.NRGBA, mask []byte) error {
	if len(mask) == 0 {
		return nil
	}
	width := img.Rect.Dx()
	for y := range img.Rect.Dy() {
		for x := range width {
			on := mask[y*((width+7)/8)+x/8]&(128>>(x%8)) != 0
			if (img.Pix[img.PixOffset(x, y)+3] != 0) != on {
				return fmt.Errorf("cached texture changes coverage at (%d,%d)", x, y)
			}
		}
	}
	return nil
}

func standaloneTextureCache(original *image.NRGBA, cache, digest string) ([]byte, *image.NRGBA, error) {
	size := pngExtent{uint32(original.Rect.Dx() * 2), uint32(original.Rect.Dy() * 2)}
	hash, err := hex.DecodeString(digest)
	if err != nil {
		return nil, nil, err
	}
	path := thumbnailCachePath(cache, "standalone-v1", hash)
	bitmap, img, err := cachedPNG(path, size)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, textureCacheMiss{}
	}
	if err != nil {
		return nil, nil, err
	}
	alpha := resampleBytes(textureAlpha(original), original.Rect.Dx(), original.Rect.Dy(), int(size[0]), int(size[1]), 1, lanczosSample)
	for i, expected := range alpha {
		if img.Pix[4*i+3] != expected {
			return nil, nil, fmt.Errorf("cached texture changes stock alpha: %s", path)
		}
	}
	return bitmap, img, nil
}

func rebuildHitMask(stock, cached *image.NRGBA, tab bool) error {
	if tab {
		bottom := 0
		for y := range stock.Rect.Dy() {
			for x := range stock.Rect.Dx() {
				if stock.Pix[stock.PixOffset(x, y)+3] != 0 {
					bottom = y + 1
					break
				}
			}
		}
		if bottom == 0 || bottom == stock.Rect.Dy() {
			return fmt.Errorf("invalid stock active tab bottom margin")
		}
		top := max(0, 2*(bottom-2))
		restored := resampleTexture(stock, cached.Rect.Dx(), cached.Rect.Dy(), bilinearSample)
		draw.Draw(cached, image.Rect(0, top, cached.Rect.Dx(), cached.Rect.Dy()), restored, image.Pt(0, top), draw.Src)
	}
	for y := range cached.Rect.Dy() {
		for x := range cached.Rect.Dx() {
			alpha := &cached.Pix[cached.PixOffset(x, y)+3]
			solid := stock.Pix[stock.PixOffset(x/2, y/2)+3] >= 128
			if solid && *alpha < 128 {
				*alpha = 128
			}
			if !solid && *alpha >= 128 {
				*alpha = 127
			}
		}
	}
	return nil
}

func cachedTexturePayload(row textureRecipe, stock []byte, cache string, atlas bool) ([]byte, error) {
	original, err := decodeTexture(stock)
	if err != nil {
		return nil, err
	}
	size := pngExtent{uint32(original.Rect.Dx() * 2), uint32(original.Rect.Dy() * 2)}
	if row.Mask == "nearest" {
		return encodeThumbnail(resampleTexture(original, int(size[0]), int(size[1]), nearestSample))
	}
	if !atlas && len(row.Alpha) == 0 {
		data, img, err := standaloneTextureCache(original, cache, row.Stock)
		if err != nil || row.Mask == "" {
			return data, err
		}
		if row.Mask != "coverage" && row.Mask != "tab-coverage" {
			return nil, fmt.Errorf("unknown mask recipe %s", row.Mask)
		}
		if err := rebuildHitMask(original, img, row.Mask == "tab-coverage"); err != nil {
			return nil, err
		}
		return encodeThumbnail(img)
	}
	if size != (pngExtent{row.Pixels[0] * 2, row.Pixels[1] * 2}) {
		return nil, fmt.Errorf("stock dimensions changed for texture %s", row.Key)
	}
	mask, err := coverageBitmap(row.Coverage, int(size[0]), int(size[1]))
	if err != nil {
		return nil, err
	}
	digest, err := hex.DecodeString(row.Stock)
	if err != nil {
		return nil, err
	}
	var recipe string
	if atlas {
		recipe = atlasRecipeKey(row.raw)
	} else {
		var alpha string
		if err := json.Unmarshal(row.Alpha, &alpha); err != nil || row.EdgePadding != (len(mask) != 0) ||
			alpha != "flat" && alpha != "color" {
			return nil, fmt.Errorf("invalid artwork recipe for %s", row.Key)
		}
		recipe = "artwork-v2:" + alpha + ":" + layoutDigest(mask)
	}
	data, img, err := cachedPNG(thumbnailCachePath(cache, recipe, digest), size)
	if errors.Is(err, os.ErrNotExist) && atlas && len(mask) == 0 && len(row.Edges) == 0 {
		var alpha []json.RawMessage
		if decodeErr := json.Unmarshal(row.Alpha, &alpha); decodeErr != nil {
			return nil, decodeErr
		}
		if len(alpha) == 0 {
			img, err = assembleCachedAtlas(original, row.Tiles, filepath.Join(cache, "tiles"))
			if err == nil {
				return encodeThumbnail(img)
			}
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, textureCacheMiss{}
	}
	if err != nil {
		return nil, err
	}
	if err := checkTextureCoverage(img, mask); err != nil {
		return nil, err
	}
	return data, nil
}

type textureLayer struct {
	path     string
	priority int
}

func buildTextureLayers(output string, rows []textureRecipe, load func(textureRecipe, [4]uint32) ([]byte, error)) error {
	var order []textureLayer
	layers := make(map[textureLayer][]textureRecipe)
	for _, row := range rows {
		path, err := filepath.Localize(row.Path)
		if err != nil || filepath.Ext(path) != ".package" {
			return fmt.Errorf("invalid texture package path %s", row.Path)
		}
		id := textureLayer{row.Path, row.Priority}
		if _, found := layers[id]; !found {
			order = append(order, id)
		}
		layers[id] = append(layers[id], row)
	}
	if len(order) == 0 {
		return fmt.Errorf("empty texture profile")
	}
	packages := make([]thumbnailPackage, 0, len(layers))
	for _, id := range order {
		target := filepath.Join(output, filepath.FromSlash(id.path))
		err := writeTexturePackage(target, func(add func([4]uint32, []byte) error) error {
			return writePreparedTextures(layers[id], add, func(row textureRecipe) ([4]uint32, []byte, error) {
				key, err := parseResourceKey(row.Key)
				if err != nil || key[0] != pngResource {
					return key, nil, fmt.Errorf("invalid PNG resource key %s", row.Key)
				}
				data, err := load(row, key)
				if err != nil {
					err = fmt.Errorf("%s: %w", row.Key, err)
				}
				return key, data, err
			})
		})
		if err != nil {
			return err
		}
		sum, err := archiveChecksum(target)
		if err != nil {
			return err
		}
		packages = append(packages, thumbnailPackage{id.path, target, sum, id.priority})
	}
	return writeArchiveReport(filepath.Join(output, "manifest.json"), struct {
		Packages []thumbnailPackage `json:"packages"`
	}{packages})
}

func runTextureCacheBuild(args []string) error {
	flags := flag.NewFlagSet("build-cached-textures", flag.ContinueOnError)
	game := flags.String("game", "", "stock Steam game directory")
	cache := flags.String("cache", "", "cached textures")
	output := flags.String("output", "", "new staging directory outside the game")
	profile := flags.String("profile", "", "audited texture profile")
	atlas := flags.Bool("atlas", false, "build atlas texture layers")
	special := flags.Bool("special", false, "build specialized texture layers")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *game == "" || *cache == "" || *output == "" || *profile == "" || *special && *atlas || flags.NArg() != 0 {
		return fmt.Errorf("build-cached-textures requires -game, -cache, -output and -profile")
	}
	root, err := validateImageBuildPaths(*game, *cache, *output)
	if err != nil {
		return err
	}
	if err := os.Mkdir(*output, 0755); err != nil {
		return err
	}
	sources := textureLayers{game: root, sources: make(map[string]layoutSource)}
	defer sources.close()
	if *special {
		return buildSpecialCachedTextures(*output, *profile, *cache, &sources)
	}
	rows, err := readTextureRecipes(*profile)
	if err != nil {
		return err
	}
	return buildTextureLayers(*output, rows, func(row textureRecipe, key [4]uint32) ([]byte, error) {
		if *atlas {
			if key[1] != textureDensityGroup {
				return nil, fmt.Errorf("invalid atlas texture group for %s", row.Key)
			}
			key[1] = 0
		}
		data, err := sources.payload(row.Source, row.Stock, key)
		if err != nil {
			return nil, err
		}
		return cachedTexturePayload(row, data, *cache, *atlas)
	})
}
