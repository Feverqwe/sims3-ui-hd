package main

import (
	"image"
	"image/draw"
	"math"
)

type imageFilter int

const (
	nearestSample imageFilter = iota
	bilinearSample
	lanczosSample
)

type resampleWeights struct {
	first int
	taps  []int32
}

const resamplePrecision = 22

func textureWeights(input, output int, filter imageFilter) []resampleWeights {
	scale := float64(input) / float64(output)
	filterScale := max(scale, 1)
	radius := filterScale
	if filter == lanczosSample {
		radius *= 3
	}
	weights := make([]resampleWeights, output)
	for i := range weights {
		center := (float64(i) + 0.5) * scale
		first := max(0, int(center-radius+0.5))
		last := min(input, int(center+radius+0.5))
		taps := make([]float64, last-first)
		var sum float64
		for j := range taps {
			x := (float64(first+j) - center + 0.5) / filterScale
			if filter == lanczosSample {
				if x >= -3 && x < 3 {
					taps[j] = sincTexture(x) * sincTexture(x/3)
				}
			} else {
				taps[j] = max(0, 1-math.Abs(x))
			}
			sum += taps[j]
		}
		fixed := make([]int32, len(taps))
		if sum != 0 {
			for j, tap := range taps {
				fixed[j] = int32(math.Round(tap / sum * (1 << resamplePrecision)))
			}
		}
		weights[i] = resampleWeights{first, fixed}
	}
	return weights
}

func sincTexture(x float64) float64 {
	if x == 0 {
		return 1
	}
	x *= math.Pi
	return math.Sin(x) / x
}

func resampleRows(src []byte, srcWidth, srcHeight, dstWidth, channels int, weights []resampleWeights) []byte {
	result := make([]byte, dstWidth*srcHeight*channels)
	const half = 1 << (resamplePrecision - 1)
	for y := range srcHeight {
		before := src[y*srcWidth*channels:]
		after := result[y*dstWidth*channels:]
		for x, coefficients := range weights {
			for channel := range channels {
				value := int32(half)
				for i, weight := range coefficients.taps {
					value += int32(before[(coefficients.first+i)*channels+channel]) * weight
				}
				after[x*channels+channel] = byte(min(255, max(0, value>>resamplePrecision)))
			}
		}
	}
	return result
}

func resampleColumns(src []byte, srcWidth, dstHeight, channels int, weights []resampleWeights) []byte {
	stride := srcWidth * channels
	result := make([]byte, dstHeight*stride)
	const half = 1 << (resamplePrecision - 1)
	for y, coefficients := range weights {
		for x := range stride {
			value := int32(half)
			for i, weight := range coefficients.taps {
				value += int32(src[(coefficients.first+i)*stride+x]) * weight
			}
			result[y*stride+x] = byte(min(255, max(0, value>>resamplePrecision)))
		}
	}
	return result
}

func resampleBytes(src []byte, width, height, newWidth, newHeight, channels int, filter imageFilter) []byte {
	if width != newWidth {
		src = resampleRows(src, width, height, newWidth, channels, textureWeights(width, newWidth, filter))
	}
	if height != newHeight {
		src = resampleColumns(src, newWidth, newHeight, channels, textureWeights(height, newHeight, filter))
	}
	return src
}

func textureAlpha(source *image.NRGBA) []byte {
	alpha := make([]byte, source.Rect.Dx()*source.Rect.Dy())
	for i := range alpha {
		alpha[i] = source.Pix[4*i+3]
	}
	return alpha
}

// RGBA interpolation uses associated color, with the same 8-bit rounding
// at each pass as the existing texture recipe.
func resampleTexture(src *image.NRGBA, width, height int, filter imageFilter) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	if filter == nearestSample {
		for y := range height {
			sy := int((float64(y) + 0.5) * float64(h) / float64(height))
			for x := range width {
				sx := int((float64(x) + 0.5) * float64(w) / float64(width))
				from := 4*sx + sy*src.Stride
				to := 4*x + y*result.Stride
				copy(result.Pix[to:to+4], src.Pix[from:from+4])
			}
		}
		return result
	}
	premultiplied := make([]byte, len(src.Pix))
	copy(premultiplied, src.Pix)
	for i := 0; i < len(premultiplied); i += 4 {
		a := int(premultiplied[i+3])
		for channel := range 3 {
			value := int(premultiplied[i+channel])*a + 128
			premultiplied[i+channel] = byte(((value >> 8) + value) >> 8)
		}
	}
	normalized := resampleBytes(premultiplied, w, h, width, height, 4, filter)
	for i := 0; i < len(normalized); i += 4 {
		a := int(normalized[i+3])
		if a != 0 && a != 255 {
			for channel := range 3 {
				normalized[i+channel] = byte(min(255, int(normalized[i+channel])*255/a))
			}
		}
	}
	result.Pix = normalized
	return result
}

func cropTexture(src *image.NRGBA, area image.Rectangle) *image.NRGBA {
	result := image.NewNRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
	draw.Draw(result, result.Rect, src, area.Min, draw.Src)
	return result
}
