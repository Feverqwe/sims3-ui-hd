package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Feverqwe/sims3-ui-hd/internal/profilepatch"
)

type layoutProfileRow struct {
	Key      string `json:"key"`
	Source   string `json:"source"`
	Patch    string `json:"patch"`
	Stock    string `json:"stock_sha256"`
	SHA      string `json:"sha256"`
	Priority int    `json:"priority"`
}

type layoutSource struct {
	file  *os.File
	size  int64
	index map[[4]uint32]packageEntry
}

func layoutKey(value string) ([4]uint32, error) {
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return [4]uint32{}, fmt.Errorf("invalid layout resource key %q", value)
	}
	kind, err := strconv.ParseUint(parts[0], 16, 32)
	if err != nil || (kind != layoutResource && kind != styleResource && kind != 0x00b2d882 && kind != 0x2f7d0008) {
		return [4]uint32{}, fmt.Errorf("invalid layout resource type %q", value)
	}
	group, groupErr := strconv.ParseUint(parts[1], 16, 32)
	instance, instanceErr := strconv.ParseUint(parts[2], 16, 64)
	if groupErr != nil || instanceErr != nil {
		return [4]uint32{}, fmt.Errorf("invalid layout resource key %q", value)
	}
	return [4]uint32{uint32(kind), uint32(group), uint32(instance >> 32), uint32(instance)}, nil
}

func openLayoutSource(path string) (source layoutSource, err error) {
	source.file, err = os.Open(path)
	if err != nil {
		return layoutSource{}, err
	}
	defer func() {
		if err != nil {
			source.file.Close()
		}
	}()
	info, err := source.file.Stat()
	if err != nil {
		return source, err
	}
	entries, err := packageIndex(source.file)
	if err != nil {
		return source, err
	}
	source.size = info.Size()
	source.index = make(map[[4]uint32]packageEntry, len(entries))
	for _, entry := range entries {
		if entry.record[2] != 0xffffffff {
			source.index[entry.key] = entry
		}
	}
	return source, nil
}

func layoutDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func buildLayoutLayers(game, output string, release []byte, scale string) error {
	var masks *compactMaskSources
	if scale == "1.5" {
		var err error
		masks, err = newCompactMaskSources(game)
		if err != nil {
			return err
		}
		defer masks.stock.close()
	}
	bundle, err := zip.NewReader(bytes.NewReader(release), int64(len(release)))
	if err != nil {
		return err
	}
	manifest, err := fs.ReadFile(bundle, "manifest.json")
	if err != nil {
		return err
	}
	rows := []layoutProfileRow{}
	if err := json.Unmarshal(manifest, &rows); err != nil {
		return err
	}
	sources := map[string]layoutSource{}
	defer func() {
		for _, source := range sources {
			source.file.Close()
		}
	}()
	groups := map[int][]uiResource{}
	seen := make(map[[4]uint32]bool, len(rows))
	for _, row := range rows {
		key, err := layoutKey(row.Key)
		if err != nil {
			return err
		}
		if seen[key] || row.Priority < 0 || row.Priority > 65535 {
			return fmt.Errorf("invalid priority or duplicate layout key %s", row.Key)
		}
		seen[key] = true
		source, ok := sources[row.Source]
		if !ok {
			name, err := filepath.Localize(row.Source)
			if err != nil {
				return err
			}
			source, err = openLayoutSource(filepath.Join(game, name))
			if err != nil {
				return fmt.Errorf("%s: %w", row.Source, err)
			}
			sources[row.Source] = source
		}
		entry, ok := source.index[key]
		if !ok {
			return fmt.Errorf("missing stock resource %s in %s", row.Key, row.Source)
		}
		data, err := readPackageResource(source.file, source.size, entry)
		if err != nil {
			return err
		}
		if layoutDigest(data) != row.Stock {
			return fmt.Errorf("stock layout %s differs in %s", row.Key, row.Source)
		}
		stock := data
		if row.Patch != "" {
			delta, err := fs.ReadFile(bundle, row.Patch)
			if err != nil {
				return err
			}
			data, err = profilepatch.Apply(data, delta)
			if err != nil {
				return fmt.Errorf("%s: %w", row.Key, err)
			}
		}
		if layoutDigest(data) != row.SHA {
			return fmt.Errorf("rebuilt layout %s differs from the verified profile", row.Key)
		}
		if scale == "1.5" {
			switch key[0] {
			case layoutResource:
				data, err = scaleLayoutGeometry(key, stock, data, masks)
				if err != nil {
					return fmt.Errorf("scaling layout %s: %w", row.Key, err)
				}
			case styleResource:
				data = scaleTextStyle(data)
			}
		}
		groups[row.Priority] = append(groups[row.Priority], uiResource{key: key, data: data})
	}
	if len(groups) == 0 {
		return fmt.Errorf("empty layout profile")
	}
	priorities := make([]int, 0, len(groups))
	for priority := range groups {
		priorities = append(priorities, priority)
	}
	slices.Sort(priorities)
	if err := os.Mkdir(output, 0755); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(output, "Overrides"), 0755); err != nil {
		return err
	}
	type layer struct {
		Path     string `json:"path"`
		Source   string `json:"source"`
		SHA      string `json:"sha256"`
		Priority int    `json:"priority"`
	}
	layers := make([]layer, 0, len(groups))
	for _, priority := range priorities {
		name := fmt.Sprintf("Overrides/TS3-UI-Layout-%d.package", priority)
		file := filepath.Join(output, filepath.FromSlash(name))
		contents := uiPackage(groups[priority])
		if err := writeNewFile(file, contents); err != nil {
			return err
		}
		layers = append(layers, layer{Path: name, Source: file, SHA: layoutDigest(contents), Priority: priority})
	}
	serialized, err := json.Marshal(struct {
		Packages []layer `json:"packages"`
	}{Packages: layers})
	if err != nil {
		return err
	}
	if err := writeNewFile(filepath.Join(output, "manifest.json"), serialized); err != nil {
		return err
	}
	fmt.Printf("Built %d layout resources for scale %s at %d priorities\n", len(rows), scale, len(groups))
	return nil
}

func runBuildLayoutProfile(args []string) error {
	flags := flag.NewFlagSet("build-layout-profile", flag.ContinueOnError)
	game := flags.String("game", "", "stock Steam installation")
	output := flags.String("output", "", "new layout staging directory")
	scale := flags.String("ui-scale", "2", "interface scale (1.5 or 2)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *game == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("build-layout-profile requires -game and -output")
	}
	if *scale != "2" && *scale != "1.5" {
		return fmt.Errorf("unsupported interface scale %q", *scale)
	}
	release, err := installerInputs.ReadFile("installer/layout-profile.zip")
	if err != nil {
		return err
	}
	stage, err := filepath.Abs(*output)
	if err != nil {
		return err
	}
	return buildLayoutLayers(*game, stage, release, *scale)
}
