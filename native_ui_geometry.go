package main

import (
	"bytes"
	"debug/pe"
	_ "embed"
	"encoding/binary"
	"fmt"
)

//go:embed installer/native-ui-geometry-150.bin
var nativeUIGeometry150 []byte

const nativeUIGeometryAddress = 0x12bb000

// Entry points in the released native UI profile and their first instructions.
// The linked scale-specific implementations preserve the existing callers.
var nativeUIGeometryHooks = [...]struct {
	address uint32
	prefix  [5]byte
}{
	{0xf94e10, [5]byte{0x84, 0xc0, 0x74, 0x75, 0x8b}},  // Checkbox and radio layout.
	{0xf94ba8, [5]byte{0x84, 0xc0, 0x74, 0x52, 0x83}},  // Fixed-axis HUD buttons.
	{0xf94ac8, [5]byte{0x81, 0x7e, 0x38, 0x07, 0x70}},  // Compound sheet layout.
	{0xf94ea0, [5]byte{0x81, 0x3c, 0x24, 0x4c, 0x99}},  // Standard slider measurement.
	{0x128e000, [5]byte{0x8b, 0x96, 0x5c, 0x02, 0x00}}, // Marked button preferred size.
	{0x128f000, [5]byte{0x8b, 0x96, 0x5c, 0x02, 0x00}}, // Marked button preferred size with layout.
	{0x128f027, [5]byte{0x8b, 0x96, 0x5c, 0x02, 0x00}}, // Marked button layout.
	{0x12a101c, [5]byte{0x0f, 0x28, 0xd0, 0x81, 0xfb}}, // Dialog slice borders.
	{0x12a202c, [5]byte{0x8b, 0x55, 0x10, 0x81, 0x7a}}, // Button slice borders.
	{0xf94c7d, [5]byte{0x81, 0x39, 0xf4, 0xe1, 0xfb}},  // Scrollbar part measurement.
	{0xf94d40, [5]byte{0x85, 0xc9, 0x0f, 0x84, 0xbf}},  // Scrollbar sprite scale and density.
	{0xf94d1d, [5]byte{0xf3, 0x0f, 0x2a, 0x86, 0x7c}},  // Scrollbar minimum thumb extent.
	{0x127b000, [5]byte{0x9c, 0x50, 0xe8, 0x9e, 0x9c}}, // Scrollbar position rounding.
	{0xf94fbc, [5]byte{0x51, 0x8b, 0x4c, 0x24, 0x04}},  // Input alignment for scroll parts.
	{0x1266000, [5]byte{0x9c, 0x81, 0x7c, 0x24, 0x38}}, // Stock beveled fallback frame.
	{0x127c000, [5]byte{0x51, 0x52, 0x8b, 0x46, 0x38}}, // ItemGrid arrow interpolation.
	{0x127d000, [5]byte{0x50, 0x81, 0x7e, 0x38, 0x82}}, // AnimationTable arrow repeat.
	{0x1267000, [5]byte{0x8b, 0x42, 0x0c, 0xff, 0xd0}}, // Embedded browser page zoom.
	{0x1268000, [5]byte{0x8b, 0x04, 0x24, 0x81, 0x38}}, // Embedded browser default scrollbars.
	{0xf94a00, [5]byte{0x8b, 0x50, 0x04, 0x8b, 0x46}},  // Legacy color-wheel track geometry.
	{0x1290000, [5]byte{0x8b, 0x6f, 0x54, 0x8b, 0x08}}, // Nine-slice hit-mask mode.
	{0x53dfc9, [5]byte{0xf3, 0x0f, 0x10, 0x6e, 0x0c}},  // Nine-slice mask height.
	{0x53dfee, [5]byte{0xf3, 0x0f, 0x10, 0x46, 0x08}},  // Nine-slice mask width.
	{0x53e05f, [5]byte{0x8b, 0x01, 0xf3, 0x0f, 0x2a}},  // Mask pointer x.
	{0x53e0e1, [5]byte{0x8b, 0x41, 0x04, 0xf3, 0x0f}},  // Mask pointer y.
	{0x129005c, [5]byte{0x8b, 0x4e, 0x54, 0x81, 0xf9}}, // Nine-slice frame dispatch.
	{0x1290074, [5]byte{0x8b, 0x46, 0x54, 0x3d, 0x02}}, // Nine-slice glow dispatch.
	{0xf94ab5, [5]byte{0x8b, 0x11, 0xff, 0x52, 0x14}},  // Scrollbar hit-mask dispatch.
}

func patchNativeUIGeometry150(image []byte) ([]byte, error) {
	headers, err := pe.NewFile(bytes.NewReader(image))
	if err != nil {
		return nil, err
	}
	defer headers.Close()
	image, address, _, err := appendPESection(image, nativeUIGeometry150, ".uisc150", 0x60000020)
	if err != nil {
		return nil, err
	}
	if address != nativeUIGeometryAddress {
		return nil, fmt.Errorf("unexpected placement for the interface geometry section: %#x", address)
	}
	for i, hook := range nativeUIGeometryHooks {
		const jumpSize = 5
		rva := hook.address - imageBase
		var found bool
		for _, section := range headers.Sections {
			if rva < section.VirtualAddress || rva-section.VirtualAddress+jumpSize > section.Size {
				continue
			}
			offset := section.Offset + rva - section.VirtualAddress
			original := image[offset : offset+jumpSize]
			if !bytes.Equal(original, hook.prefix[:]) {
				return nil, fmt.Errorf("unexpected interface geometry hook at %#x", hook.address)
			}
			original[0] = 0xe9
			target := address + uint32(i*jumpSize)
			binary.LittleEndian.PutUint32(original[1:], target-(hook.address+jumpSize))
			found = true
			break
		}
		if !found {
			return nil, fmt.Errorf("missing interface geometry hook at %#x", hook.address)
		}
	}
	// Nine-slice and mode 4 share the drawing math. Test for mode 4 here so
	// that the compact nine-slice hook can carry its coordinate flag in EBP.
	for _, site := range [...]struct {
		address uint32
		prefix  [9]byte
	}{
		{0x53e09c, [9]byte{0x83, 0xfd, 0x02, 0xf3, 0x0f, 0x5c, 0xd7, 0x75, 0x14}},
		{0x53e123, [9]byte{0x83, 0xfd, 0x02, 0xf3, 0x0f, 0x5c, 0xc6, 0x75, 0x16}},
	} {
		offset := int(site.address) - imageBase
		original := image[offset : offset+len(site.prefix)]
		if !bytes.Equal(original, site.prefix[:]) {
			return nil, fmt.Errorf("unexpected mask sampling branch at %#x", site.address)
		}
		original[2] = 4
		original[7] = 0x74
	}
	return image, nil
}
