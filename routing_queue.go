package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
)

// Assembled from patches/routing-queue.S for Windows x86.
const routingQueueStub = "5356575589cf8b5c2414e8ce00000089c631edeb545356575589cf8b5c2414e8" +
	"b900000089c68b433439c675148b4f048d04768d0c8153e800000000e9950000" +
	"0031ed39c67d1a83fe10721581fe00100000730d89f2c1ea04c1e80439d07501" +
	"455389f9e8000000008973343b77187e085689f9e8000000008b471485c07c04" +
	"39c67d038977148b4f048d04768d0c8185ed750853e800000000eb3a8b41048b" +
	"5108f30f10432439d0740b0f2e4024730d8b4038ebf153e800000000eb188b70" +
	"3c89583c89433889733c39d67405895e38eb038959045d5f5e5bc20400f30f10" +
	"4324f30f2cc085c07e2b3d000100007312b800008041660f6ec8f30f59c1f30f" +
	"2cc0c33d4fc300007e05b84fc3000005000f0000c331c0c3"

const routingQueueVerifiedUIHD = "38f88d5399b4b0fc2026c5460a39630591c987f810ee8e006df1e33a6f551ab9"

func runPatchRoutingQueue(args []string) error {
	flags := flag.NewFlagSet("patch-routing-queue", flag.ContinueOnError)
	input := flags.String("input", "", "verified Steam TS3W.exe")
	output := flags.String("output", "", "path for a new patched executable")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *input == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("patch-routing-queue requires -input and -output")
	}
	image, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	switch executableHash(image) {
	case originalEXEHash, routingQueueVerifiedUIHD:
	default:
		return fmt.Errorf("unsupported TS3W.exe: expected a verified Steam 1.67.2.024037 image")
	}
	image, err = patchRoutingQueue(image)
	if err != nil {
		return err
	}
	if err := writeNewFile(*output, image); err != nil {
		return err
	}
	fmt.Printf("Built patched executable: %s\n", *output)
	return nil
}

// The caller must start from a hash-verified Steam image or a profile built from it.
func patchRoutingQueue(image []byte) ([]byte, error) {
	stock := []byte{0x53, 0x8b, 0x5c, 0x24, 0x08}
	hooks := [...]struct {
		site  uint32
		entry uint32
	}{
		{0x61df50, 0x00}, // route_insert
		{0x61dfb0, 0x15}, // route_decrease
	}
	for _, hook := range hooks {
		at := hook.site - imageBase
		if int(at)+len(stock) > len(image) || !bytes.Equal(image[at:int(at)+len(stock)], stock) {
			return nil, fmt.Errorf("unexpected routing queue instructions at %#x", hook.site)
		}
	}
	stub, err := hex.DecodeString(routingQueueStub)
	if err != nil {
		return nil, err
	}
	image, address, offset, err := appendPESection(image, stub, ".routeq", 0x60000020)
	if err != nil {
		return nil, err
	}
	for _, call := range [...]struct {
		operand uint32
		target  uint32
	}{
		{0x38, 0x61b910}, // stock_same_bucket
		{0x65, 0x61bc90}, // stock_remove
		{0x75, 0x62bd60}, // stock_resize
		{0x96, 0x61b880}, // stock_insert
		{0xb8, 0x61b880}, // stock_insert
	} {
		relative := call.target - (address + call.operand + 4)
		binary.LittleEndian.PutUint32(image[offset+int(call.operand):], relative)
	}
	for _, hook := range hooks {
		at := hook.site - imageBase
		image[at] = 0xe9
		binary.LittleEndian.PutUint32(image[at+1:], address+hook.entry-(hook.site+5))
	}
	return image, nil
}
