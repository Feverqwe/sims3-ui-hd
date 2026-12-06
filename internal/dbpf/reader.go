package dbpf

import (
	"encoding/binary"
	"fmt"
	"io"
	"math/bits"
	"os"
)

const HeaderSize = 96

type Entry struct {
	Key    [4]uint32 // type, group, instance high, instance low
	Record [4]uint32
}

func ReadIndex(file *os.File) ([]Entry, error) {
	var header [HeaderSize]byte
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
	if offset < HeaderSize || size < 4 || int64(offset)+int64(size) > info.Size() {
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

	entries := make([]Entry, count)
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
			for field := range entry.Key {
				if flags&(1<<field) != 0 {
					entry.Key[field] = fixed[field]
				} else {
					entry.Key[field] = order.Uint32(block[position:])
					position += 4
				}
			}
			for field := range entry.Record {
				entry.Record[field] = order.Uint32(block[position:])
				position += 4
			}
		}
	}
	return entries, nil
}

func ReadResource(file *os.File, fileSize int64, entry Entry) ([]byte, error) {
	key, record := entry.Key, entry.Record
	position, stored, expanded := int64(record[0]), int64(record[1]&0x7fffffff), int64(record[2])
	if position < HeaderSize || position+stored > fileSize || expanded > 32<<20 || stored > 32<<20 {
		return nil, fmt.Errorf("invalid DBPF resource extent %08x", key)
	}
	var err error
	data := make([]byte, stored)
	if _, err := file.ReadAt(data, position); err != nil {
		return nil, err
	}
	switch uint16(record[3]) {
	case 0xffff:
		data, err = unpackRefPack(data, int(expanded))
	case 0:
		if int64(len(data)) != expanded {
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
