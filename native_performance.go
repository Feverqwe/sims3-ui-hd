package main

import (
	"bytes"
	"compress/gzip"
	"debug/pe"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
)

//go:embed installer/native-performance.json.gz
var nativePerformancePatch []byte

type performancePatch struct {
	Edits []struct {
		Address uint32
		Before  []byte
		After   []byte
	}
	Sections []struct {
		Name    string
		Address uint32
		Flags   uint32
		Data    []byte
	}
}

// Apply the reviewed stand code to a profile built from verified Steam bytes.
// The helper sections keep the tested addresses so all linked calls and data references remain valid.
func patchNativePerformance(image []byte, routing nativeRoutingOptions) ([]byte, error) {
	zipped, err := gzip.NewReader(bytes.NewReader(nativePerformancePatch))
	if err != nil {
		return nil, err
	}
	defer zipped.Close()
	data, err := io.ReadAll(zipped)
	if err != nil {
		return nil, err
	}
	var patch performancePatch
	if err := json.Unmarshal(data, &patch); err != nil {
		return nil, err
	}
	for _, edit := range patch.Edits {
		at := int(edit.Address) - imageBase
		if at < 0 || len(edit.Before) == 0 || len(edit.Before) != len(edit.After) ||
			at > len(image)-len(edit.Before) || !bytes.Equal(image[at:at+len(edit.Before)], edit.Before) {
			return nil, fmt.Errorf("unexpected Steam performance patch input at %#x", edit.Address)
		}
	}
	headers, err := pe.NewFile(bytes.NewReader(image))
	if err != nil {
		return nil, err
	}
	defer headers.Close()
	optional, ok := headers.OptionalHeader.(*pe.OptionalHeader32)
	if !ok || optional.ImageBase != imageBase || len(patch.Sections) == 0 {
		return nil, fmt.Errorf("expected the Steam x86 performance patch layout")
	}
	optimizedSearch := routing.waterRoute && routing.localRouteLoop && !routing.nativeRouteLog && !routing.focusedRouteFilters
	// Profiles without the full interface have fewer sections. Keep the
	// section RVAs contiguous for the Windows image loader.
	gap := int(patch.Sections[0].Address) - imageBase - int(optional.SizeOfImage)
	if gap > 0 {
		image, _, _, err = appendPESection(image, make([]byte, gap), ".perfpad", 0x40000040)
		if err != nil {
			return nil, err
		}
	}
	for _, section := range patch.Sections {
		if optimizedSearch && section.Name == ".candflt" {
			section.Data, err = patchCandidateFilter(section.Data, section.Address)
			if err != nil {
				return nil, err
			}
		}
		var address uint32
		image, address, _, err = appendPESection(image, section.Data, section.Name, section.Flags)
		if err != nil {
			return nil, err
		}
		if address != section.Address {
			return nil, fmt.Errorf("cannot place %s at the required address %#x", section.Name, section.Address)
		}
	}
	for _, edit := range patch.Edits {
		copy(image[edit.Address-imageBase:], edit.After)
	}
	if routing.waterRoute || routing.focusedRouteFilters || routing.nativeRouteLog || routing.localRouteLoop {
		image, err = patchNativeRouteWater(image, routing)
		if err != nil {
			return nil, err
		}
	}
	if optimizedSearch {
		return patchRouteSearch(image)
	}
	return image, nil
}

func patchRegionalPerformance(image []byte) ([]byte, error) {
	var err error
	for _, patch := range [...]func([]byte) ([]byte, error){appendStairRouteFix, appendDryWalkProfile, appendRegionalRoutingProfile} {
		image, err = patch(image)
		if err != nil {
			return nil, err
		}
	}
	return image, nil
}
