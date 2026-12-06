package stockgame

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var dlcProductName = regexp.MustCompile(`^(EP|SP)[1-9][0-9]*$`)

func isStockDLC(path string) bool {
	marker, err := os.Stat(filepath.Join(path, "Game", "Bin", "skuversion.txt"))
	if err != nil || !marker.Mode().IsRegular() {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(path, "GameData", "Shared", "Packages"))
	return err == nil && slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		name := strings.ToLower(entry.Name())
		return !entry.IsDir() && strings.HasPrefix(name, "fullbuild") && strings.HasSuffix(name, ".package")
	})
}

func ArchivePaths(root string) ([]string, error) {
	var paths []string
	for _, directory := range []string{filepath.Join("GameData", "Shared"), "Thumbnails"} {
		parent := filepath.Join(root, directory)
		err := filepath.WalkDir(parent, func(path string, entry os.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) && path == parent {
				return nil
			}
			if err != nil || entry.IsDir() {
				return err
			}
			extension := strings.ToLower(filepath.Ext(path))
			if extension != ".package" && (extension != ".world" || directory == "Thumbnails") {
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("redirected stock archive %s", path)
			}
			paths = append(paths, path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(paths)
	return paths, nil
}

// DLCArchivePaths lists the stock archives of products present on disk.
func DLCArchivePaths(game string) ([]string, error) {
	entries, err := os.ReadDir(game)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if !dlcProductName.MatchString(entry.Name()) {
			continue
		}
		product := filepath.Join(game, entry.Name())
		if !isStockDLC(product) {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("redirected stock product %s", product)
		}
		archives, err := ArchivePaths(product)
		if err != nil {
			return nil, err
		}
		paths = append(paths, archives...)
	}
	return paths, nil
}
