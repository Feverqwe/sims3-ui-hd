package setup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	version     = "1.67.2.024037"
	configStart = "# BEGIN The Sims 3 UI HD"
	configEnd   = "# END The Sims 3 UI HD"
)

var (
	productName = regexp.MustCompile(`^(EP|SP)[1-9][0-9]*$`)
	pathPart    = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]*$`)
)

type artifact struct {
	Source   string `json:"source"`
	Path     string `json:"path"`
	SHA      string `json:"sha256"`
	Original string `json:"original_sha256"`
	Priority int    `json:"priority"`
}

type manifest struct {
	Exe           artifact                `json:"exe"`
	Packages      []artifact              `json:"packages"`
	Archives      []artifact              `json:"contextual_archives"`
	DXVK          *artifact               `json:"dxvk,omitempty"`
	WaterRoute    *artifact               `json:"water_route,omitempty"`
	RegionalRoute *regionalRouteArtifacts `json:"regional_route,omitempty"`
}

type transfer struct {
	source, target, expected, sha string
	preserve                      string
	restore                       bool
	data                          []byte
}

type plan struct {
	transfers []transfer
	omitted   int
}

func gameVersion(game string) error {
	if game == "" {
		return errors.New("select the Steam game folder")
	}
	data, err := os.ReadFile(filepath.Join(game, "Game", "Bin", "skuversion.txt"))
	if err != nil {
		return fmt.Errorf("could not read the game's version: %w", err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimPrefix(line, "\ufeff"), "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "GameVersion") && strings.TrimSpace(value) == version {
			return nil
		}
	}
	return fmt.Errorf("expected the Steam Windows version %s", version)
}

func checksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func optionalChecksum(path string) (string, error) {
	sum, err := checksum(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return sum, err
}

func validHash(sum string) bool {
	_, err := hex.DecodeString(sum)
	return err == nil && len(sum) == 64 && sum == strings.ToLower(sum)
}

func localPath(name string) (string, error) {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:\"<>|?*\x00") {
		return "", fmt.Errorf("invalid relative path %q", name)
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.HasSuffix(part, ".") || strings.TrimSpace(part) != part {
			return "", fmt.Errorf("invalid relative path %q", name)
		}
	}
	return filepath.Localize(name)
}

// Accept existing directories redirected by Windows, but reject links that
// would move a prepared file or a destination outside the selected root.
func within(root, name string) (string, error) {
	local, err := localPath(name)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(root, local)
	for parent := candidate; parent != root; parent = filepath.Dir(parent) {
		if _, err := os.Lstat(parent); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return "", err
		}
		resolved, err := filepath.EvalSymlinks(parent)
		if err != nil {
			return "", err
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || !filepath.IsLocal(relative) {
			return "", fmt.Errorf("path escapes the selected folder: %s", name)
		}
		break
	}
	return candidate, nil
}

func archiveProduct(name string) (string, bool) {
	parts := strings.Split(name, "/")
	product := ""
	if productName.MatchString(parts[0]) {
		product = parts[0]
		parts = parts[1:]
	}
	local := strings.Join(parts, "/")
	ext := strings.ToLower(path.Ext(local))
	return product, strings.HasPrefix(local, "GameData/Shared/") && (ext == ".package" || ext == ".world") ||
		strings.HasPrefix(local, "Thumbnails/") && ext == ".package"
}

func installedProduct(game, product string) bool {
	dir := filepath.Join(game, product)
	marker, err := os.Stat(filepath.Join(dir, "Game", "Bin", "skuversion.txt"))
	if err != nil || !marker.Mode().IsRegular() {
		return false
	}
	entries, err := os.ReadDir(filepath.Join(dir, "GameData", "Shared", "Packages"))
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		name := strings.ToLower(entry.Name())
		return !entry.IsDir() && strings.HasPrefix(name, "fullbuild") && strings.HasSuffix(name, ".package")
	})
}

func mergeConfig(original []byte, packages []artifact) ([]byte, error) {
	if bytes.IndexByte(original, 0) >= 0 {
		return nil, errors.New("Resource.cfg must use a text encoding without NUL bytes")
	}
	var block strings.Builder
	block.WriteString(configStart + "\r\n")
	slices.SortStableFunc(packages, func(a, b artifact) int { return a.Priority - b.Priority })
	for index, row := range packages {
		if index == 0 || packages[index-1].Priority != row.Priority {
			fmt.Fprintf(&block, "Priority %d\r\n", row.Priority)
		}
		fmt.Fprintf(&block, "PackedFile %s/%s\r\n", modFolder, row.Path)
	}
	block.WriteString(configEnd + "\r\n")
	text := string(original)
	start, stop := strings.Index(text, configStart), strings.Index(text, configEnd)
	if start >= 0 || stop >= 0 {
		if start < 0 || stop < start || text[start:stop+len(configEnd)] != strings.TrimSpace(block.String()) {
			return nil, errors.New("Resource.cfg has different Sims 3 UI HD entries")
		}
		return original, nil
	}
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(strings.TrimPrefix(line, "\ufeff"))
		if len(fields) < 2 || !strings.EqualFold(fields[0], "PackedFile") {
			continue
		}
		pattern := strings.ReplaceAll(strings.ToLower(strings.Trim(fields[1], "\"")), "\\", "/")
		for _, row := range packages {
			if matches, _ := path.Match(pattern, "sims3uihd/"+strings.ToLower(row.Path)); matches {
				return nil, fmt.Errorf("Resource.cfg already loads the installer folder through %q", fields[1])
			}
		}
	}
	if len(original) != 0 && !bytes.HasSuffix(original, []byte("\n")) {
		text += "\r\n"
	}
	return []byte(text + block.String()), nil
}

func buildPlan(game, profile, build, stockExe string, files manifest) (plan, error) {
	mods := filepath.Join(profile, "Mods")
	result := plan{}
	routing, err := planRoutingLibraries(game, build, manifest{}, files)
	if err != nil {
		return plan{}, err
	}
	result.transfers = append(result.transfers, routing...)
	targets := map[string]bool{}
	collect := func(row artifact, root, name string) error {
		source, err := within(build, row.Source)
		if err != nil {
			return err
		}
		target, err := within(root, name)
		if err != nil {
			return err
		}
		targetKey := strings.ToLower(target)
		if targets[targetKey] || !validHash(row.SHA) || (row.Original != "" && !validHash(row.Original)) {
			return fmt.Errorf("invalid hash or duplicate destination for %s", name)
		}
		targets[targetKey] = true
		observed, err := optionalChecksum(target)
		if err != nil {
			return err
		}
		if observed == row.SHA {
			return nil
		}
		if observed != row.Original {
			return fmt.Errorf("%s differs from the required original. Verify the game files in Steam or select a clean mod profile", name)
		}
		result.transfers = append(result.transfers, transfer{source: source, target: target, expected: observed, sha: row.SHA})
		return nil
	}
	files.Exe.Original = stockExe
	if err := collect(files.Exe, game, "Game/Bin/TS3W.exe"); err != nil {
		return plan{}, err
	}
	for _, row := range files.Archives {
		product, valid := archiveProduct(row.Path)
		if !valid || !validHash(row.Original) {
			return plan{}, fmt.Errorf("invalid contextual archive %q", row.Path)
		}
		if product != "" && !installedProduct(game, product) {
			result.omitted++
			continue
		}
		if err := collect(row, game, row.Path); err != nil {
			return plan{}, err
		}
	}
	for _, row := range files.Packages {
		invalidParts := slices.ContainsFunc(strings.Split(row.Path, "/"), func(part string) bool {
			return !pathPart.MatchString(part)
		})
		if invalidParts || !strings.Contains(row.Path, "/") || !strings.EqualFold(path.Ext(row.Path), ".package") || row.Priority < 0 || row.Priority > 65535 {
			return plan{}, fmt.Errorf("invalid package destination or priority: %q", row.Path)
		}
		row.Original = ""
		if err := collect(row, mods, modFolder+"/"+row.Path); err != nil {
			return plan{}, err
		}
	}
	if len(files.Packages) == 0 {
		return result, nil
	}
	config, err := within(mods, "Resource.cfg")
	if err != nil {
		return plan{}, err
	}
	previous, err := os.ReadFile(config)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return plan{}, err
	}
	expected := ""
	if err == nil {
		expected = fmt.Sprintf("%x", sha256.Sum256(previous))
	}
	next, err := mergeConfig(previous, files.Packages)
	if err != nil {
		return plan{}, err
	}
	if !bytes.Equal(previous, next) {
		result.transfers = append(result.transfers, transfer{target: config, expected: expected,
			sha: fmt.Sprintf("%x", sha256.Sum256(next)), data: next})
	}
	return result, nil
}
