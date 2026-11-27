package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type dlcTexture struct {
	Path   string    `json:"path"`
	Key    string    `json:"key"`
	Kind   string    `json:"kind"`
	State  string    `json:"state"`
	Size   pngExtent `json:"pixels"`
	Digest string    `json:"sha256"`
	Tags   []string  `json:"tags,omitempty"`
	key    [4]uint32
	hash   [32]byte
}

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

func stockArchivePaths(root string) ([]string, error) {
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

func steamThumbnailTypes(exe string) (map[uint32]bool, error) {
	image, err := pe.Open(exe)
	if err != nil {
		return nil, err
	}
	defer image.Close()
	header, ok := image.OptionalHeader.(*pe.OptionalHeader32)
	const address = 0x1089780
	const size = 24 * 4
	if ok && image.Machine == pe.IMAGE_FILE_MACHINE_I386 {
		for _, name := range []string{".data", ".rdata"} {
			section := image.Section(name)
			if section == nil {
				continue
			}
			offset := int64(address) - int64(header.ImageBase) - int64(section.VirtualAddress)
			if offset < 0 || uint64(offset)+size > uint64(min(section.Size, section.VirtualSize)) {
				continue
			}
			var table [size]byte
			if _, err := section.ReadAt(table[:], offset); err != nil {
				return nil, err
			}
			kinds := map[uint32]bool{pngResource: true}
			for i := 0; i < len(table); i += 4 {
				base := binary.LittleEndian.Uint32(table[i:])
				if base == 0 || base%4 != 0 || kinds[base] {
					return nil, fmt.Errorf("invalid thumbnail family %#x", base)
				}
				for tier := range uint32(4) {
					kinds[base+tier] = true
				}
			}
			return kinds, nil
		}
	}
	return nil, fmt.Errorf("Steam thumbnail storage table not found")
}

func resourceKeyText(key [4]uint32) string {
	return fmt.Sprintf("%08x:%08x:%08x%08x", key[0], key[1], key[2], key[3])
}

func visitPackage(path string, visit func(*os.File, int64, packageEntry) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	entries, err := packageIndex(file)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := visit(file, info.Size(), entry); err != nil {
			return err
		}
	}
	return nil
}

func scanPNGResources(path string, kinds map[uint32]bool, filter func([4]uint32) bool, visit func([4]uint32, pngExtent, [32]byte)) error {
	return visitPackage(path, func(file *os.File, size int64, entry packageEntry) error {
		if !kinds[entry.key[0]] || entry.record[2] == math.MaxUint32 || !filter(entry.key) {
			return nil
		}
		data, err := readPackageResource(file, size, entry)
		if err != nil {
			return err
		}
		if extent, png := imageExtent(data); png {
			visit(entry.key, extent, sha256.Sum256(data))
		}
		return nil
	})
}

func scanDLCStock(game, stockExe string, originals archiveSources, ui, thumbnails bool) ([]string, []dlcTexture, error) {
	entries, err := os.ReadDir(game)
	if err != nil {
		return nil, nil, err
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
			return nil, nil, fmt.Errorf("redirected stock product %s", product)
		}
		archives, err := stockArchivePaths(product)
		if err != nil {
			return nil, nil, err
		}
		paths = append(paths, archives...)
	}
	if len(paths) == 0 {
		return nil, nil, nil
	}
	kinds, err := steamThumbnailTypes(stockExe)
	if err != nil {
		return nil, nil, err
	}
	if !ui {
		delete(kinds, pngResource)
	}
	if !thumbnails {
		kinds = map[uint32]bool{pngResource: ui}
	}
	keys := make(map[[4]uint32]bool)
	var images []dlcTexture
	for _, path := range paths {
		relative, err := filepath.Rel(game, path)
		if err != nil {
			return nil, nil, err
		}
		err = scanPNGResources(originals.source(game, path), kinds, func(_ [4]uint32) bool { return true }, func(key [4]uint32, size pngExtent, digest [32]byte) {
			kind := "thumbnail"
			if key[0] == pngResource {
				kind = "ui_png"
			}
			keys[key] = true
			images = append(images, dlcTexture{Path: filepath.ToSlash(relative), Key: resourceKeyText(key), Kind: kind,
				Size: size, Digest: hex.EncodeToString(digest[:]), key: key, hash: digest})
		})
		if err != nil {
			return nil, nil, fmt.Errorf("scan %s: %w", path, err)
		}
	}
	stock, err := stockArchivePaths(game)
	if err != nil {
		return nil, nil, err
	}
	uiArchives, err := filepath.Glob(filepath.Join(game, "Game", "Bin", "UI", "*.package"))
	if err != nil {
		return nil, nil, err
	}
	hashes := make(map[[4]uint32]map[[32]byte]bool)
	for _, path := range append(stock, uiArchives...) {
		err := scanPNGResources(originals.source(game, path), kinds, func(key [4]uint32) bool { return keys[key] }, func(key [4]uint32, _ pngExtent, digest [32]byte) {
			if hashes[key] == nil {
				hashes[key] = make(map[[32]byte]bool)
			}
			hashes[key][digest] = true
		})
		if err != nil {
			return nil, nil, fmt.Errorf("compare stock %s: %w", path, err)
		}
	}
	for i := range images {
		row := &images[i]
		switch variants := hashes[row.key]; {
		case variants[row.hash]:
			row.State = "identical"
		case len(variants) != 0:
			row.State = "changed"
		default:
			row.State = "new"
		}
	}
	return paths, images, nil
}

func collectAtlasRoles(data []byte, pages, tiles map[[4]uint32]bool) error {
	if len(data) < 8 {
		return fmt.Errorf("short UITX header")
	}
	order := binary.LittleEndian
	pageCount, tileCount := uint64(order.Uint32(data)), uint64(order.Uint32(data[4:]))
	start := 8 + 16*pageCount
	if start+48*tileCount != uint64(len(data)) {
		return fmt.Errorf("invalid UITX page or tile count")
	}
	readKey := func(p []byte) [4]uint32 {
		return [4]uint32{order.Uint32(p[8:]), order.Uint32(p[12:]), order.Uint32(p[4:]), order.Uint32(p)}
	}
	pageKeys := make(map[[4]uint32]bool, pageCount)
	for at := uint64(8); at < start; at += 16 {
		key := readKey(data[at:])
		if key[0] != pngResource {
			return fmt.Errorf("UITX page is not PNG")
		}
		pageKeys[key], pages[key] = true, true
	}
	for at := start; at < uint64(len(data)); at += 48 {
		if !pageKeys[readKey(data[at+16:])] {
			return fmt.Errorf("UITX references a page outside its table")
		}
		tiles[readKey(data[at:])] = true
	}
	return nil
}

func collectMaskRoles(data []byte, masks map[string]bool) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		tag, ok := token.(xml.StartElement)
		if !ok || tag.Name.Local != "prop" {
			continue
		}
		var name, key string
		for _, attr := range tag.Attr {
			switch attr.Name.Local {
			case "name":
				name = attr.Value
			case "key":
				key = attr.Value
			}
		}
		if (name == "HitMask" || name == "DrawMask") && key != "" {
			masks[strings.ToLower(key)] = true
		}
	}
}
