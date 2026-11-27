package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
)

func writePreparedTextures[T any](rows []T, add func([4]uint32, []byte) error, prepare func(T) ([4]uint32, []byte, error)) error {
	// Bound the amount of prepared PNG data in memory and preserve package order.
	workers := min(8, runtime.GOMAXPROCS(0))
	type result struct {
		key  [4]uint32
		data []byte
		err  error
	}
	for batch := range slices.Chunk(rows, workers*2) {
		results := make([]result, len(batch))
		var ready sync.WaitGroup
		for lane := range min(workers, len(batch)) {
			ready.Go(func() {
				for i := lane; i < len(batch); i += workers {
					results[i].key, results[i].data, results[i].err = prepare(batch[i])
					if results[i].err != nil {
						return
					}
				}
			})
		}
		ready.Wait()
		for _, row := range results {
			if row.err != nil {
				return row.err
			}
			if err := add(row.key, row.data); err != nil {
				return err
			}
		}
	}
	return nil
}

type texturePackageWriter struct {
	data     *bufio.Writer
	entries  []packageEntry
	keys     map[[4]uint32]bool
	position int64
}

func (w *texturePackageWriter) add(key [4]uint32, data []byte) error {
	if w.keys[key] {
		return fmt.Errorf("duplicate package texture %s", resourceKeyText(key))
	}
	size := int64(len(data))
	indexSize := 4 + 32*(int64(len(w.entries))+1)
	if size > math.MaxInt32 || w.position+size+indexSize > math.MaxUint32 {
		return fmt.Errorf("DBPF texture or index exceeds file size limit")
	}
	entry := packageEntry{key, [4]uint32{uint32(w.position), uint32(size) | 0x80000000, uint32(size), 0x00010000}}
	if _, err := w.data.Write(data); err != nil {
		return err
	}
	w.position += size
	w.entries = append(w.entries, entry)
	w.keys[key] = true
	return nil
}

func writeTexturePackage(path string, generate func(add func([4]uint32, []byte) error) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".textures-*")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer func() {
		file.Close()
		os.Remove(temporary)
	}()
	if _, err := file.Seek(dbpfHeaderSize, io.SeekStart); err != nil {
		return err
	}
	writer := texturePackageWriter{data: bufio.NewWriterSize(file, 256<<10), position: dbpfHeaderSize, keys: make(map[[4]uint32]bool)}
	if err := generate(writer.add); err != nil {
		return err
	}
	if err := writer.data.Flush(); err != nil {
		return err
	}
	order := binary.LittleEndian
	index := make([]byte, 4, 4+32*len(writer.entries))
	for _, entry := range writer.entries {
		for _, word := range entry.key {
			index = order.AppendUint32(index, word)
		}
		for _, word := range entry.record {
			index = order.AppendUint32(index, word)
		}
	}
	if _, err := file.Write(index); err != nil {
		return err
	}
	var header [dbpfHeaderSize]byte
	copy(header[:], "DBPF")
	order.PutUint32(header[4:], 2)
	order.PutUint32(header[36:], uint32(len(writer.entries)))
	order.PutUint32(header[44:], uint32(len(index)))
	order.PutUint32(header[60:], 3)
	order.PutUint32(header[64:], uint32(writer.position))
	if _, err := file.WriteAt(header[:], 0); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
