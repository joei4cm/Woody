package workflow

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

func MediaName(name string) bool {
	switch filepath.Ext(name) {
	case ".png", ".mp4", ".wav":
		return namePattern.MatchString(name)
	}
	return false
}

// ImportMedia owns the extension and filename. Images are re-encoded without
// metadata. No paths or external programs are accepted from the adapter.
func ImportMedia(dir *os.Root, mime string, data []byte) (string, []byte, error) {
	if len(data) == 0 || len(data) > 8<<20 {
		return "", nil, ErrOutput
	}
	var ext string
	switch mime {
	case "image/png", "image/jpeg", "image/webp":
		img, err := picture(mime, data)
		if err != nil {
			return "", nil, err
		}
		var out bytes.Buffer
		if png.Encode(&out, img) != nil || out.Len() > MaxPNG {
			return "", nil, ErrOutput
		}
		ext, data = ".png", out.Bytes()
	case "video/mp4":
		if !completeMP4(data) {
			return "", nil, ErrOutput
		}
		ext = ".mp4"
	case "audio/wav", "audio/x-wav":
		if !pcmWave(data) {
			return "", nil, ErrOutput
		}
		ext = ".wav"
	default:
		return "", nil, ErrOutput
	}
	name := filename(ext)
	return name, data, write(dir, name, data)
}

func picture(mime string, b []byte) (image.Image, error) {
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	switch mime {
	case "image/png":
		config, decode = png.DecodeConfig, png.Decode
	case "image/jpeg":
		config, decode = jpeg.DecodeConfig, jpeg.Decode
	case "image/webp":
		config, decode = webp.DecodeConfig, webp.Decode
	default:
		return nil, ErrOutput
	}
	c, err := config(bytes.NewReader(b))
	if err != nil || c.Width <= 0 || c.Width > 4096 || c.Height <= 0 || c.Height > 4096 || c.Width*c.Height > 8<<20 {
		return nil, ErrOutput
	}
	img, err := decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != c.Width || img.Bounds().Dy() != c.Height {
		return nil, ErrOutput
	}
	return img, nil
}

func Thumbnail(b []byte) ([]byte, error) {
	img, err := picture("image/png", b)
	if err != nil {
		return nil, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	scale := max(w, h, 512)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, w*512/scale), max(1, h*512/scale)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	var out bytes.Buffer
	err = png.Encode(&out, dst)
	return out.Bytes(), err
}

func pcmWave(b []byte) bool {
	le := binary.LittleEndian
	if len(b) < 44 || string(b[:4]) != "RIFF" || int(le.Uint32(b[4:])) != len(b)-8 || string(b[8:12]) != "WAVE" {
		return false
	}
	b = b[12:]
	var align int
	var samples bool
	for len(b) > 0 {
		if len(b) < 8 {
			return false
		}
		n := int(le.Uint32(b[4:8]))
		if n < 0 || n > len(b)-8 || n+n%2 > len(b)-8 {
			return false
		}
		switch string(b[:4]) {
		case "fmt ":
			if align != 0 || n < 16 || le.Uint16(b[8:]) != 1 {
				return false
			}
			channels, bits := int(le.Uint16(b[10:])), int(le.Uint16(b[22:]))
			rate := le.Uint32(b[12:])
			align = channels * bits / 8
			if channels < 1 || channels > 2 || bits < 8 || bits > 32 || bits%8 != 0 || rate == 0 || rate > 192000 || int(le.Uint16(b[20:])) != align || le.Uint32(b[16:]) != rate*uint32(align) {
				return false
			}
		case "data":
			if align == 0 || n == 0 || n%align != 0 {
				return false
			}
			samples = true
		}
		b = b[8+n+n%2:]
	}
	return samples
}
