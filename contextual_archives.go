package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"math"
	"math/bits"
	"os"
	"path/filepath"
)

// archiveSources maps installer-owned archives to their verified stock originals.
type archiveSources map[string]string

func readArchiveSources(path string) (archiveSources, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sources archiveSources
	if err := json.Unmarshal(data, &sources); err != nil {
		return nil, err
	}
	return sources, nil
}

func (sources archiveSources) source(game, path string) string {
	relative, err := filepath.Rel(game, path)
	if err == nil {
		if original, ok := sources[filepath.ToSlash(relative)]; ok {
			return original
		}
	}
	return path
}

type contextualTexture struct {
	size pngExtent
	sha  [32]byte
	grid bool
}

func replaceContextualTextures(
	ctx context.Context, source, destination string, selected map[[4]uint32]contextualTexture,
	original hash.Hash,
	transform func(stock []byte, texture contextualTexture) ([]byte, error),
) error {
	stock, err := os.Open(source)
	if err != nil {
		return err
	}
	defer stock.Close()
	entries, err := packageIndex(stock)
	if err != nil {
		return err
	}
	info, err := stock.Stat()
	if err != nil {
		return err
	}

	order := binary.LittleEndian
	var header [dbpfHeaderSize]byte
	if _, err := stock.ReadAt(header[:], 0); err != nil {
		return err
	}
	indexAt := int64(order.Uint32(header[64:]))
	indexSize := int64(order.Uint32(header[44:]))
	if indexAt+indexSize != info.Size() || indexAt < dbpfHeaderSize || !nonemptyArchiveSelection(entries, selected) {
		return fmt.Errorf("expected exact stock resource keys and an index at the end of %s", source)
	}
	records := make([]byte, indexSize)
	if _, err := stock.ReadAt(records, indexAt); err != nil {
		return err
	}
	shared := bits.OnesCount32(order.Uint32(records))
	first := 4 + 4*shared
	recordSize := 32 - 4*shared
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	pending, err := os.CreateTemp(filepath.Dir(destination), ".dbpf-*")
	if err != nil {
		return err
	}
	temporary := pending.Name()
	defer func() {
		pending.Close()
		os.Remove(temporary)
	}()
	if _, err := pending.Write(header[:]); err != nil {
		return err
	}
	original.Write(header[:])
	bodySize := indexAt - dbpfHeaderSize
	body := io.NewSectionReader(stock, dbpfHeaderSize, bodySize)
	buffer := make([]byte, max(1, min(bodySize, 1<<20)))
	copied, err := io.CopyBuffer(io.MultiWriter(pending, original), body, buffer)
	if err != nil {
		return err
	}
	if copied != bodySize {
		return io.ErrUnexpectedEOF
	}
	original.Write(records)

	position := indexAt
	updated := make(map[int][32]byte, len(selected))
	for i, entry := range entries {
		texture, replace := selected[entry.key]
		if !replace {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		payload, err := readPackageResource(stock, info.Size(), entry)
		if err != nil {
			return err
		}
		extent, valid := imageExtent(payload)
		if !valid || extent != texture.size || sha256.Sum256(payload) != texture.sha {
			return fmt.Errorf("stock PNG changed at %08x in %s", entry.key, source)
		}
		data, err := transform(payload, texture)
		if err != nil {
			return err
		}
		extent, valid = imageExtent(data)
		if !valid || extent != (pngExtent{texture.size[0] * 2, texture.size[1] * 2}) {
			return fmt.Errorf("expected ×2 PNG at %08x in %s", entry.key, source)
		}
		end := position + int64(len(data))
		if len(data) > math.MaxInt32 || end+indexSize > math.MaxUint32 {
			return fmt.Errorf("DBPF resource or file offset limit exceeded in %s", source)
		}
		fields := records[first+(i+1)*recordSize-16:]
		order.PutUint32(fields, uint32(position))
		order.PutUint32(fields[4:], uint32(len(data))|0x80000000)
		order.PutUint32(fields[8:], uint32(len(data)))
		order.PutUint16(fields[12:], 0)
		if _, err := pending.Write(data); err != nil {
			return err
		}
		position = end
		updated[i] = sha256.Sum256(data)
	}
	if _, err := pending.Write(records); err != nil {
		return err
	}
	order.PutUint32(header[64:], uint32(position))
	if _, err := pending.WriteAt(header[:], 0); err != nil {
		return err
	}
	if err := verifyContextualArchive(pending, entries, updated, position+indexSize); err != nil {
		return err
	}
	if err := pending.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, destination)
}

func nonemptyArchiveSelection(entries []packageEntry, selected map[[4]uint32]contextualTexture) bool {
	if len(selected) == 0 {
		return false
	}
	keys := make(map[[4]uint32]struct{}, len(entries))
	found := 0
	for _, entry := range entries {
		if _, duplicate := keys[entry.key]; duplicate {
			return false
		}
		keys[entry.key] = struct{}{}
		if _, ok := selected[entry.key]; ok && entry.record[2] != math.MaxUint32 {
			found++
		}
	}
	return found == len(selected)
}

func verifyContextualArchive(file *os.File, original []packageEntry, updated map[int][32]byte, size int64) error {
	records, err := packageIndex(file)
	if err != nil {
		return err
	}
	if len(records) != len(original) {
		return fmt.Errorf("contextual archive changed the number of stock resources")
	}
	for i, entry := range records {
		if entry.key != original[i].key {
			return fmt.Errorf("contextual archive changed stock key %08x", original[i].key)
		}
		expected, replaced := updated[i]
		if !replaced {
			if entry != original[i] {
				return fmt.Errorf("contextual archive changed the stock index record for %08x", entry.key)
			}
			continue
		}
		data, err := readPackageResource(file, size, entry)
		if err != nil {
			return err
		}
		actual := sha256.Sum256(data)
		if actual != expected {
			return fmt.Errorf("contextual archive PNG differs at %08x", entry.key)
		}
	}
	return nil
}
