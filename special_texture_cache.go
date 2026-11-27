package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io/fs"
	"os"
	"path/filepath"
)

type specialTextureRecipe struct {
	textureRecipe
	Archive   string `json:"archive"`
	Backing   bool   `json:"backing"`
	Crop      []int  `json:"crop"`
	Delta     string `json:"delta"`
	Method    string `json:"method"`
	SHA       string `json:"sha256"`
	SourceKey string `json:"source_key"`
	StockHash string `json:"stock_sha256"`
	Edit      *struct {
		Image  string `json:"image"`
		Mask   string `json:"mask"`
		Origin [2]int `json:"origin"`
	} `json:"edit"`
}

func textureRectangle(values []int, bounds image.Rectangle) (image.Rectangle, error) {
	if len(values) != 4 || values[0] >= values[2] || values[1] >= values[3] {
		return image.Rectangle{}, fmt.Errorf("invalid texture rectangle %v", values)
	}
	area := image.Rect(values[0], values[1], values[2], values[3])
	if !area.In(bounds) {
		return image.Rectangle{}, fmt.Errorf("texture rectangle %v outside %v", area, bounds)
	}
	return area, nil
}

func modelTile(source *image.NRGBA, cache string) (*image.NRGBA, error) {
	digest, err := hex.DecodeString(thumbnailModelHash)
	if err != nil {
		return nil, err
	}
	withDimensions := binary.LittleEndian.AppendUint32(digest, uint32(source.Rect.Dx()))
	withDimensions = binary.LittleEndian.AppendUint32(withDimensions, uint32(source.Rect.Dy()))
	withDimensions = append(withDimensions, make([]byte, 8)...)
	name := layoutDigest(append(withDimensions, source.Pix...))
	data, err := os.ReadFile(filepath.Join(cache, name+".png"))
	if err != nil {
		return nil, err
	}
	size, valid := imageExtent(data)
	if !valid || size != (pngExtent{uint32(source.Rect.Dx() * 2), uint32(source.Rect.Dy() * 2)}) ||
		len(data) < 26 || data[24] != 8 || data[25] != 2 {
		return nil, fmt.Errorf("invalid cached RGB atlas tile %s", name)
	}
	return decodeTexture(data)
}

func assembleCachedAtlas(source *image.NRGBA, tiles [][4]int, cache string) (*image.NRGBA, error) {
	width, height := source.Rect.Dx(), source.Rect.Dy()
	double := resampleTexture(source, width*2, height*2, lanczosSample)
	for _, edges := range tiles {
		area, err := textureRectangle(edges[:], source.Rect)
		if err != nil {
			return nil, err
		}
		tile, err := modelTile(cropTexture(source, area), cache)
		if err != nil {
			return nil, err
		}
		target := image.Rectangle{Min: area.Min.Mul(2), Max: area.Max.Mul(2)}
		draw.Draw(double, target, tile, tile.Rect.Min, draw.Src)
	}
	alpha := resampleBytes(textureAlpha(source), width, height, double.Rect.Dx(), double.Rect.Dy(), 1, lanczosSample)
	for i, value := range alpha {
		double.Pix[4*i+3] = value
	}
	return double, nil
}

func specialBacking(page *image.NRGBA, area image.Rectangle, size pngExtent) (*image.NRGBA, error) {
	border := area.Inset(-1)
	result := image.NewNRGBA(image.Rect(0, 0, int(size[0]), int(size[1])))
	if border.Dx() > result.Rect.Dx() || border.Dy() > result.Rect.Dy() {
		return nil, fmt.Errorf("texture backing crop exceeds target")
	}
	for y := range border.Dy() {
		for x := range border.Dx() {
			source := page.PixOffset(min(max(0, border.Min.X+x), page.Rect.Dx()-1), min(max(0, border.Min.Y+y), page.Rect.Dy()-1))
			target := result.PixOffset(x, y)
			copy(result.Pix[target:target+4], page.Pix[source:source+4])
		}
	}
	return result, nil
}

func specialStockTexture(source *image.NRGBA, row specialTextureRecipe, bundle fs.FS, filter imageFilter) (*image.NRGBA, error) {
	result := source
	if len(row.Crop) != 0 {
		area, err := textureRectangle(row.Crop, source.Rect)
		if err != nil {
			return nil, err
		}
		result = cropTexture(source, area)
		if row.Backing {
			return nil, fmt.Errorf("unexpected stock reference backing for %s", row.Key)
		}
	}
	result = resampleTexture(result, int(row.Pixels[0]), int(row.Pixels[1]), filter)
	if row.Delta != "" {
		delta, err := fs.ReadFile(bundle, row.Delta)
		if err != nil {
			return nil, err
		}
		if len(delta) != len(result.Pix) {
			return nil, fmt.Errorf("invalid pixel correction length for %s", row.Key)
		}
		for i, add := range delta {
			result.Pix[i] += add
		}
	}
	if layoutDigest(result.Pix) != row.SHA {
		return nil, fmt.Errorf("rebuilt stock reference differs for %s", row.Key)
	}
	return result, nil
}

func editSpecialTexture(result *image.NRGBA, row specialTextureRecipe, bundle fs.FS) error {
	if row.Edit == nil {
		return nil
	}
	data, err := fs.ReadFile(bundle, row.Edit.Image)
	if err != nil {
		return err
	}
	pixels, err := decodeTexture(data)
	if err != nil {
		return err
	}
	mask, err := fs.ReadFile(bundle, row.Edit.Mask)
	if err != nil {
		return err
	}
	w, h := pixels.Rect.Dx(), pixels.Rect.Dy()
	stride := (w + 7) / 8
	origin := image.Pt(row.Edit.Origin[0], row.Edit.Origin[1])
	if len(mask) != stride*h || !(image.Rectangle{Min: origin, Max: origin.Add(pixels.Rect.Size())}).In(result.Rect) {
		return fmt.Errorf("invalid localized texture correction for %s", row.Key)
	}
	for y := range h {
		for x := range w {
			if mask[y*stride+x/8]&(128>>(x%8)) != 0 {
				from := pixels.PixOffset(x, y)
				to := result.PixOffset(origin.X+x, origin.Y+y)
				copy(result.Pix[to:to+4], pixels.Pix[from:from+4])
			}
		}
	}
	return nil
}

func buildSpecialCachedTextures(output, profile, cache string, sources *textureLayers) error {
	bundle, err := zip.OpenReader(profile)
	if err != nil {
		return err
	}
	defer bundle.Close()
	input, err := fs.ReadFile(bundle, "manifest.json")
	if err != nil {
		return err
	}
	var specifications []specialTextureRecipe
	if err := json.NewDecoder(bytes.NewReader(input)).Decode(&specifications); err != nil {
		return err
	}
	rows := make([]textureRecipe, 0, len(specifications))
	byKey := make(map[string]specialTextureRecipe, len(specifications))
	for _, row := range specifications {
		if _, duplicate := byKey[row.Key]; duplicate {
			return fmt.Errorf("duplicate special texture key %s", row.Key)
		}
		rows = append(rows, row.textureRecipe)
		byKey[row.Key] = row
	}
	return buildTextureLayers(output, rows, func(layer textureRecipe, _ [4]uint32) ([]byte, error) {
		row := byKey[layer.Key]
		key, err := parseResourceKey(row.SourceKey)
		if err != nil || key[0] != pngResource {
			return nil, fmt.Errorf("invalid special texture source %s", row.SourceKey)
		}
		data, err := sources.payload(row.Archive, row.StockHash, key)
		if err != nil {
			return nil, err
		}
		original, err := decodeTexture(data)
		if err != nil {
			return nil, err
		}
		var result *image.NRGBA
		switch row.Method {
		case "model-atlas":
			result, err = assembleCachedAtlas(original, row.Tiles, filepath.Join(cache, "atlas", "tiles"))
			if errors.Is(err, os.ErrNotExist) {
				return nil, textureCacheMiss{}
			}
			if err == nil && row.Backing {
				var area image.Rectangle
				area, err = textureRectangle(row.Crop, original.Rect)
				if err == nil {
					result, err = specialBacking(result, image.Rectangle{Min: area.Min.Mul(2), Max: area.Max.Mul(2)}, row.Pixels)
				}
			}
		case "model-standalone":
			_, result, err = standaloneTextureCache(original, filepath.Join(cache, "standalone"), row.StockHash)
		case "nearest":
			result, err = specialStockTexture(original, row, bundle, nearestSample)
		case "lanczos":
			result, err = specialStockTexture(original, row, bundle, lanczosSample)
		default:
			return nil, fmt.Errorf("invalid special texture method %s", row.Method)
		}
		if err != nil {
			return nil, err
		}
		if result.Rect.Dx() != int(row.Pixels[0]) || result.Rect.Dy() != int(row.Pixels[1]) {
			return nil, fmt.Errorf("wrong special texture dimensions")
		}
		if err := editSpecialTexture(result, row, bundle); err != nil {
			return nil, err
		}
		return encodeThumbnail(result)
	})
}
