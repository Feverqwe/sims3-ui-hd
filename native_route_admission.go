package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	_ "embed"
	"encoding/binary"
	"fmt"
)

const stockRouteNeighborGather = 0x66b9c0

//go:embed installer/route-admission.obj
var routeAdmissionObject []byte

func routeRawOffset(image *pe.File, address uint32, size uint32) (uint32, error) {
	for _, sec := range image.Sections {
		base := imageBase + sec.VirtualAddress
		if address >= base && address-base < sec.Size && size <= sec.Size-(address-base) {
			return sec.Offset + address - base, nil
		}
	}
	return 0, fmt.Errorf("unmapped VA %#08x", address)
}

func verifyRouteBranch(image *pe.File, data []byte, site, target uint32, opcode byte) (uint32, error) {
	offset, err := routeRawOffset(image, site, 5)
	if err != nil {
		return 0, err
	}
	if data[offset] != opcode || site+5+binary.LittleEndian.Uint32(data[offset+1:]) != target {
		return 0, fmt.Errorf("unexpected predecessor at %#08x", site)
	}
	return offset, nil
}

func wideRegionalRouteQueue(image *pe.File, data []byte) ([]byte, error) {
	const size = 1197
	offset, err := routeRawOffset(image, 0x12bc000, size)
	if err != nil {
		return nil, err
	}
	base := data[offset : offset+size]
	if fmt.Sprintf("%x", sha256.Sum256(base)) != "aaefb503dc0e775bedeac92a0bac83de709aae4d69d95f48a0c441253b1187da" {
		return nil, fmt.Errorf("unexpected release queue body")
	}
	// The admitted local retries use 128 buckets with the same queue operations.
	// Adjust the bucket ranges and cost scaling before relocating the shared code.
	queue := bytes.Clone(base)
	for _, edit := range [...]struct {
		at   int
		code string
	}{
		{0x47, "\x85\xf6\x90\x74"}, {0x4f, "\x80"}, {0x58, "\x07"}, {0x5b, "\x07"},
		{0xf4, "\x00\x43"}, {0x111, "\x7f"}, {0x3c0, "\x85\xf6\x90\x74"}, {0x3c8, "\x80"},
	} {
		copy(queue[edit.at:], edit.code)
	}
	return queue, nil
}

func resolveRouteAdmission(obj *pe.File, code []byte, codeVA, stateVA uint32) (map[string]uint32, error) {
	text := obj.Section(".text")
	for _, r := range text.Relocs {
		if r.Type != 6 || int(r.SymbolTableIndex) >= len(obj.COFFSymbols) || int(r.VirtualAddress)+4 > len(code) {
			return nil, fmt.Errorf("unexpected code relocation at %#x", r.VirtualAddress)
		}
		symbol := &obj.COFFSymbols[r.SymbolTableIndex]
		name, err := symbol.FullName(obj.StringTable)
		if err != nil {
			return nil, err
		}
		base := codeVA + symbol.Value
		if symbol.SectionNumber == 0 && name == "admission_state" && symbol.Value == 0 {
			base = stateVA
		} else if symbol.SectionNumber <= 0 ||
			int(symbol.SectionNumber) > len(obj.Sections) || obj.Sections[symbol.SectionNumber-1] != text ||
			int(symbol.Value) >= len(code) {
			return nil, fmt.Errorf("unexpected relocation symbol %q", name)
		}
		where := code[r.VirtualAddress:]
		binary.LittleEndian.PutUint32(where, binary.LittleEndian.Uint32(where)+base)
	}
	result := make(map[string]uint32)
	for _, symbol := range obj.Symbols {
		if symbol.StorageClass == 2 && symbol.SectionNumber > 0 &&
			int(symbol.SectionNumber) <= len(obj.Sections) && obj.Sections[symbol.SectionNumber-1] == text &&
			int(symbol.Value) < len(code) {
			result[symbol.Name] = codeVA + symbol.Value
		}
	}
	return result, nil
}

func appendRegionalRoutingProfile(data []byte) ([]byte, error) {
	image, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	port := image.Section(".rtscope")
	if port == nil || port.Size < 0x3a1 {
		return nil, fmt.Errorf("missing port routing scope")
	}
	portVA := imageBase + port.VirtualAddress
	for _, call := range []struct{ site, target uint32 }{{0x81bf79, portVA + 0xda}, {0x81c67a, portVA + 0xe8}} {
		if _, err := verifyRouteBranch(image, data, call.site, call.target, 0xe8); err != nil {
			return nil, err
		}
	}
	slot := port.Offset + 0x399
	if binary.LittleEndian.Uint32(data[slot:]) != 0x661b50 || binary.LittleEndian.Uint32(data[slot+4:]) != 0x661b50 {
		return nil, fmt.Errorf("unexpected port forwarding targets")
	}
	retry, err := routeRawOffset(image, 0x12c4580, 7)
	if err != nil {
		return nil, err
	}
	if data[retry] != 0xeb || data[retry+2] != 0xa1 || binary.LittleEndian.Uint32(data[retry+3:]) != 0x12c5028 {
		return nil, fmt.Errorf("unexpected release local dispatcher")
	}
	wideQueue, err := wideRegionalRouteQueue(image, data)
	if err != nil {
		return nil, err
	}
	capacity, err := routeRawOffset(image, 0x61bfd2, 5)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(data[capacity:capacity+5], []byte{0x6a, 0x1c, 0x89, 0x5e, 0x24}) {
		return nil, fmt.Errorf("unexpected stock queue allocation")
	}
	entriesWithPrologue := []struct {
		site     uint32
		original []byte
		entry    string
	}{
		{0x61c004, []byte{0x89, 0x46, 0x18, 0x8b, 0xc6}, "queue_constructor"},
		{0x61e552, []byte{0x8b, 0x47, 0x18, 0x33, 0xd2}, "queue_budget"},
	}
	for _, hook := range entriesWithPrologue {
		offset, err := routeRawOffset(image, hook.site, 5)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(data[offset:offset+5], hook.original) {
			return nil, fmt.Errorf("unexpected queue predecessor at %#x", hook.site)
		}
	}

	changes := []struct {
		site, stock uint32
		opcode      byte
		entry       string
	}{
		{0x661b96, 0x65e0d0, 0xe8, "admission_first"},
		{0x661bec, 0x65e0d0, 0xe8, "admission_next"},
		{0x61e642, 0x12c4580, 0xe9, "admission_gate"},
		{0x8353fa, 0x12c45c0, 0xe9, "admission_world"},
		{0x61df50, 0x12bc000, 0xe9, "queue_put"},
		{0x61dfb0, 0x12bc015, 0xe9, "queue_pop"},
		{0x633594, 0x61e500, 0xe8, "queue_retry"},
		{0x66c023, stockRouteNeighborGather, 0xe8, "gather_neighbors"},
	}
	offsets := make([]uint32, len(changes))
	for i, branch := range changes {
		offsets[i], err = verifyRouteBranch(image, data, branch.site, branch.stock, branch.opcode)
		if err != nil {
			return nil, err
		}
	}

	obj, err := pe.NewFile(bytes.NewReader(routeAdmissionObject))
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	if obj.Machine != pe.IMAGE_FILE_MACHINE_I386 || obj.Section(".text") == nil || obj.OptionalHeader != nil {
		return nil, fmt.Errorf("expected i386 admission COFF")
	}
	code, err := obj.Section(".text").Data()
	if err != nil {
		return nil, err
	}
	data, codeVA, raw, err := appendPESection(data, code, ".rtadmit", 0x60000020)
	if err != nil {
		return nil, err
	}
	data, queueVA, queueRaw, err := appendPESection(data, wideQueue, ".rtq128", 0x60000020)
	if err != nil {
		return nil, err
	}
	for _, link := range []struct{ offset, target uint32 }{
		{0x38, 0x61b910}, {0x65, 0x61bc90}, {0x75, 0x62bd60},
		{0x418, 0x61b8a3}, {0x41d, 0x61b880}, {0x4a9, 0x61b880},
	} {
		binary.LittleEndian.PutUint32(data[queueRaw+int(link.offset):], link.target-queueVA-link.offset-4)
	}
	state := make([]byte, 92)
	binary.LittleEndian.PutUint32(state[88:], stockRouteNeighborGather)
	for index, value := range []uint32{0x61e500, 0x12bc000, 0x12bc015, queueVA, queueVA + 0x15, 0x61c009, 0x61e557} {
		binary.LittleEndian.PutUint32(state[60+4*index:], value)
	}
	for i, value := range []uint32{0x65e0d0, 0x65e0d0, 0x661b50, 0x661b50, 0x12c4580, 0x12c4582, 0x12c45c0} {
		binary.LittleEndian.PutUint32(state[24+i*4:], value)
	}
	data, stateVA, _, err := appendPESection(data, state, ".rtadst", 0xc0000040)
	if err != nil {
		return nil, err
	}
	entries, err := resolveRouteAdmission(obj, data[raw:raw+len(code)], codeVA, stateVA)
	if err != nil {
		return nil, err
	}
	for i, branch := range changes {
		address, known := entries[branch.entry]
		if !known {
			return nil, fmt.Errorf("missing admission entry %s", branch.entry)
		}
		binary.LittleEndian.PutUint32(data[offsets[i]+1:], address-branch.site-5)
	}
	schedule, known := entries["admission_schedule"]
	if !known {
		return nil, fmt.Errorf("missing admission scheduler")
	}
	stateImage, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	stateOffset, err := routeRawOffset(stateImage, stateVA, 92)
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint32(data[stateOffset+52:], schedule)
	data[capacity+1] = 0x20
	for _, hook := range entriesWithPrologue {
		entry, ok := entries[hook.entry]
		if !ok {
			return nil, fmt.Errorf("missing queue entry %s", hook.entry)
		}
		offset, err := routeRawOffset(image, hook.site, 5)
		if err != nil {
			return nil, err
		}
		data[offset] = 0xe9
		binary.LittleEndian.PutUint32(data[offset+1:], entry-hook.site-5)
	}
	for i, entry := range []string{"admission_primary", "admission_fallback"} {
		address, known := entries[entry]
		if !known {
			return nil, fmt.Errorf("missing admission entry %s", entry)
		}
		binary.LittleEndian.PutUint32(data[slot+uint32(i)*4:], address)
	}
	return appendWorldReplayProfile(data)
}
