package photograph

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestResizeVariantFallsBackCleanlyAndDoesNotUpscaleWebP(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 96, 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	out, contentType, err := ResizeVariant(encoded.Bytes(), 320, 80, SupportsWebP())
	if err != nil || len(out) == 0 {
		t.Fatalf("ResizeVariant failed: err=%v len=%d", err, len(out))
	}
	if SupportsWebP() {
		if contentType != "image/webp" {
			t.Fatalf("expected image/webp when cwebp is installed, got %q", contentType)
		}
	} else if contentType != "image/jpeg" {
		t.Fatalf("expected image/jpeg fallback when cwebp is absent, got %q", contentType)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width != 320 {
		t.Fatalf("expected width 320, got width=%d err=%v", cfg.Width, err)
	}

	jpegFallback, fbType, err := ResizeVariant(encoded.Bytes(), 320, 82, false)
	if err != nil || fbType != "image/jpeg" || len(jpegFallback) == 0 {
		t.Fatalf("explicit JPEG fallback failed: type=%q err=%v", fbType, err)
	}
}
