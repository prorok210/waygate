package notify

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"

	"github.com/prorok210/waygate/internal/sub"
)

const (
	qrQuietZoneModules = 4
	qrTargetPixels     = 360
	qrMinModuleScale   = 4
	qrMaxModuleScale   = 12
)

// RenderSubscriptionQRPNG encodes subURL into an ISO/IEC 18004 QR code with a
// 4-module white quiet zone and returns crisp integer-scaled PNG bytes.
func RenderSubscriptionQRPNG(subURL string) ([]byte, error) {
	trimmed := strings.TrimSpace(subURL)
	if trimmed == "" {
		return nil, errors.New("telegram qr: subscription URL must not be empty")
	}
	qr, err := sub.EncodeQR([]byte(trimmed))
	if err != nil {
		return nil, err
	}

	totalModules := qr.Size + 2*qrQuietZoneModules
	scale := qrTargetPixels / totalModules
	if scale < qrMinModuleScale {
		scale = qrMinModuleScale
	}
	if scale > qrMaxModuleScale {
		scale = qrMaxModuleScale
	}

	imgSize := totalModules * scale
	img := image.NewRGBA(image.Rect(0, 0, imgSize, imgSize))
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{R: 0, G: 0, B: 0, A: 255}
	draw.Draw(img, img.Bounds(), &image.Uniform{C: white}, image.Point{}, draw.Src)

	blackUniform := &image.Uniform{C: black}
	for r := 0; r < qr.Size; r++ {
		for c := 0; c < qr.Size; c++ {
			if !qr.At(r, c) {
				continue
			}
			x0 := (c + qrQuietZoneModules) * scale
			y0 := (r + qrQuietZoneModules) * scale
			draw.Draw(img, image.Rect(x0, y0, x0+scale, y0+scale), blackUniform, image.Point{}, draw.Src)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
