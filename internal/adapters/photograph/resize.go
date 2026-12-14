package photograph

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var photographWorkers = make(chan struct{}, 2)

var (
	cwebpOnce sync.Once
	cwebpPath string
)

// SupportsWebP reports whether the runtime container has cwebp installed to
// produce optimized WebP variants with automatic JPEG fallback when absent.
func SupportsWebP() bool {
	cwebpOnce.Do(func() {
		if path, err := exec.LookPath("cwebp"); err == nil {
			cwebpPath = path
		}
	})
	return cwebpPath != ""
}

func Resize(input []byte, width int) ([]byte, error) {
	data, _, err := ResizeVariant(input, width, 82, false)
	return data, err
}

// ResizeVariant decodes, EXIF-orients, composites onto white background, and
// scales input proportionally to width. When preferWebP is enabled and cwebp is
// available, it encodes WebP while preserving a smaller JPEG or untouched
// same-or-smaller WebP input without lossy re-encoding.
func ResizeVariant(input []byte, width, quality int, preferWebP bool) ([]byte, string, error) {
	select {
	case photographWorkers <- struct{}{}:
		defer func() { <-photographWorkers }()
	case <-time.After(5 * time.Second):
		return nil, "", fmt.Errorf("photograph workers busy")
	}
	if quality < 40 || quality > 95 {
		quality = 80
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(input))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > 16000000 {
		return nil, "", fmt.Errorf("photograph exceeds decode limits")
	}
	if preferWebP && format == "webp" && config.Width <= width {
		return input, "image/webp", nil
	}
	source, _, err := image.Decode(bytes.NewReader(input))
	if err != nil {
		return nil, "", err
	}
	source = Orient(source, JPEGOrientation(input))
	w, h := source.Bounds().Dx(), source.Bounds().Dy()
	if w > width {
		h = max(1, h*width/w)
		w = width
	}
	output := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(output, output.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(output, output.Bounds(), source, source.Bounds(), draw.Over, nil)

	if preferWebP && SupportsWebP() {
		if webpBytes, err := encodeWebP(output, quality); err == nil && len(webpBytes) > 0 {
			return webpBytes, "image/webp", nil
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, output, &jpeg.Options{Quality: quality}); err != nil {
		return nil, "", err
	}
	return b.Bytes(), "image/jpeg", nil
}

func encodeWebP(img *image.RGBA, quality int) ([]byte, error) {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid dimensions")
	}
	rgb := make([]byte, 0, 16+w*h*3)
	header := "P6\n" + strconv.Itoa(w) + " " + strconv.Itoa(h) + "\n255\n"
	rgb = append(rgb, header...)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		off := (y - bounds.Min.Y) * img.Stride
		for x := 0; x < w; x++ {
			px := img.Pix[off+x*4 : off+x*4+3]
			rgb = append(rgb, px[0], px[1], px[2])
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cwebpPath, "-quiet", "-q", strconv.Itoa(quality), "-m", "4", "-mt", "-o", "-", "--", "-")
	cmd.Stdin = bytes.NewReader(rgb)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Respect phone-camera orientation without trusting arbitrary EXIF offsets.
func JPEGOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	for offset := 2; offset+4 <= len(data); {
		if data[offset] != 0xff {
			return 1
		}
		marker := data[offset+1]
		if marker == 0xda || marker == 0xd9 {
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[offset+2 : offset+4]))
		if size < 2 || offset+2+size > len(data) {
			return 1
		}
		segment := data[offset+4 : offset+2+size]
		offset += size + 2
		if marker != 0xe1 || len(segment) < 14 || string(segment[:6]) != "Exif\x00\x00" {
			continue
		}
		tiff := segment[6:]
		var order binary.ByteOrder
		switch string(tiff[:2]) {
		case "II":
			order = binary.LittleEndian
		case "MM":
			order = binary.BigEndian
		default:
			return 1
		}
		if order.Uint16(tiff[2:4]) != 42 {
			return 1
		}
		start := uint64(order.Uint32(tiff[4:8]))
		if start+2 > uint64(len(tiff)) {
			return 1
		}
		count := uint64(order.Uint16(tiff[start : start+2]))
		for i := uint64(0); i < count; i++ {
			p := start + 2 + i*12
			if p+12 > uint64(len(tiff)) {
				return 1
			}
			entry := tiff[p : p+12]
			if order.Uint16(entry[:2]) == 0x112 && order.Uint16(entry[2:4]) == 3 && order.Uint32(entry[4:8]) == 1 {
				value := int(order.Uint16(entry[8:10]))
				if value >= 1 && value <= 8 {
					return value
				}
				return 1
			}
		}
	}
	return 1
}
func Orient(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	ow, oh := w, h
	if orientation >= 5 {
		ow, oh = h, w
	}
	output := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			output.Set(dx, dy, src.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return output
}
