package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// Assembled from patches/minimum-resolution.S.
const minimumResolutionStub = "85db781989dac1e204035678813a800700007209817a04a0050000734655" +
	"578b7e788b4e7cbdffffffff39cf7328813f80070000721b8b47043da005" +
	"000072110faf0739e8730a89c589fb2b5e78c1eb0483c710ebd483fdff5f" +
	"5d750685db7823eb1881ff80070000720a817c2418a0050000730631ff89" +
	"7c241831c0ba6eea5800ffe231c0bad1e95800ffe2"

func patchMinimumResolution(image []byte, height uint32) ([]byte, error) {
	const site = 0x58e9c7
	const offset = site - imageBase
	original := []byte{0x33, 0xc0, 0x3b, 0xd8, 0x0f, 0x8d, 0x9d, 0x00, 0x00, 0x00}
	if len(image) < offset+len(original) || !bytes.Equal(image[offset:offset+len(original)], original) {
		return nil, fmt.Errorf("unexpected Steam startup display mode selector")
	}
	stub, err := hex.DecodeString(minimumResolutionStub)
	if err != nil {
		return nil, err
	}
	// Immediate operands for the saved mode, enumerated modes and PseudoResolution.
	for _, offset := range [...]int{23, 58, 111} {
		binary.LittleEndian.PutUint32(stub[offset:], height)
	}
	image, address, _, err := appendPESection(image, stub, ".minres", 0x60000020)
	if err != nil {
		return nil, err
	}
	image[offset] = 0xe9
	binary.LittleEndian.PutUint32(image[offset+1:], address-(site+5))
	for i := offset + 5; i < offset+len(original); i++ {
		image[i] = 0x90
	}
	return image, nil
}
