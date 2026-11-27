package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
)

type dlcArchive struct {
	Path       string `json:"path"`
	Source     string `json:"source"`
	Original   string `json:"original_sha256"`
	SHA        string `json:"sha256"`
	Thumbnails int    `json:"thumbnails"`
	UI         int    `json:"ui_pngs"`
}

type dlcArchiveSelection struct {
	path       string
	textures   map[[4]uint32]contextualTexture
	thumbnails int
}

var stockLotGrids = map[uint64]bool{
	0xc36e269b2f240b4a: true, // Diving
	0x74a05ff36d1b3a25: true, // Small houseboat
	0x5c3cef789a0c228d: true, // Medium houseboat
	0xe89a5034b7002dad: true, // Large houseboat
}

func dlcArchiveSelections(images []dlcTexture) ([]dlcArchiveSelection, error) {
	groups := make(map[string]*dlcArchiveSelection)
	for _, row := range images {
		if row.Kind != "thumbnail" && row.State == "identical" {
			continue
		}
		group := groups[row.Path]
		if group == nil {
			group = &dlcArchiveSelection{path: row.Path, textures: make(map[[4]uint32]contextualTexture)}
			groups[row.Path] = group
		}
		if _, duplicate := group.textures[row.key]; duplicate {
			return nil, fmt.Errorf("duplicate DLC PNG %s in %s", row.Key, row.Path)
		}
		grid := row.Path == "EP10/GameData/Shared/Packages/FullBuild_p19.package" &&
			row.key[0] == pngResource && row.key[1] == 0x90000000 &&
			stockLotGrids[uint64(row.key[2])<<32|uint64(row.key[3])]
		group.textures[row.key] = contextualTexture{row.Size, row.hash, grid}
		if row.Kind == "thumbnail" {
			group.thumbnails++
		}
	}
	ordered := make([]dlcArchiveSelection, 0, len(groups))
	for _, group := range groups {
		ordered = append(ordered, *group)
	}
	slices.SortFunc(ordered, func(a, b dlcArchiveSelection) int {
		if difference := len(b.textures) - len(a.textures); difference != 0 {
			return difference
		}
		if a.path < b.path {
			return -1
		}
		return 1
	})
	return ordered, nil
}

func archiveChecksum(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func stageDLCArchive(ctx context.Context, selection dlcArchiveSelection, game, cache, output string, originals archiveSources) (dlcArchive, error) {
	source := originals.source(game, filepath.Join(game, filepath.FromSlash(selection.path)))
	destination := filepath.Join(output, filepath.FromSlash(selection.path))
	original := sha256.New()
	err := replaceContextualTextures(ctx, source, destination, selection.textures, original, func(stock []byte, texture contextualTexture) ([]byte, error) {
		return scaledThumbnail(stock, texture.size, cache, texture.grid)
	})
	if err != nil {
		return dlcArchive{}, err
	}
	hash, err := archiveChecksum(destination)
	if err != nil {
		return dlcArchive{}, err
	}
	return dlcArchive{selection.path, destination, hex.EncodeToString(original.Sum(nil)), hash, selection.thumbnails, len(selection.textures) - selection.thumbnails}, nil
}

func writeArchiveReport(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeNewFile(path, data)
}

func stageDLCArchives(ctx context.Context, entries []dlcArchiveSelection, game, cache, output string, jobs int, originals archiveSources) ([]dlcArchive, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type completion struct {
		row dlcArchive
		err error
	}
	work := make(chan dlcArchiveSelection)
	results := make(chan completion)
	var workers sync.WaitGroup
	for range min(jobs, len(entries)) {
		workers.Go(func() {
			for entry := range work {
				row, err := stageDLCArchive(ctx, entry, game, cache, output, originals)
				results <- completion{row, err}
				if ctx.Err() != nil {
					return
				}
			}
		})
	}
	go func() {
		defer close(work)
		for _, entry := range entries {
			select {
			case work <- entry:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		workers.Wait()
		close(results)
	}()
	rows := make([]dlcArchive, 0, len(entries))
	var firstErr error
	for result := range results {
		if result.err != nil {
			if firstErr == nil {
				firstErr = result.err
				cancel()
			}
			continue
		}
		rows = append(rows, result.row)
		fmt.Printf("%d/%d staged %s (%d thumbnails, %d UI PNGs)\n", len(rows), len(entries),
			result.row.Path, result.row.Thumbnails, result.row.UI)
	}
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b dlcArchive) int {
		if a.Path < b.Path {
			return -1
		}
		return 1
	})
	return rows, nil
}

func runDLCArchiveBuild(args []string) error {
	flags := flag.NewFlagSet("build-dlc-archives", flag.ContinueOnError)
	game := flags.String("game", "", "stock Steam game directory")
	cache := flags.String("cache", "", "cached model thumbnail PNGs")
	output := flags.String("output", "", "new staging directory outside the game")
	base := flags.String("base-manifest", "", "manifest of the staged base profile")
	stock := flags.String("stock-exe", "", "verified stock executable for thumbnail type discovery")
	originalsPath := flags.String("originals", "", "verified stock archive sources")
	ui := flags.Bool("ui", true, "upscale add-on interface artwork")
	thumbnails := flags.Bool("thumbnails", true, "upscale add-on thumbnails")
	jobs := flags.Int("jobs", min(8, runtime.GOMAXPROCS(0)), "worker count for independent archives")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *game == "" || *cache == "" || *output == "" || *base == "" || *jobs < 1 || flags.NArg() != 0 {
		return fmt.Errorf("build-dlc-archives requires -game, -cache, -output and -base-manifest")
	}
	root, err := validateImageBuildPaths(*game, *cache, *output)
	if err != nil {
		return err
	}
	input, err := os.ReadFile(*base)
	if err != nil {
		return err
	}
	var manifest struct {
		Exe      struct{ Source string }
		Packages []struct{ Source string }
	}
	if err := json.Unmarshal(input, &manifest); err != nil {
		return err
	}
	overrides := make([]string, 0, len(manifest.Packages))
	for _, row := range manifest.Packages {
		overrides = append(overrides, row.Source)
	}
	fmt.Println("Scanning the installed DLC archives")
	if *stock == "" {
		*stock = filepath.Join(root, "Game", "Bin", "TS3W.exe")
	}
	originals, err := readArchiveSources(*originalsPath)
	if err != nil {
		return err
	}
	paths, images, err := scanDLCStock(root, *stock, originals, *ui, *thumbnails)
	if err != nil {
		return err
	}
	roles, err := collectDLCRoles(root, manifest.Exe.Source, paths, overrides, images, originals)
	if err != nil {
		return err
	}
	selection, err := dlcArchiveSelections(images)
	if err != nil {
		return err
	}
	if err := os.Mkdir(*output, 0755); err != nil {
		return err
	}
	if err := writeArchiveReport(filepath.Join(*output, "ui-roles.json"), roles); err != nil {
		return err
	}
	rows, err := stageDLCArchives(context.Background(), selection, root, *cache, *output, *jobs, originals)
	if err != nil {
		return err
	}
	return writeArchiveReport(filepath.Join(*output, "manifest.json"), struct {
		Archives []dlcArchive `json:"archives"`
	}{rows})
}

func validateImageBuildPaths(game, cache, output string) (string, error) {
	root, err := filepath.EvalSymlinks(game)
	if err != nil {
		return "", err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	for _, path := range []string{cache, filepath.Dir(output)} {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		resolved, err := filepath.EvalSymlinks(absolute)
		if err != nil {
			return "", err
		}
		if relative, err := filepath.Rel(root, resolved); err == nil && filepath.IsLocal(relative) {
			return "", fmt.Errorf("the cache and build must be outside the Steam game folder")
		}
	}
	return root, nil
}
