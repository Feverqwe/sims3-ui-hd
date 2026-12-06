package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const originalEXEHash = "10b2423e2368e161774462b0ef1960231ad0af298d564a7bb6a6e78c5e880609"
const eagimexOnlyEXEHash = "e79ba79cc94c20f139c6b2a805333ec495a8905d98b7a4a9b17aaa8590c607bd"
const patchedEXEHash = "6f3bbe3bbe7cd0b389053de0e65cfc9f12fea1add79349b6f64324a9d6a784fa"

const imageBase = 0x400000
const cleanupAddress = 0xF94980

// Assembled from patches/eagimex-cleanup.S at cleanupAddress.
const cleanupCode = "5589e58b451083ec1031c9894df8894df0e9432848ffcccccccccccccccccccc" +
	"cccccccccccccccccccccccccccccccc89c785ff897dfc897df0e9472848ffcc" +
	"ccccccccccccccccccccccccccccccccff75f8e8c8174bffff75f0e8c0174bff" +
	"5f5e31c05b89ec5dc3"

var cleanupHooks = [...]struct {
	address  int
	original string
	target   int
}{
	{0x4171D0, "558bec8b451083ec0c", cleanupAddress},
	{0x4171FF, "8bf885ff897dfc", cleanupAddress + 0x30},
	{0x41747C, "5f5e33c05b8be55dc3", cleanupAddress + 0x50},
}

func patch4K(image []byte) ([]byte, error) {
	if startupBaselineHash(image) != originalEXEHash {
		return nil, fmt.Errorf("unsupported TS3W.exe: expected the original Steam Windows executable with optional offline and intro-skip fixes")
	}

	if err := applyEAGimex(image); err != nil {
		return nil, err
	}
	image, err := applyFeaturedPNGDownload(image)
	if err != nil {
		return nil, err
	}
	if startupBaselineHash(image) != patchedEXEHash {
		return nil, fmt.Errorf("patched executable did not match the verified build")
	}
	return image, nil
}

func applyEAGimex(image []byte) error {
	pe := int(binary.LittleEndian.Uint32(image[0x3c:]))
	section := pe + 24 + int(binary.LittleEndian.Uint16(image[pe+20:]))
	stub, err := hex.DecodeString(cleanupCode)
	if err != nil {
		return err
	}
	offset := cleanupAddress - imageBase
	end := offset + len(stub)
	if !bytes.Equal(image[offset:end], make([]byte, len(stub))) {
		return fmt.Errorf("expected unused executable padding")
	}

	for _, hook := range cleanupHooks {
		expected, err := hex.DecodeString(hook.original)
		if err != nil {
			return err
		}
		offset := hook.address - imageBase
		code := image[offset : offset+len(expected)]
		if !bytes.Equal(code, expected) {
			return fmt.Errorf("unexpected original instructions at %#x", hook.address)
		}
		code[0] = 0xe9
		binary.LittleEndian.PutUint32(code[1:], uint32(int32(hook.target-hook.address-5)))
		for i := 5; i < len(code); i++ {
			code[i] = 0x90
		}
	}

	copy(image[offset:end], stub)
	binary.LittleEndian.PutUint32(image[section+8:], uint32(end-0x1000))
	return nil
}
