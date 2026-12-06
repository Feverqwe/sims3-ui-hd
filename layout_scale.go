package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	styleResource        = 0x025c90a6
	layoutScale150       = 1.5 / 2
	compactNineSliceMask = "514" // 0x202 in compact-nine-slice-mask.S.
)

type layoutProperty struct {
	name, kind, value, key string
	start, end, drawable   int
}

var layoutPropertyValue = regexp.MustCompile(`\svalue\s*=\s*(?:"([^"]*)"|'([^']*)')`)

func layoutProperties(data []byte) ([]layoutProperty, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	properties := []layoutProperty{}
	parents := []int{0}
	for {
		start := int(decoder.InputOffset())
		token, err := decoder.Token()
		if err == io.EOF {
			return properties, nil
		}
		if err != nil {
			return nil, err
		}
		if _, ok := token.(xml.EndElement); ok {
			parents = parents[:len(parents)-1]
			continue
		}
		node, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		parent := parents[len(parents)-1]
		drawable := 0
		if node.Name.Local == "object" {
			for _, attr := range node.Attr {
				if attr.Name.Local == "cls" && attr.Value == "StdDrawable" {
					drawable = start + 1
					break
				}
			}
		}
		parents = append(parents, drawable)
		if node.Name.Local != "prop" {
			continue
		}
		property := layoutProperty{start: start, end: int(decoder.InputOffset()), drawable: parent}
		for _, attr := range node.Attr {
			switch attr.Name.Local {
			case "name":
				property.name = attr.Value
			case "type":
				property.kind = attr.Value
			case "value":
				property.value = attr.Value
			case "key":
				property.key = attr.Value
			}
		}
		properties = append(properties, property)
	}
}

// Only properties changed by the audited HD profile are candidates. The other
// changes in that profile are flags, centering ratios and the options row count.
var scalableLayoutProperties = map[string]string{
	"Area": "rectf", "CaptionOffset": "pointf", "Dimensions": "pointf", "Offset": "pointf",
	"ScaleFactor": "pointf", "Scale": "float",
	"Left": "float", "Top": "float", "Right": "float", "Bottom": "float",
	"CellArea": "pointf", "CellPadding": "rectf", "GridPadding": "rectf",
	"GridClipPadding": "rectf", "HoverEffectsClip": "rectf",
	"RowHeight": "uint32", "MinThumbSize": "int32", "ArrowDelta": "int32", "PageOverlap": "int32",
	"ScrollBarPadding": "float", "PulldownVerticalOffset": "float", "Subtract Height Buffer": "float",
	"DefaultColumnWidth": "float", "DefaultRowHeight": "float",
	"MinWidth": "float", "MinHeight": "float", "MaxWidth": "float", "MaxHeight": "float",
	"Horizontal-MaxWidth": "float", "Vertical-MaxHeight": "float",
}

func scaleLayoutGeometry(key [4]uint32, stock, hd []byte, masks *compactMaskSources) ([]byte, error) {
	// The Style Guide keeps its stock geometry. Its altered scales compensate
	// for the physical density of the texture backing.
	if key == [4]uint32{layoutResource, 0, 0x0a5e033d, 0x7797bde8} {
		return hd, nil
	}
	original, err := layoutProperties(stock)
	if err != nil {
		return nil, err
	}
	doubled, err := layoutProperties(hd)
	if err != nil {
		return nil, err
	}
	if len(original) != len(doubled) {
		return nil, fmt.Errorf("stock and HD layout property counts differ")
	}
	maskKeys := make(map[int]string)
	for _, property := range doubled {
		if property.drawable != 0 && property.name == "HitMask" && property.key != "" {
			maskKeys[property.drawable] = strings.ToLower(property.key)
		}
	}
	var layout bytes.Buffer
	last := 0
	for i, property := range doubled {
		before := original[i]
		if before.name != property.name || before.kind != property.kind {
			return nil, fmt.Errorf("stock and HD layout properties differ at %s", property.name)
		}
		kind, scalable := scalableLayoutProperties[property.name]
		var scaled string
		maskKey := maskKeys[property.drawable]
		switch {
		case property.name == "ScaleType" && property.value == "2" && maskKey != "":
			doubled, err := masks.isDoubled(maskKey)
			if err != nil {
				return nil, err
			}
			if !doubled {
				continue
			}
			scaled = compactNineSliceMask
		case property.value != before.value && scalable && kind == property.kind:
			scaled, err = scaleLayoutValue(before, property)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", property.name, err)
			}
		default:
			continue
		}
		match := layoutPropertyValue.FindSubmatchIndex(hd[property.start:property.end])
		if match == nil {
			return nil, fmt.Errorf("missing layout value attribute for %s", property.name)
		}
		start, end := match[2], match[3]
		if start < 0 {
			start, end = match[4], match[5]
		}
		layout.Write(hd[last : property.start+start])
		layout.WriteString(scaled)
		last = property.start + end
	}
	layout.Write(hd[last:])
	return layout.Bytes(), nil
}

func scaleLayoutValue(stock, hd layoutProperty) (string, error) {
	original := strings.Split(stock.value, ",")
	doubled := strings.Split(hd.value, ",")
	if len(original) != len(doubled) {
		return "", fmt.Errorf("stock and HD layout values have different lengths")
	}
	for i, value := range doubled {
		before, err := strconv.ParseFloat(strings.TrimSpace(original[i]), 64)
		if err != nil {
			return "", err
		}
		after, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return "", err
		}
		// Components untouched in the doubled profile include negative limits
		// used as sentinels in the native layout reader.
		if before == after {
			continue
		}
		scaled := after * layoutScale150
		if hd.kind == "int32" || hd.kind == "uint32" {
			scaled = math.Round(scaled)
		}
		doubled[i] = strconv.FormatFloat(scaled, 'f', -1, 64)
	}
	return strings.Join(doubled, ","), nil
}

var textMetric = regexp.MustCompile(`(?im)^([ \t]*(?:font-size|line-spacing)[ \t]*:[ \t]*)([0-9]+(?:\.[0-9]+)?)(?:pt|px)?[ \t]*;`)

func scaleTextStyle(hd []byte) []byte {
	var style bytes.Buffer
	last := 0
	for _, match := range textMetric.FindAllSubmatchIndex(hd, -1) {
		value, err := strconv.ParseFloat(string(hd[match[4]:match[5]]), 64)
		if err != nil {
			continue
		}
		style.Write(hd[last:match[4]])
		style.WriteString(strconv.FormatFloat(value*layoutScale150, 'f', -1, 64))
		last = match[5]
	}
	style.Write(hd[last:])
	// Glyph-effect operands are integers. The brush diameter includes its
	// center, so scale the radius and then restore the center pixel.
	return []byte(textEffects150.Replace(style.String()))
}

var textEffects150 = strings.NewReplacer(
	"\nSetGlyphBrush 0 9 1 .8", "\nSetGlyphBrush 0 7 1 .8",
	"\nSetGlyphHSpace 4 2", "\nSetGlyphHSpace 3 2",
	"\nSetGlyphOffset 4 4", "\nSetGlyphOffset 3 3",
	"\nApplyBoxBlur 4 1 2", "\nApplyBoxBlur 3 1 2",
)
