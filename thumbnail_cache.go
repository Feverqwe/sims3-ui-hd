package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sync"
)

const thumbnailModelHash = "27749962bc934779f867730cdb10617e3d7475313f920a7a966c56b75dbdbeda"

var pngHeader = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")

func imageExtent(data []byte) (pngExtent, bool) {
	if len(data) < 24 || !bytes.HasPrefix(data, pngHeader) {
		return pngExtent{}, false
	}
	return pngExtent{binary.BigEndian.Uint32(data[16:]), binary.BigEndian.Uint32(data[20:])}, true
}

func thumbnailCachePath(cache, recipe string, stock []byte) string {
	model, _ := hex.DecodeString(thumbnailModelHash)
	hash := sha256.New()
	hash.Write([]byte(recipe + "\x00"))
	hash.Write(model)
	hash.Write(stock)
	return filepath.Join(cache, hex.EncodeToString(hash.Sum(nil))+".png")
}

type textureCacheMiss struct{}

func (textureCacheMiss) Error() string { return "texture is absent from the model cache" }

func cachedPNG(path string, dimensions pngExtent) ([]byte, *image.NRGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if extent, ok := imageExtent(data); !ok || extent != dimensions {
		return nil, nil, fmt.Errorf("invalid cached PNG dimensions in %s", path)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil, fmt.Errorf("decoding cached PNG %s: %w", path, err)
	}
	img, ok := decoded.(*image.NRGBA)
	if !ok {
		return nil, nil, fmt.Errorf("expected an 8-bit RGBA PNG in %s", path)
	}
	return data, img, nil
}

type pngEncoderBuffers struct{ sync.Pool }

func (p *pngEncoderBuffers) Get() *png.EncoderBuffer {
	return p.Pool.Get().(*png.EncoderBuffer)
}

func (p *pngEncoderBuffers) Put(buffer *png.EncoderBuffer) {
	p.Pool.Put(buffer)
}

var thumbnailEncoder = png.Encoder{
	CompressionLevel: png.BestSpeed,
	BufferPool: &pngEncoderBuffers{sync.Pool{New: func() any {
		return new(png.EncoderBuffer)
	}}},
}

func encodeThumbnail(img *image.NRGBA) ([]byte, error) {
	var result bytes.Buffer
	if err := thumbnailEncoder.Encode(&result, img); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}

func scaledThumbnail(stock []byte, extent pngExtent, cache string, grid bool) ([]byte, error) {
	if grid {
		decoded, err := png.Decode(bytes.NewReader(stock))
		if err != nil {
			return nil, err
		}
		bounds := decoded.Bounds()
		original := image.NewNRGBA(bounds)
		draw.Draw(original, bounds, decoded, bounds.Min, draw.Src)
		scaled := image.NewNRGBA(image.Rect(0, 0, bounds.Dx()*2, bounds.Dy()*2))
		for y := range scaled.Bounds().Dy() {
			for x := range scaled.Bounds().Dx() {
				source := original.PixOffset(x/2, y/2)
				target := scaled.PixOffset(x, y)
				copy(scaled.Pix[target:target+4], original.Pix[source:source+4])
			}
		}
		return encodeThumbnail(scaled)
	}
	double := pngExtent{extent[0] * 2, extent[1] * 2}
	data, img, err := cachedPNG(thumbnailCachePath(cache, "thumbnail-alpha-weighted-v1", stock), double)
	if errors.Is(err, os.ErrNotExist) {
		// A constant-alpha source uses the standard model result in the
		// original recipe and has no separate weighted cache entry.
		original, decodeErr := png.Decode(bytes.NewReader(stock))
		if decodeErr != nil {
			return nil, decodeErr
		}
		if constantAlpha(original) {
			data, img, err = cachedPNG(thumbnailCachePath(cache, "thumbnail-rgb-and-alpha-v1", stock), double)
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, textureCacheMiss{}
	}
	if err != nil {
		return nil, err
	}
	if padThumbnailRGB(img) {
		return encodeThumbnail(img)
	}
	return data, nil
}

func constantAlpha(original image.Image) bool {
	bounds := original.Bounds()
	_, _, _, first := original.At(bounds.Min.X, bounds.Min.Y).RGBA()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := original.At(x, y).RGBA()
			if alpha != first {
				return false
			}
		}
	}
	return true
}

// padThumbnailRGB preserves the nearest visible RGB within the existing four
// pixel radius. Ties prefer the smallest x, then the smallest y, as in the EDT.
func padThumbnailRGB(img *image.NRGBA) bool {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	const radius = 4
	const outside = radius + 1
	horizontal := make([]int8, width*height)
	for y := range height {
		row := horizontal[y*width : (y+1)*width]
		distance := outside
		alpha := y*img.Stride + 3
		for x := range width {
			distance = min(distance+1, outside)
			if img.Pix[alpha+4*x] != 0 {
				distance = 0
			}
			row[x] = int8(-distance)
		}
		distance = outside
		for x := width - 1; x >= 0; x-- {
			if row[x] == 0 {
				distance = 0
			} else {
				distance = min(distance+1, outside)
				if distance < -int(row[x]) {
					row[x] = int8(distance)
				}
			}
		}
	}
	changed := false
	for y := range height {
		for x := range width {
			if horizontal[y*width+x] == 0 {
				continue
			}
			bestDistance := radius*radius + 1
			bestX, bestY := width, 0
			for sourceY := max(y-radius, 0); sourceY <= min(y+radius, height-1); sourceY++ {
				dx := int(horizontal[sourceY*width+x])
				dy := sourceY - y
				distance := dx*dx + dy*dy
				if distance < bestDistance || distance == bestDistance && x+dx < bestX {
					bestDistance, bestX, bestY = distance, x+dx, sourceY
				}
			}
			if bestDistance > radius*radius {
				continue
			}
			source := 4*bestX + img.Stride*bestY
			target := 4*x + img.Stride*y
			if !bytes.Equal(img.Pix[source:source+3], img.Pix[target:target+3]) {
				copy(img.Pix[target:target+3], img.Pix[source:source+3])
				changed = true
			}
		}
	}
	return changed
}
