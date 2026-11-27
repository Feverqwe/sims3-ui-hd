package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"os"
)

const (
	dbpfHeaderSize = 96
	layoutResource = 0x025c95b6
	pngResource    = 0x2f7d0004
)

type uiResource struct {
	key  [4]uint32
	data []byte
}

type packageEntry struct {
	key    [4]uint32
	record [4]uint32
}

func packageIndex(file *os.File) ([]packageEntry, error) {
	var header [dbpfHeaderSize]byte
	if _, err := file.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	if string(header[:8]) != "DBPF\x02\x00\x00\x00" {
		return nil, fmt.Errorf("expected Sims 3 DBPF version 2")
	}
	order := binary.LittleEndian
	count, size, offset := order.Uint32(header[36:]), order.Uint32(header[44:]), order.Uint32(header[64:])
	if count == 0 {
		return nil, nil
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if offset < dbpfHeaderSize || size < 4 || int64(offset)+int64(size) > info.Size() {
		return nil, fmt.Errorf("invalid DBPF index extent")
	}
	var flagBytes [4]byte
	if _, err := file.ReadAt(flagBytes[:], int64(offset)); err != nil {
		return nil, err
	}
	flags := order.Uint32(flagBytes[:])
	if flags&^7 != 0 {
		return nil, fmt.Errorf("unsupported DBPF index flags %#x", flags)
	}
	shared := bits.OnesCount32(flags)
	recordSize := 32 - 4*shared
	prefixSize := 4 + 4*shared
	expected := uint64(prefixSize) + uint64(count)*uint64(recordSize)
	if expected != uint64(size) {
		return nil, fmt.Errorf("invalid DBPF index size %d, expected %d", size, expected)
	}
	index := io.NewSectionReader(file, int64(offset)+4, int64(size)-4)
	var fixedBytes [12]byte
	if _, err := io.ReadFull(index, fixedBytes[:4*shared]); err != nil {
		return nil, err
	}
	var fixed [3]uint32
	position := 0
	for i := range fixed {
		if flags&(1<<i) != 0 {
			fixed[i] = order.Uint32(fixedBytes[position:])
			position += 4
		}
	}

	entries := make([]packageEntry, count)
	const blockEntries = 4096
	block := make([]byte, recordSize*min(int(count), blockEntries))
	for start := 0; start < len(entries); start += blockEntries {
		last := min(start+blockEntries, len(entries))
		if _, err := io.ReadFull(index, block[:(last-start)*recordSize]); err != nil {
			return nil, err
		}
		for i := start; i < last; i++ {
			position := (i - start) * recordSize
			entry := &entries[i]
			for field := range entry.key {
				if flags&(1<<field) != 0 {
					entry.key[field] = fixed[field]
				} else {
					entry.key[field] = order.Uint32(block[position:])
					position += 4
				}
			}
			for field := range entry.record {
				entry.record[field] = order.Uint32(block[position:])
				position += 4
			}
		}
	}
	return entries, nil
}

func readPackageResource(file *os.File, fileSize int64, entry packageEntry) ([]byte, error) {
	key, record := entry.key, entry.record
	position, stored, expanded := int64(record[0]), int64(record[1]&0x7fffffff), int(record[2])
	if position < dbpfHeaderSize || position+stored > fileSize || expanded > 32<<20 || stored > 32<<20 {
		return nil, fmt.Errorf("invalid UI resource extent %08x", key)
	}
	var err error
	data := make([]byte, stored)
	if _, err := file.ReadAt(data, position); err != nil {
		return nil, err
	}
	switch uint16(record[3]) {
	case 0xffff:
		data, err = unpackUIResource(data, expanded)
	case 0:
		if len(data) != expanded {
			err = fmt.Errorf("resource size mismatch")
		}
	default:
		err = fmt.Errorf("unsupported compression %#x", uint16(record[3]))
	}
	if err != nil {
		return nil, fmt.Errorf("resource %08x: %w", key, err)
	}

	return data, nil
}

func uiPackage(resources []uiResource) []byte {
	order := binary.LittleEndian
	var output bytes.Buffer
	output.Write(make([]byte, dbpfHeaderSize))
	index := make([]byte, 4, 4+32*len(resources))
	for _, resource := range resources {
		for _, keyPart := range resource.key {
			index = order.AppendUint32(index, keyPart)
		}
		size := uint32(len(resource.data))
		index = order.AppendUint32(index, uint32(output.Len()))
		index = order.AppendUint32(index, size|0x80000000)
		index = order.AppendUint32(index, size)
		index = order.AppendUint32(index, 0x00010000)
		output.Write(resource.data)
	}
	offset := output.Len()
	output.Write(index)
	data := output.Bytes()
	copy(data, "DBPF")
	order.PutUint32(data[4:], 2)
	order.PutUint32(data[36:], uint32(len(resources)))
	order.PutUint32(data[44:], uint32(len(index)))
	order.PutUint32(data[60:], 3)
	order.PutUint32(data[64:], uint32(offset))
	return data
}
