package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

const groupedSection = ".hdgroup"
const atlasSizeStore = 0x50a5a7
const standaloneDensityAddress = 0xf94a30
const textureDensityGroup = 0x41544c32

// Assembled from patches/grouped-standalone-density.S, with the table and
// external jump operands relocated by groupedDensityStub.
const groupedDensityCode = "608b5e0485db747c813bacc7010175748b531c85d2746d81fa324c544174658b7b108b73145131db8b2d0000200139eb734f8d0c2bd1e98d04898d0485040020013b1075313b7008752c3b780475278b0c2439480c752a8b5424208b5204395010751e83c404618b5004d1e9d1ea894e1ce937a530ff72058d5901ebb189cdebad83c40461e9a649d9ff"

type groupedPNGKey struct {
	group    uint32
	instance uint64
}

type pngExtent [2]uint32

func dlcDensityEntries(report []byte) (map[groupedPNGKey]pngExtent, error) {
	var doc struct {
		Rows []struct {
			Key    string   `json:"key"`
			Pixels []uint32 `json:"pixels"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(report, &doc); err != nil {
		return nil, err
	}
	if doc.Rows == nil {
		return nil, fmt.Errorf("expected the DLC PNG role inventory")
	}
	sizes := make(map[groupedPNGKey]pngExtent, len(doc.Rows))
	for _, row := range doc.Rows {
		parts := strings.Split(row.Key, ":")
		if len(parts) != 3 || parts[0] != "2f7d0004" || len(row.Pixels) != 2 {
			return nil, fmt.Errorf("invalid DLC PNG role: %s", row.Key)
		}
		group, groupErr := strconv.ParseUint(parts[1], 16, 32)
		instance, keyErr := strconv.ParseUint(parts[2], 16, 64)
		if groupErr != nil || keyErr != nil || group == 0 || group == textureDensityGroup ||
			row.Pixels[0] == 0 || row.Pixels[1] == 0 || row.Pixels[0] >= 1<<31 || row.Pixels[1] >= 1<<31 {
			return nil, fmt.Errorf("invalid DLC PNG key or size: %s", row.Key)
		}
		key := groupedPNGKey{uint32(group), instance}
		extent := pngExtent{2 * row.Pixels[0], 2 * row.Pixels[1]}
		if previous, exists := sizes[key]; exists && previous != extent {
			return nil, fmt.Errorf("conflicting dimensions for %s", row.Key)
		}
		sizes[key] = extent
	}
	return sizes, nil
}

func groupedDensityStub(table, entry uint32) []byte {
	stub, _ := hex.DecodeString(groupedDensityCode)
	order := binary.LittleEndian
	order.PutUint32(stub[0x2a:], table)
	order.PutUint32(stub[0x3d:], table+4)
	order.PutUint32(stub[0x72:], atlasSizeStore+6-(entry+0x76))
	order.PutUint32(stub[0x86:], standaloneDensityAddress-(entry+0x8a))
	return stub
}

func densityJump(entry uint32) []byte {
	jump := []byte{0xe9, 0, 0, 0, 0, 0x90}
	binary.LittleEndian.PutUint32(jump[1:], entry-(atlasSizeStore+5))
	return jump
}

func groupedDensityTable(sizes map[groupedPNGKey]pngExtent) []byte {
	keys := make([]groupedPNGKey, 0, len(sizes))
	for key := range sizes {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b groupedPNGKey) int {
		if a.group < b.group || a.group == b.group && a.instance < b.instance {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	order := binary.LittleEndian
	table := make([]byte, 4, 4+20*len(sizes))
	order.PutUint32(table, uint32(len(sizes)))
	for _, key := range keys {
		table = order.AppendUint32(table, key.group)
		table = order.AppendUint64(table, key.instance)
		table = order.AppendUint32(table, sizes[key][0])
		table = order.AppendUint32(table, sizes[key][1])
	}
	return table
}

func patchGroupedDensity(image []byte, sizes map[groupedPNGKey]pngExtent) ([]byte, error) {
	if len(sizes) == 0 {
		return image, nil
	}
	parsed, err := pe.NewFile(bytes.NewReader(image))
	if err != nil {
		return nil, err
	}
	header, ok := parsed.OptionalHeader.(*pe.OptionalHeader32)
	text := parsed.Section(".text")
	if !ok || header.ImageBase != imageBase || parsed.Machine != pe.IMAGE_FILE_MACHINE_I386 ||
		text == nil || text.Offset != text.VirtualAddress {
		return nil, fmt.Errorf("expected the Steam x86 code section")
	}
	hook := atlasSizeStore - imageBase
	if hook < int(text.Offset) || hook+6 > len(image) || hook+6 > int(text.Offset+text.Size) {
		return nil, fmt.Errorf("grouped PNG hook is outside the Steam code section")
	}
	records := make(map[groupedPNGKey]pngExtent, len(sizes))
	old := parsed.Section(groupedSection)
	if old != nil {
		if old.VirtualSize < 4 || old.VirtualSize > old.Size || uint64(old.Offset)+uint64(old.VirtualSize) > uint64(len(image)) {
			return nil, fmt.Errorf("invalid grouped PNG section")
		}
		data := image[old.Offset : old.Offset+old.VirtualSize]
		order := binary.LittleEndian
		length := 4 + 20*uint64(order.Uint32(data))
		address := header.ImageBase + old.VirtualAddress
		if length >= uint64(len(data)) || length == 4 ||
			!bytes.Equal(image[hook:hook+6], densityJump(address+uint32(length))) {
			return nil, fmt.Errorf("unsupported grouped PNG section or inactive hook")
		}
		stub := groupedDensityStub(address, address+uint32(length))
		tail := data[length:]
		if !bytes.HasPrefix(tail, stub) || len(bytes.Trim(tail[len(stub):], "\x00")) != 0 {
			return nil, fmt.Errorf("unsupported grouped PNG section payload")
		}
		for offset := uint64(4); offset < length; offset += 20 {
			record := data[offset : offset+20]
			key := groupedPNGKey{order.Uint32(record), order.Uint64(record[4:])}
			records[key] = pngExtent{order.Uint32(record[12:]), order.Uint32(record[16:])}
		}
	} else if parsed.Section(".hdkeys") == nil || !bytes.Equal(image[hook:hook+6], densityJump(standaloneDensityAddress)) {
		return nil, fmt.Errorf("expected the active standalone PNG density hook")
	}
	oldCount := len(records)
	for key, size := range sizes {
		if previous, exists := records[key]; exists && previous != size {
			return nil, fmt.Errorf("grouped PNG %#08x:%#016x has conflicting dimensions", key.group, key.instance)
		}
		records[key] = size
	}
	if oldCount == len(records) {
		return image, nil
	}
	table := groupedDensityTable(records)
	data := append(table, groupedDensityStub(0, 0)...)
	if old != nil && len(data) <= int(old.VirtualSize) {
		address := header.ImageBase + old.VirtualAddress
		entry := address + uint32(len(table))
		section := image[old.Offset : old.Offset+old.VirtualSize]
		clear(section)
		copy(section, table)
		copy(section[len(table):], groupedDensityStub(address, entry))
		copy(image[hook:], densityJump(entry))
		return image, nil
	}
	if old != nil {
		retired := ".hdgprev"
		for i := 0; parsed.Section(retired) != nil; i++ {
			retired = fmt.Sprintf(".hdg%03x", i)
			if len(retired) > 8 {
				return nil, fmt.Errorf("no available section name for the previous grouped PNG table")
			}
		}
		order := binary.LittleEndian
		peOffset := int(order.Uint32(image[0x3c:]))
		first := peOffset + 24 + int(order.Uint16(image[peOffset+20:]))
		for i, section := range parsed.Sections {
			if section == old {
				name := image[first+40*i : first+40*i+8]
				clear(name)
				copy(name, retired)
				break
			}
		}
	}
	image, address, offset, err := appendPESection(image, data, groupedSection, 0x60000020)
	if err != nil {
		return nil, err
	}
	entry := address + uint32(len(table))
	copy(image[offset+len(table):], groupedDensityStub(address, entry))
	copy(image[hook:], densityJump(entry))
	return image, nil
}

func runPatchGroupedDensity(args []string) error {
	flags := flag.NewFlagSet("patch-grouped-density", flag.ContinueOnError)
	input := flags.String("input", "", "current native UI executable")
	roles := flags.String("ui-roles", "", "DLC PNG role inventory from the archive builder")
	output := flags.String("output", "", "destination for the patched executable")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *roles == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("patch-grouped-density requires -input, -ui-roles and -output")
	}
	report, err := os.ReadFile(*roles)
	if err != nil {
		return err
	}
	sizes, err := dlcDensityEntries(report)
	if err != nil {
		return err
	}
	image, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	image, err = patchGroupedDensity(image, sizes)
	if err != nil {
		return err
	}
	return writeNewFile(*output, image)
}
