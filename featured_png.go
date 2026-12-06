package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// Assembled from patches/featured-png-download.S. The two trailing jumps
// are relocated after the section is mapped.
const featuredPNGDownloadStub = "9c81bc24201200003c0989000f8591000000608b0b8b410485c00f848f000000" +
	"8b700885f60f84840000008b01ff501c83f821727a89c1813e89504e47757081" +
	"7e040d0a1a0a7567817e080000000d755e817e0c49484452755583c62183e921" +
	"31d283f90c724883e90c8b060fc839c8773d817e0449454e447416817e044944" +
	"41547505ba010000008d74060c29c1ebd185c0751a85d27416817e08ae426082" +
	"750d619d6a006a006a00e900000000619de900000000"

func patchFeaturedPNGDownload(image []byte) ([]byte, error) {
	switch startupBaselineHash(image) {
	case originalEXEHash, eagimexOnlyEXEHash:
	default:
		return nil, fmt.Errorf("unsupported TS3W.exe for the featured PNG fix")
	}
	return applyFeaturedPNGDownload(image)
}

// The caller must start from a hash-verified Steam image or a profile built from it.
func applyFeaturedPNGDownload(image []byte) ([]byte, error) {
	const writer = 0x87aaf5
	const writerOffset = writer - imageBase
	const reject = 0x87aa7d
	displaced := []byte{0x6a, 0x00, 0x6a, 0x00, 0x6a, 0x00}
	if !bytes.Equal(image[writerOffset:writerOffset+len(displaced)], displaced) {
		return nil, fmt.Errorf("unexpected instructions before featured PNG file creation")
	}
	stub, err := hex.DecodeString(featuredPNGDownloadStub)
	if err != nil {
		return nil, err
	}
	image, address, offset, err := appendPESection(image, stub, ".featpng", 0x60000020)
	if err != nil {
		return nil, err
	}
	const resumeJump, rejectJump = 0xaa, 0xb1
	resume := uint32(writer + len(displaced))
	binary.LittleEndian.PutUint32(image[offset+resumeJump+1:], resume-(address+resumeJump+5))
	binary.LittleEndian.PutUint32(image[offset+rejectJump+1:], reject-(address+rejectJump+5))
	image[writerOffset] = 0xe9
	binary.LittleEndian.PutUint32(image[writerOffset+1:], address-(writer+5))
	image[writerOffset+5] = 0x90
	return image, nil
}
