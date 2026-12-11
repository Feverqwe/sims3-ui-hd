package main

import (
	_ "embed"
	"encoding/binary"
	"fmt"
)

// The support objects contain the x86 planner routines. Their internal absolute
// addresses are offsets until the objects are placed in the generated image.
//
//go:embed installer/native-route-stair.bin
var stairRouteCode []byte

//go:embed installer/native-route-walk.bin
var dryWalkCode []byte

func patchStableRouting(image []byte) ([]byte, error) {
	var err error
	for _, patch := range [...]func([]byte) ([]byte, error){appendStairRouteFix, appendRegionalRouteQueue, appendDryWalkProfile, appendRouteSegmentCells} {
		image, err = patch(image)
		if err != nil {
			return nil, err
		}
	}
	return image, nil
}

func matchesRouteCall(image []byte, caller, target uint32) bool {
	offset := caller - imageBase
	return image[offset] == 0xe8 && caller+5+binary.LittleEndian.Uint32(image[offset+1:]) == target
}

func appendStairRouteFix(image []byte) ([]byte, error) {
	order := binary.LittleEndian
	patches := [...]struct {
		address  uint32
		original string
		opcode   byte
		entry    uint32
	}{
		{0x6410ff, "\xe8\xdc\xe5\xff\xff", 0xe8, 0x35d0},
		{0x64129e, "\xe8\x3d\xe4\xff\xff", 0xe8, 0x35d0},
		{0x63ff28, "\xe8\x13\xe4\xff\xff", 0xe8, 0x36d0},
		{0x64000e, "\xe8\x2d\xe3\xff\xff", 0xe8, 0x36d0},
		{0x640163, "\xe8\xd8\xe1\xff\xff", 0xe8, 0x36d0},
		{0x632f5b, "\xe8\xa0\x86\x03\x00", 0xe8, 0x1a0},
		{0x6333d2, "\xe8\x29\x82\x03\x00", 0xe8, 0x1b0},
		{0x6343ab, "\xe8\x90\xea\xff\xff", 0xe8, 0x3aa0},
		{0x63dff8, "\xe8\xa3\x5f\xff\xff", 0xe8, 0x38a0},
		{0x63e708, "\xe8\xf3\x5d\xff\xff", 0xe8, 0x3920},
		{0x63f985, "\x81\x8c\x24\x20\x01\x00\x00\x00\x00\x00\x02", 0xe9, 0x3650},
	}
	for _, patch := range patches {
		start := int(patch.address) - imageBase
		end := start + len(patch.original)
		if start < 0 || end > len(image) || string(image[start:end]) != patch.original {
			return nil, fmt.Errorf("unrecognized stair routing instruction at %#x", patch.address)
		}
	}
	image, address, raw, err := appendPESection(image, stairRouteCode, ".stairfx", 0x60000020)
	if err != nil {
		return nil, err
	}
	code := image[raw : raw+len(stairRouteCode)]
	for _, offset := range [...]int{0x22c, 0x839, 0x8df, 0x977, 0x9c6, 0x9d2, 0x9da, 0xa23, 0xa38, 0xa59, 0xa61, 0xaa9, 0xabf, 0xacb, 0xaec, 0xb40, 0xb48, 0xb67, 0xd4e, 0xe16, 0xe66, 0xea8, 0xee3, 0xf28, 0xf7c, 0xf93, 0x1094, 0x10a4, 0x10b2, 0x1272, 0x12a3, 0x1325, 0x133c, 0x1350, 0x135c, 0x1466, 0x1548, 0x1610, 0x1845, 0x18ff, 0x192c, 0x197c, 0x1fdb, 0x211b, 0x2251, 0x238a, 0x24c2, 0x258b, 0x28c2, 0x28d5, 0x28f8, 0x2b7f, 0x2c63, 0x2fe7, 0x302d, 0x303f, 0x3158, 0x31c2, 0x3422, 0x3432, 0x3794, 0x3ba0, 0x3ba8, 0x3bb0, 0x3bb8, 0x3bc4, 0x3cb1, 0x40b4, 0x40b8, 0x40f4, 0x40fc, 0x4100, 0x4104, 0x410c} {
		order.PutUint32(code[offset:], address+order.Uint32(code[offset:]))
	}
	for _, branch := range [...]struct{ offset, target uint32 }{{0x36af, 0x63f990}} {
		order.PutUint32(code[branch.offset:], branch.target-address-branch.offset-4)
	}
	for _, patch := range patches {
		start := int(patch.address) - imageBase
		image[start] = patch.opcode
		order.PutUint32(image[start+1:], address+patch.entry-patch.address-5)
		for index := start + 5; index < start+len(patch.original); index++ {
			image[index] = 0x90
		}
	}
	return image, nil
}

// The queue hot path retains the stock cost representation and tie order.
const regionalRouteQueueOperations = "\x53\x56\x57\x55\x89\xcf\x8b\x5c\x24\x14\xe8\xce\x00\x00\x00\x89\xc6\x31\xed\xeb\x54\x53\x56\x57" +
	"\x55\x89\xcf\x8b\x5c\x24\x14\xe8\xb9\x00\x00\x00\x89\xc6\x8b\x43\x34\x39\xc6\x75\x14\x8b\x4f\x04" +
	"\x8d\x04\x76\x8d\x0c\x81\x53\xe8\xd4\xf8\x35\xff\xe9\x95\x00\x00\x00\x31\xed\x39\xc6\x7d\x1a\x83" +
	"\xfe\x10\x72\x15\x81\xfe\x00\x10\x00\x00\x73\x0d\x89\xf2\xc1\xea\x04\xc1\xe8\x04\x39\xd0\x75\x01" +
	"\x45\x53\x89\xf9\xe8\x27\xfc\x35\xff\x89\x73\x34\x3b\x77\x18\x7e\x08\x56\x89\xf9\xe8\xe7\xfc\x36" +
	"\xff\x8b\x47\x14\x85\xc0\x7c\x04\x39\xc6\x7d\x03\x89\x77\x14\x8b\x4f\x04\x8d\x04\x76\x8d\x0c\x81" +
	"\x85\xed\x75\x08\x53\xe8\x86\x00\x00\x00\xeb\x3a\x8b\x41\x04\x8b\x51\x08\xf3\x0f\x10\x43\x24\x39" +
	"\xd0\x74\x0b\x0f\x2e\x40\x24\x73\x0d\x8b\x40\x38\xeb\xf1\x53\xe8\xc4\xf7\x35\xff\xeb\x18\x8b\x70" +
	"\x3c\x89\x58\x3c\x89\x43\x38\x89\x73\x3c\x39\xd6\x74\x05\x89\x5e\x38\xeb\x03\x89\x59\x04\x5d\x5f" +
	"\x5e\x5b\xc2\x04\x00\xf3\x0f\x10\x43\x24\xf3\x0f\x2c\xc0\x85\xc0\x7e\x2b\x3d\x00\x01\x00\x00\x73" +
	"\x12\xb8\x00\x00\x80\x41\x66\x0f\x6e\xc8\xf3\x0f\x59\xc1\xf3\x0f\x2c\xc0\xc3\x3d\x4f\xc3\x00\x00" +
	"\x7e\x05\xb8\x4f\xc3\x00\x00\x05\x00\x0f\x00\x00\xc3\x31\xc0\xc3\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x83\xfe\x10\x72\x75\x81\xfe\x00\x10\x00\x00\x73\x6d\x8b\x41\x04\x3b\x41\x08\x74\x65\x8b\x54\x24" +
	"\x04\xf3\x0f\x10\x42\x24\x0f\x2f\x40\x24\x77\x40\x53\x57\x66\x0f\x7e\xc3\x8b\x78\x24\x29\xdf\x8b" +
	"\x01\x2b\x58\x24\x76\x42\x39\xfb\x76\x3e\x8b\x41\x04\x8b\x79\x08\x8b\x58\x38\x39\xfb\x74\x31\x0f" +
	"\x2f\x43\x24\x77\x04\x89\xd8\xeb\xef\x89\x53\x3c\x89\x5a\x38\x89\x42\x3c\x89\x50\x38\x89\xd0\x5f" +
	"\x5b\xc2\x04\x00\x89\x50\x3c\x89\x42\x38\x8b\x41\x08\x89\x42\x3c\x89\x51\x04\x89\xd0\xc2\x04\x00" +
	"\x5f\x5b\xe9\xe1\xf6\x35\xff"

// The admission stub checks the stock caller and per-search options.
const regionalRouteQueueScope = "\x89\x58\x1c\x89\x46\x18\x89\xf0\xe9\x00\x00\x00\x00\x89\x48\x18\x89\x48\x14\xc7\x40\x1c\x00\x00" +
	"\x00\x00\x81\x7c\x24\x0c\x00\x00\x00\x00\x75\x1c\x81\x7d\x04\x00\x00\x00\x00\x75\x13\x8b\x54\x24" +
	"\x10\x85\xd2\x74\x0b\xf7\x42\x50\x00\x00\x81\x00\x0f\x95\x40\x1c\xe9\x00\x00\x00\x00\x9c\x80\x79" +
	"\x1c\x01\x75\x06\x9d\xe9\x00\x00\x00\x00\x9d\x53\x8b\x5c\x24\x08\xe9\x00\x00\x00\x00\x9c\x80\x79" +
	"\x1c\x01\x75\x06\x9d\xe9\x00\x00\x00\x00\x9d\x53\x8b\x5c\x24\x08\xe9\x00\x00\x00\x00"

func appendRegionalRouteQueue(image []byte) ([]byte, error) {
	order := binary.LittleEndian
	const (
		scopeOffset = len(regionalRouteQueueOperations)
		allocation  = 0x61bfd2
		lotCall     = 0x633594
	)
	hooks := [...]struct {
		site  uint32
		stock string
		entry uint32
	}{
		{0x61c004, "\x89\x46\x18\x8b\xc6", 0x00},
		{0x61e388, "\x89\x48\x18\x89\x48\x14", 0x0d},
		{0x61df50, "\x53\x8b\x5c\x24\x08", 0x45},
		{0x61dfb0, "\x53\x8b\x5c\x24\x08", 0x5d},
	}
	for _, hook := range hooks {
		offset := int(hook.site) - imageBase
		if string(image[offset:offset+len(hook.stock)]) != hook.stock {
			return nil, fmt.Errorf("unrecognized regional route queue instruction at %#x", hook.site)
		}
	}
	if string(image[allocation-imageBase:allocation-imageBase+5]) != "\x6a\x1c\x89\x5e\x24" {
		return nil, fmt.Errorf("unrecognized local route queue allocation")
	}
	if !matchesRouteCall(image, lotCall, 0x61e500) {
		return nil, fmt.Errorf("unrecognized local route search caller at %#x", lotCall)
	}
	image, address, raw, err := appendPESection(image,
		[]byte(regionalRouteQueueOperations+regionalRouteQueueScope), ".regque", 0x60000020)
	if err != nil {
		return nil, err
	}
	code := image[raw : raw+scopeOffset+len(regionalRouteQueueScope)]
	scope := code[scopeOffset:]
	scopeAddress := address + uint32(scopeOffset)
	for _, call := range [...]struct{ operand, target uint32 }{
		{0x38, 0x61b910},
		{0x65, 0x61bc90},
		{0x75, 0x62bd60},
		{0xb8, 0x61b880},
		{uint32(scopeOffset - 4), 0x61b880},
	} {
		order.PutUint32(code[call.operand:], call.target-address-call.operand-4)
	}
	for _, target := range [...]struct{ operand, address uint32 }{
		{0x1e, 0x61e552},
		{0x27, lotCall + 5},
	} {
		order.PutUint32(scope[target.operand:], target.address)
	}
	for _, branch := range [...]struct{ operand, target uint32 }{
		{0x09, 0x61c009},
		{0x41, 0x61e38e},
		{0x4e, address},
		{0x59, 0x61df55},
		{0x66, address + 0x15},
		{0x71, 0x61dfb5},
	} {
		order.PutUint32(scope[branch.operand:], branch.target-scopeAddress-branch.operand-4)
	}
	image[allocation-imageBase+1] = 0x20
	for _, hook := range hooks {
		offset := hook.site - imageBase
		image[offset] = 0xe9
		order.PutUint32(image[offset+1:], scopeAddress+hook.entry-hook.site-5)
		for i := 5; i < len(hook.stock); i++ {
			image[offset+uint32(i)] = 0x90
		}
	}
	return image, nil
}

const dryWalkScopeCode = "\x55\x89\xe5\xff\x75\x14\xe8\x00\x00\x00\x00\x5a\x8d\x92\x32\x00\x00\x00\x52\x64\xff\x35\x00\x00" +
	"\x00\x00\x64\x89\x25\x00\x00\x00\x00\x8b\x4d\x08\xff\x75\x10\xff\x75\x0c\xff\x55\x18\x8b\x14\x24" +
	"\x64\x89\x15\x00\x00\x00\x00\x89\xec\x5d\xc2\x14\x00\xb8\x01\x00\x00\x00\xc3\x53\x56\xe8\x00\x00" +
	"\x00\x00\x5e\x8d\xb6\xf3\xff\xff\xff\x64\xa1\x00\x00\x00\x00\x64\x8b\x0d\x08\x00\x00\x00\x64\x8b" +
	"\x15\x04\x00\x00\x00\x83\xea\x0c\xbb\x40\x00\x00\x00\x39\xc8\x72\x1a\x39\xd0\x77\x16\xa9\x03\x00" +
	"\x00\x00\x75\x0f\x39\x70\x04\x74\x0f\x89\xc1\x83\xc1\x04\x8b\x00\x4b\x75\xe2\x31\xc0\x5e\x5b\xc3" +
	"\x8b\x40\x08\x5e\x5b\xc3\xe8\xa8\xff\xff\xff\x85\xc0\x74\x0a\x8b\x54\x24\x04\x39\x10\x74\x02\x31" +
	"\xc0\xc3\x8b\x44\x24\x04\xf7\x40\x04\x06\x00\x00\x00\x74\x1d\x8b\x44\x24\x08\x8b\x48\x08\xc7\x41" +
	"\x0c\x01\x00\x00\x00\xc7\x41\x10\x01\x00\x00\x00\x8b\x50\x0c\x8b\x48\x10\x89\x0a\xb8\x01\x00\x00" +
	"\x00\xc3\xe8\x00\x00\x00\x00\x5a\x8b\x92\xba\x02\x00\x00\xeb\x0c\xe8\x00\x00\x00\x00\x5a\x8b\x92" +
	"\xb0\x02\x00\x00\x81\x7d\x04\xb2\xc7\x82\x00\x0f\x85\x95\x00\x00\x00\x55\x89\xe5\x53\x56\x57\x89" +
	"\xcb\x89\xd6\x8b\x55\x00\xff\x72\x24\xe8\x80\xff\xff\xff\x83\xc4\x04\x85\xc0\x74\x71\x89\xc7\xff" +
	"\x77\x04\x8d\x57\x04\x52\x57\xe8\x00\x00\x00\x00\x5a\x8d\x92\x7e\xff\xff\xff\x52\x64\xff\x35\x00" +
	"\x00\x00\x00\x64\x89\x25\x00\x00\x00\x00\x8b\x55\x08\x89\x57\x04\xff\x75\x34\xff\x75\x30\xff\x75" +
	"\x2c\xff\x75\x28\xff\x75\x24\xff\x75\x20\xff\x75\x1c\xff\x75\x18\xff\x75\x14\xff\x75\x10\xff\x75" +
	"\x0c\xff\x75\x08\x89\xd9\xff\xd6\x8b\x4c\x24\x0c\x8b\x54\x24\x10\x89\x11\x8b\x14\x24\x64\x89\x15" +
	"\x00\x00\x00\x00\x83\xc4\x14\x5f\x5e\x5b\x5d\xc2\x30\x00\x89\xf2\x89\xd9\x5f\x5e\x5b\x5d\xff\xe2" +
	"\x51\xe8\xa5\xfe\xff\xff\x59\x85\xc0\x74\x4c\x8b\x54\x24\x04\x85\xd2\x74\x44\x3b\x50\x04\x75\x3f" +
	"\x55\x89\xe5\x53\x89\xc3\xff\x75\x34\xff\x75\x30\xff\x75\x2c\xff\x75\x28\xff\x75\x24\xff\x75\x20" +
	"\xff\x75\x1c\xff\x75\x18\xff\x75\x14\xff\x75\x10\xff\x75\x0c\xff\x75\x08\xe8\x10\x00\x00\x00\x83" +
	"\x7b\x0c\x00\x74\x05\xb8\x08\x00\x00\x00\x5b\x5d\xc2\x30\x00\x55\x89\xe5\x83\xe4\xf0\xe9\x00\x00" +
	"\x00\x00\x9c\x60\xe8\x00\x00\x00\x00\x5a\x8d\x92\xde\xff\xff\xff\x39\x55\x04\x75\x23\xe8\x31\xfe" +
	"\xff\xff\x85\xc0\x74\x1a\x8b\x55\x08\x85\xd2\x74\x13\x3b\x50\x04\x75\x0e\xc7\x40\x0c\x01\x00\x00" +
	"\x00\x61\x9d\xe9\x00\x00\x00\x00\x61\x9d\x89\xd9\xe8\x00\x00\x00\x00\xe9\x00\x00\x00\x00\xe8\x00" +
	"\xfe\xff\xff\x85\xc0\x74\x16\x8b\x54\x24\x04\x85\xd2\x74\x0c\x8b\x52\x40\x85\xd2\x74\x05\x3b\x50" +
	"\x04\x74\x02\x31\xc0\xc3\x51\xff\x74\x24\x08\xe8\xd6\xff\xff\xff\x83\xc4\x04\x59\x85\xc0\x0f\x84" +
	"\xd8\x00\x00\x00\xff\x40\x24\x83\x78\x08\x01\x75\x0c\xc7\x40\x0c\x01\x00\x00\x00\xe9\xb0\x00\x00" +
	"\x00\x83\x78\x10\x00\x0f\x85\xa6\x00\x00\x00\x8b\x50\x18\x3b\x50\x14\x0f\x47\x50\x14\x85\xd2\x0f" +
	"\x84\x8d\x00\x00\x00\x83\x78\x20\x00\x0f\x85\x83\x00\x00\x00\x89\x50\x1c\x55\x89\xe5\x53\x56\x89" +
	"\xc3\x89\xce\xff\x73\x20\x8d\x53\x20\x52\x53\xe8\x00\x00\x00\x00\x5a\x8d\x92\xe2\xfd\xff\xff\x52" +
	"\x64\xff\x35\x00\x00\x00\x00\x64\x89\x25\x00\x00\x00\x00\x89\x73\x20\xff\x75\x1c\xff\x75\x18\xff" +
	"\x75\x14\xff\x75\x10\xff\x75\x0c\xff\x75\x08\xe8\x54\x00\x00\x00\x8b\x56\x24\x29\x53\x18\x73\x07" +
	"\xc7\x43\x18\x00\x00\x00\x00\x3b\x53\x1c\x72\x09\xc7\x43\x10\x01\x00\x00\x00\x31\xc0\x8b\x4c\x24" +
	"\x0c\x8b\x54\x24\x10\x89\x11\x8b\x14\x24\x64\x89\x15\x00\x00\x00\x00\x83\xc4\x14\x5e\x5b\x5d\xc2" +
	"\x18\x00\xc7\x40\x10\x01\x00\x00\x00\xc7\x41\x24\x00\x00\x00\x00\xc7\x41\x1c\xff\xff\xff\xff\x31" +
	"\xc0\xc2\x18\x00\x55\x89\xe5\x83\xe4\xf0\xe9\x00\x00\x00\x00\x50\x52\xe8\x00\x00\x00\x00\x5a\x8d" +
	"\x92\x9a\xff\xff\xff\x39\x55\x04\x75\x21\xff\x75\x08\xe8\xcc\xfe\xff\xff\x83\xc4\x04\x8b\x4c\x24" +
	"\x20\x85\xc0\x74\x12\x3b\x78\x20\x75\x0d\x3b\x48\x1c\x0f\x47\x48\x1c\xeb\x04\x8b\x4c\x24\x20\x5a" +
	"\x58\x39\x4f\x24\xe9\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"

var dryWalkScopeSymbols = [...]uint32{0x0, 0x43, 0xda, 0xe8, 0x1fa, 0x25e, 0x357, 0x399, 0x22c, 0x235, 0x23a, 0x353, 0x395, 0x198, 0x1f6}
var dryWalkBaseFixups = [...]uint32{0x3a3, 0x476, 0x49d, 0x4a4, 0x4e0, 0x516, 0x5c3, 0x69c, 0x884, 0x955, 0x973, 0x982, 0x991, 0xa55, 0xaa4, 0xac4, 0xbe0, 0xe7e, 0xeb3, 0x1023, 0x1041, 0x1049, 0x10c2, 0x10ca, 0x114d, 0x1152, 0x17da, 0x1a2e, 0x1f05, 0x20cc, 0x215f, 0x2179, 0x2195, 0x21a5, 0x265e, 0x27d7, 0x27fe, 0x2821, 0x2939, 0x294e, 0x2ace, 0x2b1d, 0x2b2d, 0x2b35, 0x2b6d, 0x2ba2, 0x2eb6, 0x3205, 0x323e, 0x3246, 0x3295, 0x329d, 0x32da, 0x32e2, 0x331b, 0x3323, 0x3497, 0x3949, 0x39ef, 0x3a87, 0x3ad6, 0x3ae2, 0x3aea, 0x3b33, 0x3b48, 0x3b69, 0x3b71, 0x3bb9, 0x3bcf, 0x3bdb, 0x3bfc, 0x3c50, 0x3c58, 0x3c77, 0x3e5e, 0x3f26, 0x3f76, 0x3fb8, 0x3ff3, 0x4038, 0x408c, 0x40a3, 0x428d, 0x42d7, 0x42ec, 0x42ff, 0x4317, 0x4328, 0x433f, 0x440d, 0x444b, 0x4490, 0x44c7, 0x44e0, 0x453e, 0x464a, 0x465e, 0x4876, 0x4ea4, 0x4eb4, 0x4ec2, 0x507c, 0x5164, 0x51be, 0x51cb, 0x51dd, 0x52c5, 0x535c, 0x5618, 0x5adc, 0x5af7, 0x5b21, 0x5b4e, 0x5b56, 0x5b96, 0x5d07, 0x6034, 0x6171, 0x6279, 0x63f6, 0x6531, 0x6832, 0x6845, 0x6868, 0x6aef, 0x6bd3, 0x6f57, 0x6f9d, 0x6faf, 0x70c8, 0x7132, 0x378e, 0x73b0, 0x73b8, 0x73d4}

const dryWalkScopePointer = 0x7394
const dryWalkPointAdapter = 0x3789

func appendDryWalkProfile(image []byte) ([]byte, error) {
	order := binary.LittleEndian
	type branch struct {
		site  uint32
		stock string
		entry int
	}
	guards := [...]branch{
		{0x65e81f, "\x8b\xcb\xe8\x7a\x16\xff\xff", 4},
		{0x61e500, "\x55\x8b\xec\x83\xe4\xf0", 5},
		{0x61e76e, "\x8b\x4c\x24\x18\x39\x4f\x24", 6},
		{0x65e0d0, "\x55\x8b\xec\x83\xe4\xf0", 13},
	}
	const pointPlanCaller, pointPlanner, segmentPlanner = 0x76542c, 0x7642c0, 0x661b50
	if !matchesRouteCall(image, pointPlanCaller, pointPlanner) {
		return nil, fmt.Errorf("unrecognized explicit point plan caller")
	}
	segmentCalls := [...]struct {
		site  uint32
		entry int
	}{{0x81bf79, 2}, {0x81c67a, 3}}
	for _, b := range guards {
		offset := b.site - imageBase
		if string(image[offset:offset+uint32(len(b.stock))]) != b.stock {
			return nil, fmt.Errorf("unrecognized dry-walk guard at %#x", b.site)
		}
	}
	for _, call := range segmentCalls {
		if !matchesRouteCall(image, call.site, segmentPlanner) {
			return nil, fmt.Errorf("unrecognized dry walking segment caller at %#x", call.site)
		}
	}
	var err error
	var scopeAddress uint32
	var scopeRaw int
	image, scopeAddress, scopeRaw, err = appendPESection(image, []byte(dryWalkScopeCode), ".rtscope", 0x60000020)
	if err != nil {
		return nil, err
	}
	for i, target := range [...]uint32{0x65e649, 0x64fea0, 0x65e826, 0x61e506, 0x61e775} {
		offset := dryWalkScopeSymbols[8+i]
		order.PutUint32(image[scopeRaw+int(offset):], target-scopeAddress-offset-4)
	}
	end := dryWalkScopeSymbols[14]
	order.PutUint32(image[scopeRaw+int(end):], 0x65e0d6-scopeAddress-end-4)
	targets := scopeRaw + int(dryWalkScopeSymbols[7])
	order.PutUint32(image[targets:], segmentPlanner)
	order.PutUint32(image[targets+4:], segmentPlanner)
	for _, call := range segmentCalls {
		order.PutUint32(image[call.site-imageBase+1:], scopeAddress+dryWalkScopeSymbols[call.entry]-call.site-5)
	}
	for _, b := range guards {
		offset := b.site - imageBase
		image[offset] = 0xe9
		order.PutUint32(image[offset+1:], scopeAddress+dryWalkScopeSymbols[b.entry]-b.site-5)
		for index := 5; index < len(b.stock); index++ {
			image[offset+uint32(index)] = 0x90
		}
	}

	var walkAddress uint32
	var walkRaw int
	image, walkAddress, walkRaw, err = appendPESection(image, dryWalkCode, ".rtwalk", 0x60000020)
	if err != nil {
		return nil, err
	}
	walk := image[walkRaw:]
	for _, offset := range dryWalkBaseFixups {
		order.PutUint32(walk[offset:], walkAddress+order.Uint32(walk[offset:]))
	}
	order.PutUint32(walk[dryWalkScopePointer:], scopeAddress+dryWalkScopeSymbols[0])
	order.PutUint32(image[pointPlanCaller-imageBase+1:], walkAddress+dryWalkPointAdapter-pointPlanCaller-5)
	return image, nil
}

// SSE2 payload assembled from patches/route-segment-cells.S.
const routeSegmentCellsCode = "\x0f\x10\x44\x24\x60\xba\xff\xff\xff\x7f\x66\x0f\x6e\xca\x66\x0f\x70\xc9\x00\x66\x0f\xdb\xc8\xba" +
	"\x00\x00\x80\x4b\x66\x0f\x6e\xd2\x66\x0f\x70\xd2\x00\x66\x0f\x66\xca\x66\x0f\xd7\xd1\x85\xd2\x0f" +
	"\x85\x87\x00\x00\x00\xf3\x0f\x10\x88\xbc\x00\x00\x00\xf3\x0f\x5c\x88\xb4\x00\x00\x00\xf3\x0f\x58" +
	"\x0d\x4c\xc2\xfc\x00\xf3\x0f\x5c\x0d\x38\xa5\x07\x01\xf3\x0f\x10\x15\x84\xaf\x08\x01\xf3\x0f\x59" +
	"\xca\xf3\x0f\x2c\xf9\x89\x7c\x24\x4c\x0f\xc6\xd2\x00\x0f\x59\xc2\xf3\x0f\x5b\xc0\x66\x0f\x7e\xc0" +
	"\x66\x0f\x70\xc8\xaa\x66\x0f\x7e\xca\x39\xd0\x89\xc1\x0f\x47\xc2\x0f\x42\xca\x89\x44\x24\x14\x89" +
	"\x4c\x24\x1c\x66\x0f\x70\xc8\x55\x66\x0f\x7e\xc8\x66\x0f\x70\xc8\xff\x66\x0f\x7e\xca\x39\xd0\x89" +
	"\xc1\x0f\x47\xca\x0f\x42\xc2\x89\x4c\x24\x20\x89\x44\x24\x24\xe9\x51\x48\x36\xff\xf3\x0f\x10\x88" +
	"\xb4\x00\x00\x00\xe9\x3e\x47\x36\xff"

func appendRouteSegmentCells(image []byte) ([]byte, error) {
	const hook uint32 = 0x6277ff
	const stock = "\xf3\x0f\x10\x88\xb4\x00\x00\x00"
	entry := hook - imageBase
	if string(image[entry:entry+uint32(len(stock))]) != stock {
		return nil, fmt.Errorf("unrecognized Steam route segment instructions")
	}
	order := binary.LittleEndian
	for _, c := range [...]struct{ address, bits uint32 }{
		{0xfcc24c, 0x43800000},
		{0x107a538, 0x3f800000},
		{0x108af84, 0x3b800000},
	} {
		if order.Uint32(image[c.address-imageBase:]) != c.bits {
			return nil, fmt.Errorf("unrecognized Steam route segment constant at %#x", c.address)
		}
	}
	image, address, raw, err := appendPESection(image, []byte(routeSegmentCellsCode), ".segcell", 0x60000020)
	if err != nil {
		return nil, err
	}
	code := image[raw : raw+len(routeSegmentCellsCode)]
	for _, jump := range [...]struct{ operand, target uint32 }{
		{0xb8, 0x62790d},
		{0xc5, 0x627807},
	} {
		order.PutUint32(code[jump.operand:], jump.target-address-jump.operand-4)
	}
	image[entry] = 0xe9
	order.PutUint32(image[entry+1:], address-hook-5)
	return image, nil
}
