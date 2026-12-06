package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/Feverqwe/sims3-ui-hd/internal/setup"
)

// Assembled from patches/managed-mod-list.S.
const managedModListStub = "608b74242c8b7c243089f929f1ba0000000039d10f82ba00000089fd29d539f5" +
	"747189e829f00fb74dfe6683f92f740a6683f95c0f859a00000083f802745483" +
	"f80a0f828c0000000fb74df66683c9206683f96d757e0fb74df86683c9206683" +
	"f96f75700fb74dfa6683c9206683f96475620fb74dfc6683c9206683f9737554" +
	"83f80a740e66837df42f740766837df45c754189eeba000000000fb7066683f8" +
	"41720a6683f85a77046683c8206683f85c750466b82f00663b02751883c60283" +
	"c20239fe72d461c744240800000000e90000000061f644243404e900000000"

func patchManagedModList(image []byte) ([]byte, error) {
	const site = 0xec3655
	const at = site - imageBase
	const cleanup = 0xec3698
	original := []byte{0xf6, 0x44, 0x24, 0x34, 0x04}
	if len(image) < at+len(original) || !bytes.Equal(image[at:at+len(original)], original) {
		return nil, fmt.Errorf("unexpected Steam script mod name lookup instructions")
	}
	stub, err := hex.DecodeString(managedModListStub)
	if err != nil {
		return nil, err
	}
	const pathSize, pathAddress = 0x0e, 0x96
	const finishJump, resumeJump = 0xcf, 0xda
	path := utf16.Encode([]rune(strings.ToLower(setup.ManagedModListPath)))
	binary.LittleEndian.PutUint32(stub[pathSize:], uint32(len(path)*2))
	pathOffset := uint32(len(stub))
	for _, unit := range path {
		stub = binary.LittleEndian.AppendUint16(stub, unit)
	}
	image, address, offset, err := appendPESection(image, stub, ".modlist", 0x60000020)
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint32(image[offset+pathAddress:], address+pathOffset)
	binary.LittleEndian.PutUint32(image[offset+finishJump+1:], cleanup-(address+finishJump+5))
	binary.LittleEndian.PutUint32(image[offset+resumeJump+1:], site+5-(address+resumeJump+5))
	image[at] = 0xe9
	binary.LittleEndian.PutUint32(image[at+1:], address-(site+5))
	return image, nil
}
