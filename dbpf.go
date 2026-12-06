package main

import (
	"bytes"
	"encoding/binary"
	"os"

	"github.com/Feverqwe/sims3-ui-hd/internal/dbpf"
)

const (
	dbpfHeaderSize = dbpf.HeaderSize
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
	entries, err := dbpf.ReadIndex(file)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	result := make([]packageEntry, len(entries))
	for i, entry := range entries {
		result[i] = packageEntry{key: entry.Key, record: entry.Record}
	}
	return result, nil
}

func readPackageResource(file *os.File, fileSize int64, entry packageEntry) ([]byte, error) {
	return dbpf.ReadResource(file, fileSize, dbpf.Entry{Key: entry.key, Record: entry.record})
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
