package workflow

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

// A poster is a disposable display derivative. Re-encoding removes source
// metadata and bounds both transfer and decoded memory on a paired device.
const MaxPoster = 64 << 10
const posterWidth, posterHeight = 256, 144
const posterIndex = -2

func Poster(ctx context.Context, dir *os.Root, s Step) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	switch filepath.Ext(s.Output) {
	case ".mp4":
		return preview(ctx, dir, s, true, posterIndex)
	case ".png":
		data, err := Read(dir, s.Output)
		if err != nil || digest(data) != s.Digest || len(data) > MaxPNG {
			return nil, ErrOutput
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 8<<20 {
			return nil, ErrOutput
		}
		src, err := png.Decode(bytes.NewReader(data))
		if err != nil || ctx.Err() != nil {
			return nil, ErrOutput
		}
		w, h := posterWidth, posterHeight
		if cfg.Width*h > cfg.Height*w {
			h = max(1, cfg.Height*w/cfg.Width)
		} else {
			w = max(1, cfg.Width*h/cfg.Height)
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		var out bytes.Buffer
		if jpeg.Encode(&out, dst, &jpeg.Options{Quality: 80}) != nil || out.Len() > MaxPoster {
			return nil, ErrOutput
		}
		return out.Bytes(), nil
	}
	return nil, ErrOutput
}

// Validate before decoding, including on untrusted remote replies.
func DecodePoster(data []byte) (image.Image, error) {
	if len(data) > MaxPoster {
		return nil, ErrOutput
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > posterWidth || cfg.Height > posterHeight {
		return nil, ErrOutput
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrOutput
	}
	return img, nil
}
