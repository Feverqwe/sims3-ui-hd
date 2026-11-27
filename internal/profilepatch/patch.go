package profilepatch

import (
	"bytes"
	"compress/bzip2"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

func patchOffset(data []byte) int64 {
	value := binary.LittleEndian.Uint64(data)
	magnitude := int64(value & ((1 << 63) - 1))
	if value>>63 != 0 {
		return -magnitude
	}
	return magnitude
}

func Apply(stock, patch []byte) ([]byte, error) {
	const sizeLimit = 64 << 20
	stockHash := sha256.Sum256(stock)
	if len(patch) < 104 || string(patch[:8]) != "S3RES\x00\x00\x01" ||
		!bytes.Equal(patch[8:40], stockHash[:]) || string(patch[72:80]) != "BSDIFF40" {
		return nil, errors.New("the resource patch does not match the stock assembly")
	}
	ctrlSize := patchOffset(patch[80:88])
	diffSize := patchOffset(patch[88:96])
	size := patchOffset(patch[96:104])
	payload := patch[104:]
	if ctrlSize < 0 || ctrlSize > int64(len(payload)) ||
		diffSize < 0 || diffSize > int64(len(payload))-ctrlSize || size <= 0 || size > sizeLimit {
		return nil, errors.New("invalid resource patch stream sizes")
	}
	ctrl := bzip2.NewReader(bytes.NewReader(payload[:ctrlSize]))
	diff := bzip2.NewReader(bytes.NewReader(payload[ctrlSize : ctrlSize+diffSize]))
	extra := bzip2.NewReader(bytes.NewReader(payload[ctrlSize+diffSize:]))
	output := make([]byte, size)
	var record [24]byte
	var source int64
	for written := int64(0); written < size; {
		if _, err := io.ReadFull(ctrl, record[:]); err != nil {
			return nil, err
		}
		changed, inserted, seek := patchOffset(record[:8]), patchOffset(record[8:16]), patchOffset(record[16:])
		if changed < 0 || changed > size-written || inserted < 0 || inserted > size-written-changed ||
			seek < -sizeLimit || seek > sizeLimit {
			return nil, errors.New("invalid resource patch control tuple")
		}
		dest := output[written : written+changed]
		if _, err := io.ReadFull(diff, dest); err != nil {
			return nil, err
		}
		for i := range dest {
			index := source + int64(i)
			if index >= 0 && index < int64(len(stock)) {
				dest[i] += stock[index]
			}
		}
		written += changed
		if _, err := io.ReadFull(extra, output[written:written+inserted]); err != nil {
			return nil, err
		}
		written += inserted
		source += changed + seek
		if source < -sizeLimit || source > int64(len(stock))+sizeLimit {
			return nil, errors.New("invalid resource patch source position")
		}
	}
	hash := sha256.Sum256(output)
	if !bytes.Equal(patch[40:72], hash[:]) {
		return nil, errors.New("the rebuilt resource failed verification")
	}
	return output, nil
}
