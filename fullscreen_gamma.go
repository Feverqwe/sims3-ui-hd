package main

import (
	"bytes"
	"fmt"
)

func patchFullscreenGamma(image []byte) error {
	const offset = 0x610e54 - imageBase
	original := []byte{0xc6, 0x46, 0x27, 0x01}
	if len(image) < offset+len(original) || !bytes.Equal(image[offset:offset+len(original)], original) {
		return fmt.Errorf("unexpected Steam renderer gamma initialization")
	}
	// Use the game's shader path so gamma correction is part of the rendered frame.
	image[offset+3] = 0
	return nil
}
