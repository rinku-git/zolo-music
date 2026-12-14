// Package imageproc normaliza las imágenes de artista que se suben desde el
// panel: recorta el centro en cuadrado, genera dos variantes (miniatura y
// grande) y las codifica en JPEG. No guarda nada; el llamador decide dónde
// almacenarlas.
package imageproc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// MaxInputBytes acota el archivo original que acepta el panel.
	MaxInputBytes = 10 << 20
	// MaxPixels evita descomprimir bombas de tamaño desmedido.
	MaxPixels = 40_000_000
	// MinSize es el lado mínimo del original para obtener una imagen útil.
	MinSize = 160
	// ThumbSize y FullSize son los lados de las variantes cuadradas.
	ThumbSize = 320
	FullSize  = 1080
	// jpegQuality mantiene buena nitidez con un peso pequeño.
	jpegQuality = 85
)

var (
	// ErrTooLarge indica un archivo o una resolución por encima del límite.
	ErrTooLarge = errors.New("la imagen supera el tamaño permitido")
	// ErrTooSmall indica un original con poca resolución.
	ErrTooSmall = errors.New("la imagen es demasiado pequeña (mínimo 160x160)")
	// ErrInvalidImage indica que el archivo no es una imagen admitida.
	ErrInvalidImage = errors.New("formato de imagen no admitido (JPEG, PNG o WebP)")
)

// Result contiene las dos variantes ya codificadas y el hash del original.
type Result struct {
	SHA256 string
	Thumb  []byte
	Full   []byte
}

// Process valida, recorta y redimensiona una imagen subida.
func Process(data []byte) (Result, error) {
	if len(data) == 0 {
		return Result{}, ErrInvalidImage
	}
	if len(data) > MaxInputBytes {
		return Result{}, ErrTooLarge
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	switch format {
	case "jpeg", "png", "webp":
	default:
		return Result{}, ErrInvalidImage
	}
	if cfg.Width < MinSize || cfg.Height < MinSize {
		return Result{}, ErrTooSmall
	}
	if cfg.Width*cfg.Height > MaxPixels {
		return Result{}, ErrTooLarge
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	square := centerSquare(src)
	thumb, err := encodeJPEG(scale(square, ThumbSize))
	if err != nil {
		return Result{}, err
	}
	full, err := encodeJPEG(scale(square, FullSize))
	if err != nil {
		return Result{}, err
	}

	sum := sha256.Sum256(data)
	return Result{SHA256: hex.EncodeToString(sum[:]), Thumb: thumb, Full: full}, nil
}

// centerSquare recorta el mayor cuadrado centrado del original.
func centerSquare(src image.Image) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	side := w
	if h < w {
		side = h
	}
	x0 := b.Min.X + (w-side)/2
	y0 := b.Min.Y + (h-side)/2
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(dst, dst.Bounds(), src, image.Pt(x0, y0), draw.Src)
	return dst
}

// scale redimensiona a un cuadrado exacto. El fondo blanco evita que un PNG
// con transparencia quede negro al convertirlo a JPEG.
func scale(src image.Image, size int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func encodeJPEG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("codificar imagen: %w", err)
	}
	return buf.Bytes(), nil
}
