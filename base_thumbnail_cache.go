package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type stockThumbnailProfile struct {
	Bundled     map[string]string               `json:"bundled"`
	Archives    map[string]string               `json:"archives"`
	Records     map[string]map[string]pngExtent `json:"records"`
	Context     []string                        `json:"context"`
	BundledKeys int                             `json:"bundled_keys"`
	Packages    map[string]int                  `json:"packages"`
}

type thumbnailPackage struct {
	Path     string `json:"path"`
	Source   string `json:"source"`
	SHA      string `json:"sha256"`
	Priority int    `json:"priority"`
}

func parseResourceKey(value string) ([4]uint32, error) {
	parts := strings.Split(value, ":")
	if len(parts) == 3 {
		kind, kindErr := strconv.ParseUint(parts[0], 16, 32)
		group, groupErr := strconv.ParseUint(parts[1], 16, 32)
		instance, instErr := strconv.ParseUint(parts[2], 16, 64)
		if kindErr == nil && groupErr == nil && instErr == nil {
			return [4]uint32{uint32(kind), uint32(group), uint32(instance >> 32), uint32(instance)}, nil
		}
	}
	return [4]uint32{}, fmt.Errorf("invalid resource key %q", value)
}

func stockPath(game, path string) (string, error) {
	name, err := filepath.Localize(path)
	if err != nil || !fs.ValidPath(path) || path == "." {
		return "", fmt.Errorf("invalid stock asset path %s", path)
	}
	source, err := filepath.EvalSymlinks(filepath.Join(game, name))
	if err != nil {
		return "", err
	}
	if relative, err := filepath.Rel(game, source); err != nil || !filepath.IsLocal(relative) {
		return "", fmt.Errorf("stock asset escaped the game root: %s", path)
	}
	return source, nil
}

func prepareStockThumbPackage(game, cache, destination string, sources []string, expected map[[4]uint32]pngExtent, originals archiveSources) (map[[4]uint32]bool, error) {
	type stockEntry struct {
		source   *os.File
		fileSize int64
		resource packageEntry
	}
	catalog := make(map[[4]uint32]stockEntry)
	var opened []*os.File
	defer func() {
		for _, file := range opened {
			file.Close()
		}
	}()
	for _, path := range sources {
		source, err := stockPath(game, path)
		if err != nil {
			return nil, err
		}
		file, err := os.Open(originals.source(game, source))
		if err != nil {
			return nil, err
		}
		opened = append(opened, file)
		info, err := file.Stat()
		if err != nil {
			return nil, err
		}
		entries, err := packageIndex(file)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.record[2] == math.MaxUint32 {
				continue
			}
			_, needed := expected[entry.key]
			if !needed && expected != nil {
				continue
			}
			if previous, found := catalog[entry.key]; found {
				now, err := readPackageResource(file, info.Size(), entry)
				if err != nil {
					return nil, err
				}
				before, err := readPackageResource(previous.source, previous.fileSize, previous.resource)
				if err != nil {
					return nil, err
				}
				if layoutDigest(now) != layoutDigest(before) {
					return nil, fmt.Errorf("distinct stock thumbnails share key %s", resourceKeyText(entry.key))
				}
			}
			catalog[entry.key] = stockEntry{file, info.Size(), entry}
		}
	}
	if len(catalog) == 0 || expected != nil && len(catalog) != len(expected) {
		return nil, fmt.Errorf("missing stock thumbnail resources for %s", destination)
	}
	keys := slices.SortedFunc(maps.Keys(catalog), func(a, b [4]uint32) int { return slices.Compare(a[:], b[:]) })
	load := func(key [4]uint32) ([]byte, error) {
		entry := catalog[key]
		stock, err := readPackageResource(entry.source, entry.fileSize, entry.resource)
		if err != nil {
			return nil, err
		}
		size, valid := imageExtent(stock)
		if !valid || expected != nil && expected[key] != size {
			return nil, fmt.Errorf("unexpected stock dimensions")
		}
		return scaledThumbnail(stock, size, cache, false)
	}
	err := writeTexturePackage(destination, func(add func([4]uint32, []byte) error) error {
		return writePreparedTextures(keys, add, func(key [4]uint32) ([4]uint32, []byte, error) {
			data, err := load(key)
			if err != nil {
				err = fmt.Errorf("%s: %w", resourceKeyText(key), err)
			}
			return key, data, err
		})
	})
	if err != nil {
		return nil, err
	}
	seen := make(map[[4]uint32]bool, len(keys))
	for _, key := range keys {
		seen[key] = true
	}
	return seen, nil
}

func buildCachedBaseThumbnails(game, cache, output string, profile stockThumbnailProfile, originals archiveSources) error {
	checksums := maps.Clone(profile.Bundled)
	maps.Copy(checksums, profile.Archives)
	for name, expected := range checksums {
		path, err := stockPath(game, name)
		if err != nil {
			return err
		}
		hash, err := archiveChecksum(originals.source(game, path))
		if err != nil {
			return err
		}
		if hash != expected {
			return fmt.Errorf("stock thumbnail archive differs from the verified Steam file: %s", name)
		}
	}

	const bundled = "Overrides/TS3-UI-Shipped-Thumbnail-Model.package"
	const shared = "Overrides/TS3-UI-Shared-Archive-Thumbnail-Model.package"
	packages := make([]thumbnailPackage, 0, 2)
	buildPackage := func(name string, sources []string, keys map[[4]uint32]pngExtent) (map[[4]uint32]bool, error) {
		path := filepath.Join(output, "packages", filepath.FromSlash(name))
		selected, err := prepareStockThumbPackage(game, cache, path, sources, keys, originals)
		if err != nil {
			return nil, err
		}
		sum, err := archiveChecksum(path)
		if err != nil {
			return nil, err
		}
		packages = append(packages, thumbnailPackage{name, path, sum, profile.Packages[name]})
		fmt.Printf("%s: %d cached thumbnails\n", filepath.Base(name), len(selected))
		return selected, nil
	}
	bundledKeys, err := buildPackage(bundled, slices.Sorted(maps.Keys(profile.Bundled)), nil)
	if err != nil {
		return err
	}
	if len(bundledKeys) != profile.BundledKeys {
		return fmt.Errorf("the bundled thumbnail selection changed")
	}
	sharedKeys := make(map[[4]uint32]pngExtent)
	var sharedSources []string
	for name, rows := range profile.Records {
		if slices.Contains(profile.Context, name) {
			continue
		}
		sharedSources = append(sharedSources, name)
		for value, size := range rows {
			key, err := parseResourceKey(value)
			if err != nil {
				return err
			}
			if previous, found := sharedKeys[key]; bundledKeys[key] || found && previous != size {
				return fmt.Errorf("conflicting base thumbnail selection for %s", value)
			}
			sharedKeys[key] = size
		}
	}
	slices.Sort(sharedSources)
	if _, err := buildPackage(shared, sharedSources, sharedKeys); err != nil {
		return err
	}

	archives := make([]dlcArchive, 0, len(profile.Context))
	for _, name := range profile.Context {
		expected := make(map[[4]uint32]pngExtent)
		for value, size := range profile.Records[name] {
			key, err := parseResourceKey(value)
			if err != nil {
				return err
			}
			expected[key] = size
		}
		source, err := stockPath(game, name)
		if err != nil {
			return err
		}
		textures := make(map[[4]uint32]contextualTexture, len(expected))
		err = scanPNGResources(originals.source(game, source), steamBaseKinds(expected), func(key [4]uint32) bool {
			_, selected := expected[key]
			return selected
		}, func(key [4]uint32, extent pngExtent, hash [32]byte) {
			if expected[key] == extent {
				textures[key] = contextualTexture{size: extent, sha: hash}
			}
		})
		if err != nil {
			return err
		}
		if len(textures) != len(expected) {
			return fmt.Errorf("the contextual thumbnail selection changed for %s", name)
		}
		row, err := stageDLCArchive(context.Background(), dlcArchiveSelection{name, textures, len(textures)}, game, cache, filepath.Join(output, "archives"), originals)
		if err != nil {
			return err
		}
		archives = append(archives, row)
	}
	return writeArchiveReport(filepath.Join(output, "manifest.json"), struct {
		Packages []thumbnailPackage `json:"packages"`
		Archives []dlcArchive       `json:"archives"`
	}{packages, archives})
}

func steamBaseKinds(keys map[[4]uint32]pngExtent) map[uint32]bool {
	kinds := make(map[uint32]bool)
	for key := range keys {
		kinds[key[0]] = true
	}
	return kinds
}

func runBaseThumbnailCacheBuild(args []string) error {
	flags := flag.NewFlagSet("build-base-thumbnails", flag.ContinueOnError)
	game := flags.String("game", "", "stock Steam game directory")
	cache := flags.String("cache", "", "cached model thumbnail PNGs")
	output := flags.String("output", "", "new staging directory outside the game")
	profile := flags.String("profile", "", "audited base thumbnail profile")
	originalsPath := flags.String("originals", "", "verified stock archive sources")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *game == "" || *cache == "" || *output == "" || *profile == "" || flags.NArg() != 0 {
		return fmt.Errorf("build-base-thumbnails requires -game, -cache, -output and -profile")
	}
	root, err := validateImageBuildPaths(*game, *cache, *output)
	if err != nil {
		return err
	}
	file, err := os.Open(*profile)
	if err != nil {
		return err
	}
	defer file.Close()
	stream, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer stream.Close()
	var inputs stockThumbnailProfile
	if err := json.NewDecoder(stream).Decode(&inputs); err != nil {
		return err
	}
	originals, err := readArchiveSources(*originalsPath)
	if err != nil {
		return err
	}
	if err := os.Mkdir(*output, 0755); err != nil {
		return err
	}
	return buildCachedBaseThumbnails(root, *cache, *output, inputs, originals)
}
