package image

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"

	_ "golang.org/x/image/webp"
	"golang.org/x/image/draw"
)

const DefaultImageMaxDimension = 1500

type ProcessedImage struct {
	Bytes  []byte
	Width  int32
	Height int32
}

func ProcessImageFromPath(path string) (*ProcessedImage, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open image file: %w", err)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	return processImageInternal(img)
}

func ProcessImageFromBytes(data []byte) (*ProcessedImage, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode image from memory: %w", err)
	}

	return processImageInternal(img)
}

func processImageInternal(img image.Image) (*ProcessedImage, error) {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	finalW, finalH := w, h
	if w > DefaultImageMaxDimension || h > DefaultImageMaxDimension {
		// Calculate new dimensions maintaining aspect ratio
		if w > h {
			finalW = DefaultImageMaxDimension
			finalH = int(float64(h) * (float64(DefaultImageMaxDimension) / float64(w)))
		} else {
			finalH = DefaultImageMaxDimension
			finalW = int(float64(w) * (float64(DefaultImageMaxDimension) / float64(h)))
		}
		img = resizeHighQuality(img, finalW, finalH)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("failed to encode image to png: %w", err)
	}

	return &ProcessedImage{
		Bytes:  buf.Bytes(),
		Width:  int32(finalW),
		Height: int32(finalH),
	}, nil
}

// resizeHighQuality uses CatmullRom interpolation (similar to Lanczos3)
// to match the Rust image crate's Lanczos3 resampling quality.
func resizeHighQuality(img image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	return dst
}
