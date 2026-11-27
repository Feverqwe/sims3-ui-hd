package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// Assembled from patches/d3d9on12.S. The stub is position independent within
// the image apart from the stock import slots.
const d3d9On12Stub = "e809000000643364392e646c6c00ff150851f90085c07459e814000000446972" +
	"6563743344437265617465394f6e31320050ff150451f90085c0743583ec1831" +
	"c9c7042401000000894c2404894c2408894c240c894c2410894c241489e26a01" +
	"52ff742424ffd083c41885c07403c20400ff25585af900"

func patchD3D9On12(image []byte) ([]byte, error) {
	const thunk = 0xecc1e0
	const offset = thunk - imageBase
	original := []byte{0xff, 0x25, 0x58, 0x5a, 0xf9, 0x00}
	if len(image) < offset+len(original) || !bytes.Equal(image[offset:offset+len(original)], original) {
		return nil, fmt.Errorf("unexpected Steam Direct3DCreate9 import thunk")
	}
	stub, err := hex.DecodeString(d3d9On12Stub)
	if err != nil {
		return nil, err
	}
	image, address, _, err := appendPESection(image, stub, ".d3d9on", 0x60000020)
	if err != nil {
		return nil, err
	}
	image[offset] = 0xe9
	binary.LittleEndian.PutUint32(image[offset+1:], address-(thunk+5))
	image[offset+5] = 0x90
	return image, nil
}
