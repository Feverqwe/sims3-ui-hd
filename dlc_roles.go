package main

import (
	"debug/pe"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
)

func existingTextureDensity(executable string) (map[groupedPNGKey]pngExtent, error) {
	image, err := pe.Open(executable)
	if err != nil {
		return nil, err
	}
	defer image.Close()
	registry := make(map[groupedPNGKey]pngExtent)
	for _, table := range []struct {
		name  string
		width uint64
	}{
		{".hdkeys", 16},
		{groupedSection, 20},
	} {
		section := image.Section(table.name)
		if section == nil {
			continue
		}
		data, err := section.Data()
		if err != nil {
			return nil, err
		}
		length := uint64(section.VirtualSize)
		if length < 4 || length > uint64(len(data)) {
			return nil, fmt.Errorf("malformed texture density section %s", table.name)
		}
		order := binary.LittleEndian
		count := uint64(order.Uint32(data))
		end := 4 + count*table.width
		grouped := table.name == groupedSection
		if !grouped && end != length || grouped && (end >= length || count == 0) {
			return nil, fmt.Errorf("malformed texture density table %s", table.name)
		}
		for at := uint64(4); at < end; at += table.width {
			var group uint32
			record := data[at : at+table.width]
			if grouped {
				group = order.Uint32(record)
				record = record[4:]
			}
			key := groupedPNGKey{group, order.Uint64(record)}
			size := pngExtent{order.Uint32(record[8:]), order.Uint32(record[12:])}
			_, duplicate := registry[key]
			if duplicate || grouped && (group == 0 || group == textureDensityGroup || size[0] == 0 ||
				size[1] == 0 || size[0]%2 != 0 || size[1]%2 != 0) {
				return nil, fmt.Errorf("invalid texture density table entry in %s", table.name)
			}
			registry[key] = size
		}
	}
	return registry, nil
}

type dlcRoles struct {
	LayoutCount int            `json:"layout_count"`
	Counts      map[string]int `json:"counts"`
	Rows        []dlcTexture   `json:"rows"`
}

func collectDLCRoles(game, executable string, archives, overrides []string, images []dlcTexture, originals archiveSources) (dlcRoles, error) {
	result := dlcRoles{Counts: map[string]int{}, Rows: []dlcTexture{}}
	sizes := make(map[[4]uint32]pngExtent)
	for _, row := range images {
		if row.Kind == "ui_png" && row.State != "identical" {
			result.Rows = append(result.Rows, row)
			sizes[row.key] = pngExtent{row.Size[0] * 2, row.Size[1] * 2}
		}
	}
	if len(result.Rows) == 0 {
		return result, nil
	}
	density, err := existingTextureDensity(executable)
	if err != nil {
		return result, err
	}
	const atlasType = 0x2f7d0008
	pages, tiles, aliases, doubleStock := map[[4]uint32]bool{}, map[[4]uint32]bool{}, map[[4]uint32]bool{}, map[[4]uint32]bool{}
	masks := make(map[string]bool)
	stock := map[string]bool{filepath.Join(game, "Game", "Bin", "UI", "UI.package"): true}
	for _, pattern := range []string{"GameData/Shared/Packages/FullBuild*.package",
		"GameData/Shared/Packages/DeltaBuild*.package", "GameData/Shared/DeltaPackages/*/*.package"} {
		paths, err := filepath.Glob(filepath.Join(game, filepath.FromSlash(pattern)))
		if err != nil {
			return result, err
		}
		for _, path := range paths {
			stock[path] = true
		}
	}
	var paths []string
	for _, path := range archives {
		stock[path] = true
	}
	for path := range stock {
		paths = append(paths, path)
	}
	override := make(map[string]bool, len(overrides))
	for _, path := range overrides {
		override[path] = true
		if !stock[path] {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	for _, path := range paths {
		err := visitPackage(originals.source(game, path), func(file *os.File, size int64, entry packageEntry) error {
			key := entry.key
			extent, candidate := sizes[key]
			if candidate && override[path] {
				aliases[key] = true
			}
			if entry.record[2] == math.MaxUint32 || key[0] != atlasType && key[0] != layoutResource && !(stock[path] && candidate) {
				return nil
			}
			data, err := readPackageResource(file, size, entry)
			if err != nil {
				return err
			}
			switch key[0] {
			case atlasType:
				return collectAtlasRoles(data, pages, tiles)
			case layoutResource:
				result.LayoutCount++
				return collectMaskRoles(data, masks)
			default:
				if found, ok := imageExtent(data); ok && found == extent {
					doubleStock[key] = true
				}
			}
			return nil
		})
		if err != nil {
			return result, fmt.Errorf("inspect UI roles in %s: %w", path, err)
		}
	}
	for i := range result.Rows {
		row := &result.Rows[i]
		key, base := row.key, row.key
		base[1] = 0
		for _, kind := range []struct {
			tag  string
			keys map[[4]uint32]bool
		}{
			{"atlas_page", pages}, {"atlas_tile", tiles}, {"active_override", aliases},
		} {
			if kind.keys[key] || kind.keys[base] {
				row.Tags = append(row.Tags, kind.tag)
			}
		}
		if tiles[key] {
			row.Tags = append(row.Tags, "exact_atlas_tile")
		}
		if masks[row.Key] || masks[resourceKeyText(base)] {
			row.Tags = append(row.Tags, "mask")
		}
		binding := groupedPNGKey{key[1], uint64(key[2])<<32 | uint64(key[3])}
		if size, found := density[binding]; found && size != sizes[key] {
			row.Tags = append(row.Tags, "density_conflict")
		}
		if doubleStock[key] {
			row.Tags = append(row.Tags, "density_conflict")
		}
		for _, tag := range row.Tags {
			switch tag {
			case "mask", "atlas_page", "active_override", "density_conflict":
				return result, fmt.Errorf("UI PNG %s in %s requires a separate build rule (%s)", row.Key, row.Path, tag)
			}
			result.Counts[tag]++
		}
		if len(row.Tags) == 0 {
			result.Counts["standalone"]++
		}
	}
	return result, nil
}
