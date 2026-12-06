package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
)

//go:embed installer/combo-popup-frame.bin
var comboPopupFrameCode []byte

// The jump tables in patches/combo-popup-frame.S follow this same order.
var comboPopupFrameSites = [...]struct {
	address  uint32
	original []byte
}{
	{0x51d012, []byte{0xf3, 0x0f, 0x10, 0x05, 0x38, 0xa5, 0x07, 0x01}},
	{0x51d35e, []byte{0xf3, 0x0f, 0x2a, 0xc8, 0x8b, 0x42, 0x34}},
	{0x5260d4, []byte{0xf3, 0x0f, 0x10, 0x1d, 0x38, 0xa5, 0x07, 0x01}},
	{0x526144, []byte{0xf3, 0x0f, 0x5c, 0xc3, 0xf3, 0x0f, 0x58, 0xd3}},
	{0x526301, []byte{0xf3, 0x0f, 0x58, 0xcb, 0xf3, 0x0f, 0x11, 0x4c, 0x24, 0x1c}},
	{0x52635e, []byte{0xf3, 0x0f, 0x58, 0xcb, 0xf3, 0x0f, 0x5c, 0xc3}},
	{0x530593, []byte{0xd9, 0xe8, 0xf3, 0x0f, 0x10, 0x46, 0x4c}},
}

func patchComboPopupFrame(image []byte, scale float32) ([]byte, error) {
	const jumpSize = 5
	const tableSize = len(comboPopupFrameSites) * jumpSize
	const scaleInstruction = tableSize * 2
	if !bytes.Equal(comboPopupFrameCode[scaleInstruction:scaleInstruction+6],
		[]byte{0xb8, 0, 0, 0, 0x40, 0xc3}) {
		return nil, fmt.Errorf("unexpected combo popup frame scale instruction")
	}
	code := bytes.Clone(comboPopupFrameCode)
	binary.LittleEndian.PutUint32(code[scaleInstruction+1:], math.Float32bits(scale))
	for _, site := range comboPopupFrameSites {
		offset := int(site.address) - imageBase
		if !bytes.Equal(image[offset:offset+len(site.original)], site.original) {
			return nil, fmt.Errorf("unexpected Steam combo popup frame instruction at %#x", site.address)
		}
	}

	image, address, offset, err := appendPESection(image, code, ".cmbfrm", 0x60000020)
	if err != nil {
		return nil, err
	}
	for i, site := range comboPopupFrameSites {
		entry := uint32(i * jumpSize)
		resume := entry + uint32(tableSize)
		at := int(site.address) - imageBase
		image[at] = 0xe9
		binary.LittleEndian.PutUint32(image[at+1:], address+entry-(site.address+jumpSize))
		for j := jumpSize; j < len(site.original); j++ {
			image[at+j] = 0x90
		}
		binary.LittleEndian.PutUint32(image[offset+int(resume)+1:],
			site.address+uint32(len(site.original))-(address+resume+jumpSize))
	}
	return image, nil
}
