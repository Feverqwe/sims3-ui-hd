package setup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const textureArchivePrefix = "Sims3UIHD-Textures-v1/"
const maxArchivedTexture = 64 << 20

var (
	cachePNG         = regexp.MustCompile(`^[0-9a-f]{64}\.png$`)
	cacheFolders     = []string{"thumbnails", "standalone", "standalone/by-resource", "artwork", "atlas", "atlas/tiles", "world-previews"}
	resourceCachePNG = regexp.MustCompile(`^[A-Za-z0-9_-]{0,100}-[0-9a-f]{16}(?:-[0-9a-f]{8})?\.png$`)
	worldCachePNG    = regexp.MustCompile(`^world-preview-[0-9a-f]{64}\.png$`)
)

func cacheTextureName(name string) bool {
	switch path.Dir(name) {
	case "thumbnails", "standalone", "artwork", "atlas", "atlas/tiles":
		return cachePNG.MatchString(path.Base(name)) && path.Clean(name) == name
	case "standalone/by-resource":
		return resourceCachePNG.MatchString(path.Base(name)) && path.Clean(name) == name
	case "world-previews":
		return worldCachePNG.MatchString(path.Base(name)) && path.Clean(name) == name
	}
	return false
}

func archiveProgress(report func(event), done, total int) {
	if done == total || done%128 == 0 {
		report(event{Type: "count", Value: done, Total: total})
	}
}

func exportTextures(ctx context.Context, cache, archive string, report func(event)) error {
	root, err := os.OpenRoot(cache)
	if err != nil {
		return err
	}
	defer root.Close()
	var names []string
	for _, folder := range cacheFolders {
		entries, err := fs.ReadDir(root.FS(), folder)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := folder + "/" + entry.Name()
			if entry.Type().IsRegular() && cacheTextureName(name) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return errors.New("the selected cache contains no textures to export")
	}

	pending, err := os.CreateTemp(filepath.Dir(archive), ".sims3uihd-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(pending.Name())
	defer pending.Close()
	writer := zip.NewWriter(pending)
	archiveProgress(report, 0, len(names))
	for i, name := range names {
		if err := addArchivedTexture(ctx, root, writer, name); err != nil {
			return fmt.Errorf("export %s: %w", name, err)
		}
		archiveProgress(report, i+1, len(names))
	}
	if err := errors.Join(writer.Close(), pending.Close(), ctx.Err()); err != nil {
		return err
	}
	return publishTextureArchive(pending.Name(), archive)
}

func addArchivedTexture(ctx context.Context, root *os.Root, writer *zip.Writer, name string) error {
	input, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxArchivedTexture {
		return errors.New("invalid texture file")
	}
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: textureArchivePrefix + name, Method: zip.Store})
	if err != nil {
		return err
	}
	size, err := io.Copy(entry, io.LimitReader(contextReader{ctx, input}, info.Size()+1))
	if err == nil && size != info.Size() {
		return errors.New("the texture changed during export")
	}
	return err
}

func importTextures(ctx context.Context, cache, archive string, report func(event)) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	if len(reader.File) == 0 {
		return errors.New("the texture archive contains no files")
	}
	seen := make(map[string]bool, len(reader.File))
	for _, file := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, prefixed := strings.CutPrefix(file.Name, textureArchivePrefix)
		folded := strings.ToLower(name)
		if !prefixed || !cacheTextureName(name) || seen[folded] || !file.Mode().IsRegular() ||
			file.UncompressedSize64 == 0 || file.UncompressedSize64 > maxArchivedTexture {
			return fmt.Errorf("invalid texture archive entry %q", file.Name)
		}
		seen[folded] = true
	}
	if err := os.MkdirAll(cache, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(cache)
	if err != nil {
		return err
	}
	defer root.Close()
	archiveProgress(report, 0, len(reader.File))
	for i, file := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.FromSlash(strings.TrimPrefix(file.Name, textureArchivePrefix))
		if err := importArchivedTexture(ctx, root, name, file); err != nil {
			return fmt.Errorf("import %s: %w", name, err)
		}
		archiveProgress(report, i+1, len(reader.File))
	}
	return ctx.Err()
}

func importArchivedTexture(ctx context.Context, root *os.Root, name string, entry *zip.File) error {
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("the cache entry is not a regular file")
		}
		// Import fills missing entries and preserves local cache files.
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	r, err := entry.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx, r}, int64(entry.UncompressedSize64)+1))
	if err != nil {
		return err
	}
	if uint64(len(data)) != entry.UncompressedSize64 {
		return errors.New("incorrect texture size")
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if uint64(config.Width)*uint64(config.Height) > 64<<20 {
		return errors.New("texture image is too large")
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		return err
	}
	if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}

	staged := ".texture-import-" + rand.Text()
	f, err := root.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(staged)
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close(), ctx.Err()); err != nil {
		return err
	}
	return root.Link(staged, name)
}
