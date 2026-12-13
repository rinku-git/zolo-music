package art_test

import (
	"testing"

	"github.com/fredyaranmx/musicapp/internal/art"
	"github.com/fredyaranmx/musicapp/internal/testutil"
)

func TestDetectPNG(t *testing.T) {
	info := art.Detect(testutil.PNG(600, 400))
	if info.Format != "png" || info.Width != 600 || info.Height != 400 {
		t.Errorf("info = %+v", info)
	}
}

func TestDetectJPEG(t *testing.T) {
	info := art.Detect(testutil.JPEG(320, 240))
	if info.Format != "jpeg" || info.Width != 320 || info.Height != 240 {
		t.Errorf("info = %+v", info)
	}
}

func TestDetectUnknown(t *testing.T) {
	if info := art.Detect([]byte("no soy una imagen")); info.Format != "unknown" {
		t.Errorf("info = %+v", info)
	}
}
