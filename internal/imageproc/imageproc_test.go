package imageproc

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func gradient(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}
	return img
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("codificar jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestProcessGeneratesSquareVariants(t *testing.T) {
	src := jpegBytes(t, gradient(900, 600))
	out, err := Process(src)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if len(out.SHA256) != 64 {
		t.Fatalf("sha = %q", out.SHA256)
	}
	for name, data := range map[string][]byte{"thumb": out.Thumb, "full": out.Full} {
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s no es jpeg: %v", name, err)
		}
		b := img.Bounds()
		want := map[string]int{"thumb": ThumbSize, "full": FullSize}[name]
		if b.Dx() != want || b.Dy() != want {
			t.Fatalf("%s = %dx%d, quería %dx%d", name, b.Dx(), b.Dy(), want, want)
		}
	}
}

func TestProcessAcceptsPNGWithAlpha(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 500, 500))
	for y := 0; y < 500; y++ {
		for x := 0; x < 500; x++ {
			img.Set(x, y, color.RGBA{R: 10, G: 200, B: 90, A: uint8(x % 255)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("codificar png: %v", err)
	}
	if _, err := Process(buf.Bytes()); err != nil {
		t.Fatalf("Process png: %v", err)
	}
}

func TestProcessRejectsSmallAndInvalid(t *testing.T) {
	small := jpegBytes(t, gradient(100, 100))
	if _, err := Process(small); !errors.Is(err, ErrTooSmall) {
		t.Fatalf("imagen pequeña: %v", err)
	}
	if _, err := Process([]byte("no soy una imagen")); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("datos inválidos: %v", err)
	}
	if _, err := Process(make([]byte, MaxInputBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("archivo grande: %v", err)
	}
}

