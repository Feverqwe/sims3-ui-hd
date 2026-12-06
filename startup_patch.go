package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
)

func runPatchStartup(args []string) error {
	flags := flag.NewFlagSet("patch-startup", flag.ContinueOnError)
	input := flags.String("input", "", "supported Steam TS3W.exe with optional 4K, offline and intro-skip fixes")
	output := flags.String("output", "", "path for a new patched executable")
	offline := flags.Bool("offline", false, "prevent the game's WinINet sessions")
	skipIntro := flags.Bool("skip-intro", false, "skip the startup movies")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *output == "" || flags.NArg() != 0 || !(*offline || *skipIntro) {
		return fmt.Errorf("patch-startup requires -input, -output, and at least one of -offline or -skip-intro")
	}
	image, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	if err := patchStartup(image, *offline, *skipIntro); err != nil {
		return err
	}
	if err := writeNewFile(*output, image); err != nil {
		return err
	}
	fmt.Printf("Built patched executable: %s\n", *output)
	return nil
}

type startupEdit struct {
	address int
	before  []byte
	after   []byte
}

var offlineEdits = makeOfflineEdits()

func makeOfflineEdits() []startupEdit {
	// The second InternetOpenA caller reaches this success block only when it
	// has a session handle. Both callers instead use it as a stdcall stub.
	const disconnected = 0x9f5832
	edits := []startupEdit{{
		address: disconnected,
		before:  []byte{0x68, 0xb0, 0x56, 0x9f, 0x00, 0x50, 0xff, 0x15, 0x84, 0x59, 0xf9, 0x00, 0xb0, 0x01, 0x59, 0xc3},
		after: []byte{
			0x68, 0x83, 0x2f, 0x00, 0x00, // push ERROR_INTERNET_DISCONNECTED
			0xff, 0x15, 0x14, 0x51, 0xf9, 0x00, // call [SetLastError]
			0x33, 0xc0, // return a null handle
			0xc2, 0x14, 0x00, // pop the five InternetOpenA arguments
		},
	}}
	for _, address := range []int{0x9f52fd, 0x9f581a} {
		call := []byte{0xe8, 0, 0, 0, 0, 0x90}
		binary.LittleEndian.PutUint32(call[1:5], uint32(int32(disconnected-address-5)))
		edits = append(edits, startupEdit{address, []byte{0xff, 0x15, 0x88, 0x59, 0xf9, 0x00}, call})
	}
	return edits
}

// Clear EALogo, MaxisLogo, Sims3Logo and Intro before the dispatcher
// chooses a state. The pending-state mask and active-state pointer can
// compare equal only when both are zero.
var introEdits = []startupEdit{{
	address: 0xec6c33,
	before:  []byte{0x8b, 0x4e, 0x04, 0x85, 0xc9, 0x75, 0x04}, // mov; test; jne
	after:   []byte{0x83, 0x66, 0x04, 0xe1, 0x8b, 0x4e, 0x04}, // and [esi+4], -31; mov ecx, [esi+4]
}}

func patchStartup(image []byte, offline, skipIntro bool) error {
	switch startupBaselineHash(image) {
	case originalEXEHash, eagimexOnlyEXEHash, patchedEXEHash:
	default:
		return fmt.Errorf("unsupported TS3W.exe: expected Steam 1.67 with optional 4K, offline and intro-skip fixes")
	}

	if offline {
		applyStartupEdits(image, offlineEdits)
	}
	if skipIntro {
		applyStartupEdits(image, introEdits)
	}
	return nil
}

func applyStartupEdits(image []byte, edits []startupEdit) {
	for _, edit := range edits {
		copy(image[edit.address-imageBase:], edit.after)
	}
}

func startupBaselineHash(image []byte) string {
	// Only normalize a complete, byte-for-byte match for each startup feature.
	// The caller still checks the hash of the entire normalized executable.
	var base []byte
	for _, edits := range [][]startupEdit{offlineEdits, introEdits} {
		if !hasStartupEdits(image, edits) {
			continue
		}
		if base == nil {
			base = bytes.Clone(image)
		}
		for _, edit := range edits {
			copy(base[edit.address-imageBase:], edit.before)
		}
	}
	if base == nil {
		base = image
	}
	return executableHash(base)
}

func executableHash(image []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(image))
}

func hasStartupEdits(image []byte, edits []startupEdit) bool {
	for _, edit := range edits {
		start := edit.address - imageBase
		end := start + len(edit.after)
		if end > len(image) || !bytes.Equal(image[start:end], edit.after) {
			return false
		}
	}
	return true
}
