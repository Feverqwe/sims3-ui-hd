package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	_ "embed"
	"encoding/binary"
	"fmt"
	"slices"
)

//go:embed installer/route-candidate-filter.obj
var routeCandidateFilterObject []byte

// The terrain evaluator keeps the original x87 path on processors without SSE3.
// The two paths share sampling and preserve the original result and stack layout.
const worldTerrainSampling = "\x80\x3d\x00\xc0\x2b\x01\x01\x74\x2c\x80\x3d\x00\xc0\x2b\x01\x02\x74\x1e\x50\x53\x51\x52\xb8\x01" +
	"\x00\x00\x00\x0f\xa2\x83\xe1\x01\x83\xf1\x01\x41\x88\x0d\x00\xc0\x2b\x01\x5a\x59\x5b\x58\xeb\xd0" +
	"\xe9\x4f\x00\x00\x00\xe9\x00\x00\x00\x00\x8b\x44\x24\x20\x2d\x00\x00\x00\x3f\x3d\x00\x00\x00\x0c" +
	"\x73\x3a\x8b\x54\x24\x24\x81\xea\x00\x00\x00\x3f\x81\xfa\x00\x00\x00\x0c\x73\x28\xd9\x7c\x24\x10" +
	"\xf6\x44\x24\x10\x20\x74\x1d\xd9\x44\x24\x24\xdb\x4c\x24\x0c\x8b\x54\x24\x0c\xd9\x44\x24\x20\xdb" +
	"\x4c\x24\x18\x8b\x44\x24\x18\xe9\x2b\xff\xff\xff\xd9\x44\x24\x24\xdb\x54\x24\x0c\xe9\xe2\xfe\xff" +
	"\xff\x53\x8b\x79\x2c\x8b\x59\x30\x29\xfb\xc1\xfb\x02\x74\x61\x8b\x3f\x85\xff\x74\x5b\x3b\x41\x08" +
	"\x73\x56\x3b\x51\x0c\x73\x51\x89\xd3\xc1\xeb\x04\x0f\xaf\x59\x10\x89\xc1\xc1\xe9\x04\x01\xcb\x8b" +
	"\x3f\x8b\x0c\x9f\x81\xf9\xff\x00\x00\x00\x76\x0e\x83\xe0\x0f\x83\xe2\x0f\xc1\xe2\x04\x01\xca\x8a" +
	"\x0c\x02\x0f\xb6\xd1\x85\xd2\x74\x0c\xf3\x0f\x2a\xc2\xf3\x0f\x59\x05\xe0\x1a\x07\x01\xf3\x0f\x10" +
	"\x05\xac\xa5\xf9\x00\x84\xd2\x79\x07\x5b\x5f\xe9\xd1\xfe\xff\xff\x5b\x5f\xe9\xf0\xfe\xff\xff"

const worldQueuePop = "\x81\x7c\x24\x0c\x00\x0a\x00\x00\x0f\x87\x82\x00\x00\x00\x8b\x54\x24\x10\x8b\x4c\x24\x04\x56\x8b" +
	"\x74\x24\x10\x8d\x44\x12\x02\x39\xf0\x7d\x2a\x53\x57\x8b\x3c\x81\x8b\x5c\x81\xfc\xf3\x0f\x10\x47" +
	"\x04\x0f\x2f\x43\x04\x0f\x47\xfb\x8d\x58\xff\x0f\x47\xc3\x89\x3c\x91\x89\xc2\x8d\x44\x00\x02\x39" +
	"\xf0\x7c\xda\x5f\x5b\x75\x0a\x8b\x74\x81\xfc\x89\x34\x91\x8d\x50\xff\x8b\x74\x24\x18\x8b\x36\x3b" +
	"\x54\x24\x0c\x7e\x26\x53\x57\xf3\x0f\x10\x46\x04\x8d\x42\xff\xd1\xf8\x8b\x1c\x81\xf3\x0f\x10\x4b" +
	"\x04\x0f\x2f\xc8\x76\x0b\x89\x1c\x91\x89\xc2\x3b\x54\x24\x14\x7f\xe3\x5f\x5b\x89\x34\x91\x5e\xc3" +
	"\xe9\xcd\xab\x34\x12"

const localCellConstructor = "\x89\xc8\x8b\x4c\x24\x04\x89\xc2\x29\xca\x83\xc2\x23\x83\xfa\x46\x76\x39\xc7\x00\x6c\x39\x07\x01" +
	"\x8b\x51\x04\x89\x50\x04\x8b\x51\x08\x89\x50\x08\x8b\x51\x0c\x89\x50\x0c\xd9\x41\x10\xd9\x58\x10" +
	"\xd9\x41\x14\xd9\x58\x14\x8b\x51\x18\x89\x50\x18\x8b\x51\x1c\x89\x50\x1c\x8b\x51\x20\x89\x50\x20" +
	"\xc2\x04\x00\x89\xc1\xe9\x01\x00\x70\x73"

func patchRouteSearch(image []byte) ([]byte, error) {
	// Pack the world graph coordinates and edge endpoints in SSE2 registers.
	for _, block := range [...]struct {
		start, size uint32
		digest      string
		code        string
	}{
		{0x6745f4, 105, "f6b1305d8faed531e8cf67d8e930a3fe864d45cf5800d3080972e318f3f88d89",
			"\xc1\xe2\x08\x0f\xb6\x4e\x03\x09\xca\x66\x0f\x6e\xca\xc1\xe0\x08\x0f\xb6\x56\x04\x09\xd0\x66\x0f" +
				"\x6e\xd0\x66\x0f\x62\xca\x0f\x5b\xc9\xf3\x0f\x10\x15\x78\x82\xfe\x00\x0f\xc6\xd2\x00\x0f\x59\xca" +
				"\x0f\x13\x4c\x24\x20\xd9\x44\x24\x20\xd9\x44\x24\x24\x8a\x46\x01\x24\x1f\x3c\x02"},
		{0x67476b, 104, "85f62184609fbfc37f48d2ea5944aea8dafa0aead93c51b4d1e4bfc7a550a331",
			"\xc1\xe2\x08\x0f\xb6\x4f\x03\x09\xca\x66\x0f\x6e\xda\xc1\xe0\x08\x0f\xb6\x57\x04\x09\xd0\x66\x0f" +
				"\x6e\xe0\x66\x0f\x62\xdc\x0f\x5b\xdb\xf3\x0f\x10\x25\x78\x82\xfe\x00\x0f\xc6\xe4\x00\x0f\x59\xdc" +
				"\xf3\x0f\x11\x5c\x24\x20\x0f\xc6\xdb\x55\xf3\x0f\x11\x5c\x24\x28\xf3\x0f\x10\x5c\x24\x20\xf3\x0f" +
				"\x10\x64\x24\x28"},
		{0x675237, 34, "73521eb0471e5acd6373e712ceceb27348b70e87248709eaaca778ee7a04701c",
			"\x0f\x28\xd9\x0f\x14\xd8\x0f\xc6\xd9\x04\x0f\x28\xc3\x0f\x29\x44\x24\x40\x0f\x29\x44\x24\x50"},
		{0x675366, 34, "fa678a3e281fb46b5aa440076c004f66f6d0b28664fbc413367a20a5871b935c",
			"\x0f\x28\xc2\x0f\x14\xc3\x0f\xc6\xc2\x04\x0f\x29\x44\x24\x40\x0f\x29\x44\x24\x70"},
		{0x6746ab, 34, "b8d734e79fe5fd143befe91632f79903ffb6105e7777fb01ad5b5e585f110bca",
			"\x0f\x28\xe2\x0f\x14\xe1\x0f\xc6\xe2\x04\x0f\x28\xcc\x0f\x29\x4c\x24\x40\x0f\x29\x4c\x24\x50"},
		{0x6747e0, 34, "fcb36faf3abee91d12936f2e4810dbfdb9d3de341343e7e4400c6885644864d7",
			"\x0f\x28\xcb\x0f\x14\xcc\x0f\xc6\xcb\x04\x0f\x29\x4c\x24\x40\x0f\x29\x4c\x24\x70"},
	} {
		original := image[block.start-imageBase:][:block.size]
		if fmt.Sprintf("%x", sha256.Sum256(original)) != block.digest {
			return nil, fmt.Errorf("unexpected world coordinate instructions at %#x", block.start)
		}
		copy(original, block.code)
		tail := original[len(block.code):]
		tail[0], tail[1] = 0xeb, byte(len(tail)-2)
		for i := range tail[2:] {
			tail[2+i] = 0x90
		}
	}
	for _, edit := range [...]struct {
		address       uint32
		before, after string
	}{
		// Read the original routing manager, actor, and parent fields directly.
		{0x6277c8, "\xe8\x03\x1b\x20\x00", "\xa1\x28\x91\x1d\x01"},
		{0x6277dc, "\x56\x8b\xc8\xe8\xfc\x1c\x20\x00", "\x8b\xc8\x8b\x46\x28\x0f\x1f\x00"},
		// Save the iterator only when the live cell contains a traversal entry.
		{0x627997,
			"\x89\x4c\x24\x50\x89\x44\x24\x54\x89\x7c\x24\x78\x0f\x84\x27\x02\x00\x00\xeb\x09",
			"\x0f\x84\x33\x02\x00\x00\x89\x4c\x24\x50\x89\x44\x24\x54\x89\x7c\x24\x78\xeb\x09"},
		{0x66c254, "\xe8\xc7\x06\x0c\x00", "\x8b\x41\x1c\x66\x90"},
		{0x66c264, "\xe8\xb7\x06\x0c\x00", "\x8b\x41\x1c\x66\x90"},
		// Decode the row with 32-bit intermediates and retain the original coordinate packing.
		{0x6765f3,
			"\x8b\x4c\x24\x50\x66\x8b\xd0\x66\xc1\xea\x0d\x66\x83\xea\x03\x66" +
				"\x0f\xaf\x11\x8b\xc8\xc1\xe9\x0a\x83\xe1\x07\x66\x03\xd1\x66\x03" +
				"\x16\x25\xff\x03\x00\x00\x66\x83\xea\x03",
			"\x8b\x4c\x24\x50\x89\xc2\xc1\xea\x0d\x83\xea\x03\x0f\xb7\x09\x0f" +
				"\xaf\xd1\x89\xc1\xc1\xe9\x0a\x83\xe1\x07\x0f\xb7\x1e\x8d\x4c\x19" +
				"\xfd\x01\xca\x25\xff\x03\x00\x00\x66\x90"},
		{0x67661d, "\x66\x89\x54\x24\x1c\x66\x89\x44\x24\x1e\x8b\x54\x24\x1c\x0f\xb7\xc8", "\xc1\xe2\x10\x0f\xac\xc2\x10\x89\xc1\x89\x54\x24\x1c\x0f\x1f\x40\x00"},
	} {
		old := image[edit.address-imageBase:][:len(edit.before)]
		if string(old) != edit.before {
			return nil, fmt.Errorf("unexpected route search instructions at %#x", edit.address)
		}
		copy(old, edit.after)
	}

	const constructor = 0x669d80
	const oldTerrain = 0xc6bab0
	const oldHeap = 0x673b60
	const terrainCall = 0x674677
	const heapCall = 0x6764c7
	const terrainSize = 0x108
	stockTerrain := image[oldTerrain-imageBase:][:terrainSize]
	originalConstructor := image[constructor-imageBase:][:197]
	if fmt.Sprintf("%x", sha256.Sum256(stockTerrain)) != "a99d5d955583546088eabc75cf0f94a13110dfba075604ed6c49eb6b85ec57f7" ||
		fmt.Sprintf("%x", sha256.Sum256(originalConstructor)) != "a50fdd282da370016a79272425f5d7297ab8c7806aa09df77a3924ea3db63dc0" ||
		!matchesRouteCall(image, terrainCall, oldTerrain) || !matchesRouteCall(image, heapCall, oldHeap) {
		return nil, fmt.Errorf("unexpected Steam route helper instructions")
	}
	// The overlap path needs the first six stock bytes and
	// returns to the original constructor after the detour.
	originalEntry := bytes.Clone(originalConstructor[:6])
	if !matchesRouteCall(image, 0x66c28c, 0x6685b0) || !matchesRouteCall(image, 0x66c3bc, 0x6685b0) {
		return nil, fmt.Errorf("unexpected Steam obstacle filter calls")
	}
	code := append(bytes.Clone(stockTerrain), worldTerrainSampling+worldQueuePop+localCellConstructor...)
	code = append(code, originalEntry...)
	code = append(code, 0xe9, 0, 0, 0, 0)
	image, stateAddress, _, err := appendPESection(image, []byte{0}, ".wtrst", 0xc0000040)
	if err != nil {
		return nil, err
	}
	image, codeAddress, raw, err := appendPESection(image, code, ".wterr", 0x60000020)
	if err != nil {
		return nil, err
	}
	code = image[raw:][:len(code)]
	const queueOffset = uint32(terrainSize + len(worldTerrainSampling))
	const constructorOffset = queueOffset + uint32(len(worldQueuePop))
	const fallbackOffset = constructorOffset + uint32(len(localCellConstructor))
	relative := func(where []byte, next, target uint32) {
		binary.LittleEndian.PutUint32(where, target-next)
	}
	for _, relocation := range [...]struct{ at, target uint32 }{
		{0x5b, 0x89f6c0}, {0xc1, 0xc22050}, {0xee, 0xc68990},
		{constructorOffset - 4, oldHeap},
		{fallbackOffset - 4, codeAddress + fallbackOffset},
		{fallbackOffset + 7, constructor + 6},
	} {
		relative(code[relocation.at:], codeAddress+relocation.at+4, relocation.target)
	}
	// Select the native conversion at the first x87 coordinate operation.
	copy(code[0x73:], "\xe9\x90\x00\x00\x00")
	// The original helper and both coordinate paths join the raw terrain reader.
	copy(code[0xb7:], "\xe9\xdd\x00\x00\x00")
	for _, offset := range [...]int{0x10a, 0x113, 0x12e} {
		binary.LittleEndian.PutUint32(code[offset:], stateAddress)
	}
	for _, call := range [...]struct{ at, target uint32 }{
		{terrainCall, codeAddress}, {heapCall, codeAddress + queueOffset},
		{0x66c28c, routeTypeDispatch}, {0x66c3bc, routeTypeDispatch},
	} {
		relative(image[call.at+1-imageBase:], call.at+5, call.target)
	}
	entry := image[constructor-imageBase:]
	entry[0], entry[5] = 0xe9, 0x90
	relative(entry[1:], constructor+5, codeAddress+constructorOffset)
	return image, nil
}

func patchEmptySurfaceList(code []byte, address uint32) ([]byte, error) {
	const entry, relay, stub = 0x405, 0x421, 0x700
	if len(code) != 0x6ce || string(code[entry:relay]) !=
		"\x52\x50\x89\xf9\xe8\x62\xd5\x55\xff\x84\xc0\x75\x05\xe9\x8f\xfc\xff\xff\xe9\x37\xfe\xff\xff\xe9\xa3\xfc\xff\xff" ||
		!bytes.Equal(code[relay:relay+5], make([]byte, 5)) {
		return nil, fmt.Errorf("unexpected surface list check")
	}
	// Read end then begin, as the original helper does. A nonempty list
	// continues through the stock checks with the same pointers and arguments.
	code = slices.Grow(code, stub+28-len(code))[:stub+28]
	copy(code[entry:], "\x50\x8b\x4f\x3c\x8b\x47\x38\x39\xc8\x75\x11\x58\x90")
	code[relay] = 0xe9
	binary.LittleEndian.PutUint32(code[relay+1:], stub-relay-5)
	copy(code[stub:], "\x52\xff\x74\x24\x04\x89\xca\xe8\x00\x00\x00\x00\x83\xc4\x04\x84\xc0\x0f\x85\x00\x00\x00\x00\xe9\x00\x00\x00\x00")
	for _, branch := range [...]struct{ at, target uint32 }{
		{8, 0x81c97a}, {19, address + 0x417}, {24, address + 0x412},
	} {
		binary.LittleEndian.PutUint32(code[stub+branch.at:], branch.target-address-stub-branch.at-4)
	}
	return code, nil
}

func patchCandidateFilter(code []byte, address uint32) ([]byte, error) {
	const entry, body, sectionLimit = 0x59, 0x740, 0x1000
	if address != 0x12bf000 || len(code) > body || len(code) < entry+5 ||
		string(code[entry:entry+5]) != "\xe9\x22\x03\x00\x00" {
		return nil, fmt.Errorf("unexpected Steam candidate filter entry")
	}
	obj, err := pe.NewFile(bytes.NewReader(routeCandidateFilterObject))
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	text := obj.Section(".text")
	if obj.Machine != pe.IMAGE_FILE_MACHINE_I386 || obj.OptionalHeader != nil || text == nil || len(text.Relocs) != 0 {
		return nil, fmt.Errorf("expected a fixed-address i386 candidate filter")
	}
	filter, err := text.Data()
	if err != nil {
		return nil, err
	}
	if len(filter) == 0 || body+len(filter) > sectionLimit {
		return nil, fmt.Errorf("unexpected candidate filter size: %d", len(filter))
	}
	previousSize := len(code)
	code = slices.Grow(code, body+len(filter)-previousSize)[:body+len(filter)]
	clear(code[previousSize:body])
	copy(code[body:], filter)
	binary.LittleEndian.PutUint32(code[entry+1:], body-entry-5)
	return code, nil
}
