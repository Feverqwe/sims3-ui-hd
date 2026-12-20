package main

import (
	"bytes"
	"debug/pe"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const (
	routeWaterLoaderAddress = 0x12c4000
	routeWaterStateAddress  = 0x12c5000
	routeCandidateDispatch  = routeWaterLoaderAddress + 0x30
	routeTypeDispatch       = routeWaterLoaderAddress + 0x60
	routeWaterWorldLoad     = routeWaterLoaderAddress + 0x5c0
	routeWaterCellIndex     = routeWaterLoaderAddress + 0x700
)

// Windows x86 .text from patches/route-water-loader.S.
const routeWaterLoader = "a104502c0185c07517833d00502c010075099c60e877000000619de940c535" +
	"ffffe09090909090909090909090909090a108502c0185c07517833d00502c" +
	"010075099c60e847000000619de9603d3affffe09090909090909090909090" +
	"909090a10c502c0185c07517833d00502c010075099c60e817000000619de9" +
	"30453affffe0909090909090909090909090909031c0ba01000000f00fb115" +
	"00502c0175555589e55381ec0002000083e4f00fae0424ff158053f90089c3" +
	"6a006a006a0068f7402c016a006a00ff154452f90085c0740950ff159853f9" +
	"00eb0ac70500502c010200000053ff151451f9000fae0c248d65fc5b5dc353" +
	"56680d422c01ff150851f90085c00f84f0000000681a422c0150ff150451f9" +
	"0085c00f84dc00000068000a00006a006801432c01ffd085c00f84c6000000" +
	"89c66838422c0156ff150451f90085c0741bffd083f80175146829422c0156" +
	"ff150451f90089c3891d04502c016848422c0156ff150451f900a308502c01" +
	"6862422c0156ff150451f900a30c502c01687f422c0156ff150451f900a310" +
	"502c016890422c0156ff150451f900a314502c0168a1422c0156ff150451f9" +
	"00a318502c0168b1422c0156ff150451f900a31c502c0168c2422c0156ff15" +
	"0451f900a320502c0168d8422c0156ff150451f900a324502c0168e8422c01" +
	"56ff150451f900a328502c01c70500502c01020000005e5b31c0c204006b65" +
	"726e656c33322e646c6c004c6f61644c696272617279457857005374616e64" +
	"576174657250617468005374616e645761746572526561647900466f637573" +
	"6564526f75746543616e6469646174655363616e00466f6375736564526f75" +
	"746543616e6469646174654861735479706500526f7574654c6f674578706c" +
	"6963697400526f7574654c6f67496d706c6963697400526f7574654c6f6750" +
	"72696d61727900526f7574654c6f6746616c6c6261636b00526f7574654c6f" +
	"674c6f745472616e736974696f6e00526f7574654c6f674d616e6167657200" +
	"526f7574654c6f63616c5472616e736974696f6e4c6f6f7000530069006d00" +
	"73003300550049004800440052006f007500740065002e0064006c006c0000" +
	"00909090909090909090909090909090909090909090909090909090909090" +
	"90909090909090909090909090909090909090909090909090909090909090" +
	"90909090909090909090909090909090909090909090909090909090909090" +
	"90909090909090909090909090909090909090909090909090909090909090" +
	"90909090909090909090909090909090909090909090909090909090909090" +
	"90909090909090909090909090909090909090909090909090909090909090" +
	"90909090909090909090909090909090909090909090909090909090909090" +
	"90a110502c0185c07517833d00502c010075099c60e877fcffff619de9e000" +
	"0000ffe09090909090909090909090909090a114502c0185c07517833d0050" +
	"2c010075099c60e847fcffff619de9c0000000ffe090909090909090909090" +
	"90909090a118502c0185c07517833d00502c010075099c60e817fcffff619d" +
	"e9d0d639ffffe09090909090909090909090909090a11c502c0185c0751783" +
	"3d00502c010075099c60e8e7fbffff619de9a0d639ffffe090909090909090" +
	"90909090909090a120502c0185c07517833d00502c010075099c60e8b7fbff" +
	"ff619de920a035ffffe0909090909090909090909090909090909090909090" +
	"9090909090909090905589e583e4f0e9bbfd49ff909090909083ec580f57c0" +
	"e9bbfc49ff909090909081ecd8000000e9bb8156ff90909090909090909090" +
	"9090909090909090909090a124502c0185c07517833d00502c010075099c60" +
	"e837fbffff619de9c0ffffffffe09090909090909090909090909090909090" +
	"90909090909090909090909090eb5ea128502c0185c0751d833d00502c0100" +
	"75099c60e8f5faffff619d8b47188b4814e9a0a035ff89e1575551ffd083c4" +
	"0c89c689d3e91ea235ff90909090909c60e8c9faffff619de9c21b57ff" +
	"9090909090909090909090909090909090908b450885c074b68b405025" +
	"1f0080003d0000800075a752ff7508e89c00000083c4045a85c07496e9" +
	"76ffffff90909090909090909090909090909090909090908b44242425" +
	"1f0080003d000080007560ff7424046895462c0164ff35000000006489" +
	"2500000000ff742440ff742440ff742440ff742440ff742440ff742440" +
	"ff742440ff742440ff742440ff742440ff742440ff742440ff742440e8" +
	"30ca37ff8b14246489150000000083c40cc23400e91bca37ffb8010000" +
	"00c353568b74240c8b764085f6743c64a100000000648b0d0800000064" +
	"8b150400000083ea0cbb4000000039c8721c39d07718a9030000007511" +
	"81780495462c01740d8d48048b004b75e031c05e5bc33970080f94c00f" +
	"b6c05e5bc3"

// Continuation of the same .text section, used with the water routing profile.
const routeWaterCellIndexCode = "9090909090909090909090a12c502c0185c075225351b8010000000fa2" +
	"b850d86600f7c1010000007405b82d472c01595ba32c502c01ffe08b54" +
	"24045683ec08d93c240fb70424f7d0a83f7533d944241cd8a2b8000000" +
	"dd0c248b3424c1ee020faf7104d9442414d8a2b4000000dd0c248b0424" +
	"c1e80201f083c4085ec2100083c4085ee9d2903aff"

//go:embed installer/native-route-neighbor-loader.bin
var routeNeighborLoader []byte

func patchNativeRouteWater(image []byte, routing nativeRoutingOptions) ([]byte, error) {
	type routeTransfer struct {
		site, stock, replacement int
		opcode                   byte
	}
	type routeEntry struct {
		site, replacement int
		prefix            string
	}
	var transfers []routeTransfer
	if routing.waterRoute {
		transfers = append(transfers,
			routeTransfer{0x671afd, 0x620560, routeWaterLoaderAddress, 0xe8},
			routeTransfer{0x658e92, 0x66d850, routeWaterCellIndex, 0xe8},
		)
	}
	if routing.waterRoute || routing.localRouteLoop {
		transfers = append(transfers, routeTransfer{0x8353fa, 0x836190, routeWaterWorldLoad, 0xe9})
	}
	if routing.focusedRouteFilters {
		transfers = append(transfers,
			routeTransfer{0x66b0d8, 0x667db0, routeCandidateDispatch, 0xe8},
			routeTransfer{0x66c28c, 0x6685b0, routeTypeDispatch, 0xe8},
			routeTransfer{0x66c3bc, 0x6685b0, routeTypeDispatch, 0xe8},
			routeTransfer{0x6688d6, 0x6685b0, routeTypeDispatch, 0xe9},
		)
	}
	var entries []routeEntry
	if routing.nativeRouteLog {
		transfers = append(transfers,
			routeTransfer{0x81bf79, 0x661b50, routeWaterLoaderAddress + 0x460, 0xe8},
			routeTransfer{0x81c67a, 0x661b50, routeWaterLoaderAddress + 0x490, 0xe8},
			routeTransfer{0x632c1a, 0x61e500, routeWaterLoaderAddress + 0x4c0, 0xe8},
			routeTransfer{0x633594, 0x61e500, routeWaterLoaderAddress + 0x4c0, 0xe8},
		)
		entries = []routeEntry{
			{0x7642c0, routeWaterLoaderAddress + 0x400, "\x55\x8b\xec\x83\xe4\xf0"},
			{0x7641d0, routeWaterLoaderAddress + 0x430, "\x83\xec\x58\x0f\x57\xc0"},
			{0x82c6e0, routeWaterLoaderAddress + 0x540, "\x81\xec\xd8\x00\x00\x00"},
		}
	}
	if routing.localRouteLoop {
		transfers = append(transfers, routeTransfer{0x65f582, 0x6410b0, routeWaterLoaderAddress + 0x620, 0xe8})
		entries = append(entries, routeEntry{0x61e642, routeWaterLoaderAddress + 0x580,
			"\x8b\x47\x18\x8b\x48\x14"})
	}

	var searcherVtable uint32
	if routing.neighborReuse {
		parsed, err := pe.NewFile(bytes.NewReader(image))
		if err != nil {
			return nil, err
		}
		searcherVtable, err = routeRawOffset(parsed, 0xfea5c0, 4)
		if err != nil || uint64(searcherVtable)+4 > uint64(len(image)) ||
			binary.LittleEndian.Uint32(image[searcherVtable:]) != 0x61eb20 {
			return nil, fmt.Errorf("unexpected Steam candidate searcher destructor")
		}
		transfers = append(transfers, routeTransfer{0x82c7ad, 0x81b2a0, routeWaterLoaderAddress + 0x7b0, 0xe8})
		entries = append(entries,
			routeEntry{0x61e320, routeWaterLoaderAddress + 0xf00, "\x53\x8b\x5c\x24\x08"},
			routeEntry{0x635b70, routeWaterLoaderAddress + 0xf48, "\x83\xec\x54\x53\x55"},
			routeEntry{0x82b810, routeWaterLoaderAddress + 0x7d0, "\x55\x8b\xe9\x80\xbd\x74\x09\x00\x00\x00"},
			routeEntry{0x62d530, routeWaterLoaderAddress + 0x780, "\x83\xec\x08\x53\x55"},
			routeEntry{0x62c1c0, routeWaterLoaderAddress + 0x797, "\x8b\x54\x24\x0c\x53"},
			routeEntry{0xab1e60, routeWaterLoaderAddress + 0x3e8, "\x53\x8b\x5c\x24\x08"},
			routeEntry{0x666a53, routeWaterLoaderAddress + 0x920, "\x0f\x84\xfb\x00\x00\x00"},
			routeEntry{0x666b50, routeWaterLoaderAddress + 0x990, "\xc6\x43\x4c\x00\x5f\x5e\x5d\x5b"},
			routeEntry{0x66a327, routeWaterLoaderAddress + 0xc00, "\x8b\x47\x08\x89\x46\x08"},
			routeEntry{0x66a050, routeWaterLoaderAddress + 0xc40, "\x8b\x40\x04\x24\x03"},
			routeEntry{0x66a0eb, routeWaterLoaderAddress + 0xc80, "\x8b\x54\x8a\x0c\xc1\xe1\x08"},
			routeEntry{0x669fb0, routeWaterLoaderAddress + 0xcc0, "\x8b\x44\x24\x04\x3b\x41\x0c"},
			routeEntry{0x669fbe, routeWaterLoaderAddress + 0xd00, "\x3b\x41\x10\x75\x08"},
			routeEntry{0x669fcb, routeWaterLoaderAddress + 0xd40, "\x3b\x41\x14\x75\x08"},
			routeEntry{0x669fd8, routeWaterLoaderAddress + 0xd80, "\x33\xd2\x3b\x41\x18"},
		)
	}

	for _, entry := range entries {
		at := entry.site - imageBase
		if at+len(entry.prefix) > len(image) || !bytes.Equal(image[at:at+len(entry.prefix)], []byte(entry.prefix)) {
			return nil, fmt.Errorf("unexpected Steam planner entry at %#x", entry.site)
		}
	}
	for _, transfer := range transfers {
		offset := transfer.site - imageBase
		if offset+5 > len(image) || image[offset] != transfer.opcode ||
			binary.LittleEndian.Uint32(image[offset+1:]) != uint32(transfer.stock-transfer.site-5) {
			return nil, fmt.Errorf("unexpected Steam routing instruction at %#x", transfer.site)
		}
	}

	loader := routeNeighborLoader
	stateSize := 0x84
	if !routing.neighborReuse {
		loaderCode := routeWaterLoader
		stateSize = 44
		if routing.waterRoute {
			loaderCode += routeWaterCellIndexCode
			stateSize += 4 // Cached native or SSE3 water-cell index function.
		}
		var err error
		loader, err = hex.DecodeString(loaderCode)
		if err != nil {
			return nil, err
		}
	}
	image, codeAddress, _, err := appendPESection(image, loader, ".watergo", 0x60000020)
	if err != nil {
		return nil, err
	}
	image, stateAddress, _, err := appendPESection(image, make([]byte, stateSize), ".waterst", 0xc0000040)
	if err != nil {
		return nil, err
	}
	if codeAddress != routeWaterLoaderAddress || stateAddress != routeWaterStateAddress {
		return nil, fmt.Errorf("cannot place the Steam routing loader at its required addresses")
	}
	for _, transfer := range transfers {
		offset := transfer.site - imageBase
		binary.LittleEndian.PutUint32(image[offset+1:], uint32(transfer.replacement-transfer.site-5))
	}
	if routing.neighborReuse {
		binary.LittleEndian.PutUint32(image[searcherVtable:], routeWaterLoaderAddress+0xf90)
	}
	for _, entry := range entries {
		offset := entry.site - imageBase
		image[offset] = 0xe9
		for i := 5; i < len(entry.prefix); i++ {
			image[offset+i] = 0x90
		}
		binary.LittleEndian.PutUint32(image[offset+1:], uint32(entry.replacement-entry.site-5))
	}
	return image, nil
}
