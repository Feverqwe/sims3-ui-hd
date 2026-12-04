package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"

	"github.com/Feverqwe/sims3-ui-hd/internal/profilepatch"
)

const scriptBlockSize = 512

func readScriptAssembly(resource []byte) (prefix, assembly []byte, err error) {
	if len(resource) < 1+4+64+2 || resource[0] == 0 || resource[0] > 2 {
		return nil, nil, fmt.Errorf("invalid S3SA header")
	}
	header := 1 + 4 + 64
	order := binary.LittleEndian
	if resource[0] == 2 {
		header += 4 + 2*int(order.Uint32(resource[1:]))
	}
	if header > len(resource)-2 {
		return nil, nil, fmt.Errorf("truncated S3SA header")
	}
	blocks := int(order.Uint16(resource[header:]))
	if blocks == 0 || header+2+8*blocks > len(resource) || len(resource) > header+2+(8+scriptBlockSize)*blocks {
		return nil, nil, fmt.Errorf("invalid S3SA block count")
	}
	table := resource[header+2 : header+2+8*blocks]
	payload := resource[header+2+8*blocks:]
	var cursor uint64
	for position := 0; position < len(table); position += 8 {
		cursor += order.Uint64(table[position:])
	}
	cursor &= uint64(len(table) - 1)
	assembly = make([]byte, blocks*scriptBlockSize)
	for i := range blocks {
		if table[i*8]&1 != 0 {
			continue
		}
		if len(payload) < scriptBlockSize {
			return nil, nil, fmt.Errorf("truncated S3SA payload")
		}
		for j, data := range payload[:scriptBlockSize] {
			assembly[i*scriptBlockSize+j] = data ^ table[cursor]
			cursor = (cursor + uint64(data)) % uint64(len(table))
		}
		payload = payload[scriptBlockSize:]
	}
	// Retail resources can include zero padding for omitted all-zero blocks.
	if slices.ContainsFunc(payload, func(b byte) bool { return b != 0 }) {
		return nil, nil, fmt.Errorf("unexpected trailing S3SA data")
	}
	return resource[:header], assembly, nil
}

func buildScriptResource(prefix, assembly []byte) ([]byte, error) {
	blocks := (len(assembly) + scriptBlockSize - 1) / scriptBlockSize
	if blocks == 0 || blocks > math.MaxUint16 {
		return nil, fmt.Errorf("invalid S3SA assembly size")
	}
	// A zero table stores each block without obfuscation. Retain the stock
	// version fields and 64-byte header while replacing only the assembly.
	result := make([]byte, len(prefix)+2+(8+scriptBlockSize)*blocks)
	copy(result, prefix)
	binary.LittleEndian.PutUint16(result[len(prefix):], uint16(blocks))
	copy(result[len(prefix)+2+8*blocks:], assembly)
	return result, nil
}

func buildManagedPackage(source, destination string, ui, noStore bool, scale string) error {
	catalog, err := openLayoutSource(source)
	if err != nil {
		return err
	}
	defer catalog.file.Close()
	return writeTexturePackage(destination, func(add func([4]uint32, []byte) error) error {
		variant := "installer/"
		switch {
		case ui && !noStore:
			variant += "hd-store/"
		case !ui && noStore:
			variant += "stock-no-store/"
		case !ui:
			return fmt.Errorf("select an interface or No Store patch")
		}
		const scriptType = 0x073faa07
		for _, assembly := range []struct {
			name     string
			instance uint64
		}{
			{"UI.dll", 0xf7c3ade896d4e765},
			{"GameplaySystems.dll", 0x03d6c8d903ce868c},
		} {
			key := [4]uint32{scriptType, 0, uint32(assembly.instance >> 32), uint32(assembly.instance)}
			entry, found := catalog.index[key]
			if !found {
				return fmt.Errorf("stock script resource %s is missing", assembly.name)
			}
			stock, err := readPackageResource(catalog.file, catalog.size, entry)
			if err != nil {
				return err
			}
			prefix, data, err := readScriptAssembly(stock)
			if err != nil {
				return fmt.Errorf("%s: %w", assembly.name, err)
			}
			patch, err := fs.ReadFile(installerInputs, variant+assembly.name+".bsdiff")
			if err != nil {
				return err
			}
			dll, err := profilepatch.Apply(data, patch)
			if err != nil {
				return fmt.Errorf("%s: %w", assembly.name, err)
			}
			if ui && scale == "1.5" {
				profile := "hd-store"
				if noStore {
					profile = "hd-no-store"
				}
				geometry, err := fs.ReadFile(installerInputs, "installer/ui-scale-150/"+profile+"/"+assembly.name+".bsdiff")
				if err != nil {
					return err
				}
				dll, err = profilepatch.Apply(dll, geometry)
				if err != nil {
					return fmt.Errorf("%s geometry: %w", assembly.name, err)
				}
			}
			rebuilt, err := buildScriptResource(prefix, dll)
			if err != nil {
				return err
			}
			if err := add(key, rebuilt); err != nil {
				return err
			}
		}
		if ui {
			return addManagedUITuning(add, scale)
		}
		return nil
	})
}

func addManagedUITuning(add func([4]uint32, []byte) error, scale string) error {
	// GameplayData's tuning overrides these initializers in UI.dll at load time.
	const xmlType = 0x0333406c
	height, verticalOffset, buttonGap, snapDistance := 70.0, 10, 6, 100
	if scale == "1.5" {
		height, verticalOffset, buttonGap, snapDistance = 52.5, 8, 5, 75
	}
	const socialTooltipTuning = `<?xml version="1.0" encoding="utf-8"?>
<base>
  <Current_Tuning>
    <kSocialGroupHeightBuffer value="%g"></kSocialGroupHeightBuffer>
  </Current_Tuning>
</base>
`
	const interactionQueueTuning = `<?xml version="1.0" encoding="utf-8"?>
<base>
  <Current_Tuning>
    <kQueueButtonVerticalOffset value="%d"></kQueueButtonVerticalOffset>
    <kQueueButtonOffsetWidth value="%d"></kQueueButtonOffsetWidth>
    <kQueueDraggerSnapDistance value="%d"></kQueueDraggerSnapDistance>
    <kQueueMovementSpeed value="200"></kQueueMovementSpeed>
    <kQueueAcceleration value="10"></kQueueAcceleration>
    <kNumSecondsToShowTooltip value="5"></kNumSecondsToShowTooltip>
    <kToolTip_Use_ToolTipManager_Defaults value="False"></kToolTip_Use_ToolTipManager_Defaults>
    <kToolTip_HudInteraction_StartTime value="0"></kToolTip_HudInteraction_StartTime>
    <kToolTip_HudInteraction_TimeoutTime value="15"></kToolTip_HudInteraction_TimeoutTime>
    <kToolTip_HudInteraction_TransitionTime value="-1"></kToolTip_HudInteraction_TransitionTime>
    <kDiscoveryBoxTimeoutTime value="5"></kDiscoveryBoxTimeoutTime>
  </Current_Tuning>
</base>
`
	if err := add([4]uint32{xmlType, 0, 0x5c28bb69, 0xfef93035}, fmt.Appendf(nil, socialTooltipTuning, height)); err != nil {
		return err
	}
	return add([4]uint32{xmlType, 0, 0xb1d02c81, 0xadbb8811}, fmt.Appendf(nil, interactionQueueTuning, verticalOffset, buttonGap, snapDistance))
}

func runManagedProfileBuild(args []string) error {
	flags := flag.NewFlagSet("build-managed-profile", flag.ContinueOnError)
	source := flags.String("input", "", "stock gameplay.package")
	output := flags.String("output", "", "new managed override package")
	ui := flags.Bool("ui", true, "apply the HD managed fixes")
	noStore := flags.Bool("no-store", true, "disable the in-game Store")
	scale := flags.String("ui-scale", "2", "interface scale (1.5 or 2)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *source == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("build-managed-profile requires -input and -output")
	}
	if *scale != "2" && *scale != "1.5" {
		return fmt.Errorf("unsupported interface scale %q", *scale)
	}
	if *scale == "1.5" && !*ui {
		return fmt.Errorf("interface scale 1.5 requires the interface component")
	}
	if _, err := os.Lstat(*output); !os.IsNotExist(err) {
		return fmt.Errorf("choose a new managed package path: %s", *output)
	}
	return buildManagedPackage(*source, *output, *ui, *noStore, *scale)
}
