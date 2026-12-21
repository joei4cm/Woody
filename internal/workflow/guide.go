package workflow

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"regexp"
	"strings"

	"golang.org/x/image/draw"
)

// Reference is local to an approved shot. Templates never resolve a path
// from the clipboard, and the journal can only point at Woody PNGs.
type Reference struct{ Name, Digest string }

var shaPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func (r Reference) Valid() bool {
	return namePattern.MatchString(r.Name) && strings.HasSuffix(r.Name, ".png") && shaPattern.MatchString(r.Digest)
}
func (r Reference) Read(dir *os.Root) ([]byte, error) {
	if !r.Valid() {
		return nil, ErrOutput
	}
	b, err := Read(dir, r.Name)
	if err != nil || digest(b) != r.Digest {
		return nil, ErrOutput
	}
	return b, nil
}
func ImportReference(dir *os.Root, raw []byte) (Reference, error) {
	b, err := Frame(raw)
	if err != nil {
		return Reference{}, err
	}
	name := filename(".png")
	return Reference{name, digest(b)}, write(dir, name, b)
}
func Identify(dir *os.Root, name string) (Reference, error) {
	b, err := Read(dir, name)
	if err != nil || !strings.HasSuffix(name, ".png") {
		return Reference{}, ErrOutput
	}
	return Reference{name, digest(b)}, nil
}

const Grid = 128

type Mask [Grid * Grid / 8]byte

func (m *Mask) At(x, y int) bool {
	if x < 0 || x >= Grid || y < 0 || y >= Grid {
		return false
	}
	i := y*Grid + x
	return m[i/8]&(1<<uint(i%8)) != 0
}
func (m *Mask) Paint(x, y, rx, ry int, erase bool) {
	if rx < 1 || ry < 1 || rx > Grid || ry > Grid {
		return
	}
	for j := max(0, y-ry); j <= min(Grid-1, y+ry); j++ {
		for i := max(0, x-rx); i <= min(Grid-1, x+rx); i++ {
			if (i-x)*(i-x)*ry*ry+(j-y)*(j-y)*rx*rx > rx*rx*ry*ry {
				continue
			}
			k := j*Grid + i
			bit := byte(1 << uint(k%8))
			if erase {
				m[k/8] &^= bit
			} else {
				m[k/8] |= bit
			}
		}
	}
}
func (m Mask) Encode() string {
	if m == (Mask{}) {
		return ""
	}
	return base64.StdEncoding.EncodeToString(m[:])
}
func DecodeMask(encoded string) (Mask, bool) {
	var m Mask
	if encoded == "" {
		return m, true
	}
	if len(encoded) != base64.StdEncoding.EncodedLen(len(m)) {
		return m, false
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) != len(m) {
		return m, false
	}
	copy(m[:], data)
	return m, m != (Mask{})
}
func (s Sampling) UsesFrame() bool { return s.Control != "" || s.Mask != "" }
func (s Sampling) guideValid(model string) bool {
	if !IsImage(model) && (s.UsesFrame() || s.LoRA != "") {
		return false
	}
	valid := func(file string, v float64) bool { return file == "" && v == 0 || validModel(file) && v > 0 && v <= 2 }
	if !valid(s.LoRA, s.LoRAWeight) || !valid(s.Control, s.ControlWeight) || s.Edges && s.Control == "" {
		return false
	}
	if s.Mask == "" {
		return s.Denoise == 0
	}
	_, ok := DecodeMask(s.Mask)
	return ok && s.Denoise > 0 && s.Denoise <= 1
}

// Normalize before upload. ComfyUI LoadImage treats inverted alpha as
// the input mask. NRGBA keeps the original RGB under transparent pixels.
func GuidedFrame(b []byte, aspect, encoded string) ([]byte, error) {
	mask, ok := DecodeMask(encoded)
	if !ok {
		return nil, ErrOutput
	}
	normalized, err := Frame(b)
	if err != nil {
		return nil, err
	}
	src, err := png.Decode(bytes.NewReader(normalized))
	if err != nil {
		return nil, ErrOutput
	}
	w, h := dimensions(aspect, false)
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := dst.PixOffset(x, y)
			a := int(dst.Pix[i+3])
			// Flatten any input transparency. Ignore hidden RGB in the source.
			for j := 0; j < 3; j++ {
				dst.Pix[i+j] = byte(int(dst.Pix[i+j]) * a / 255)
			}
			dst.Pix[i+3] = 255
			if mask.At(x*Grid/w, y*Grid/h) {
				dst.Pix[i+3] = 0
			}
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, dst) != nil {
		return nil, ErrOutput
	}
	return out.Bytes(), nil
}

func (s Sampling) adapt(g object, name string) {
	in := func(id string) object { return g[id].(object)["inputs"].(object) }
	k := in("5")
	if s.LoRA != "" {
		g["20"] = node("LoraLoader", object{"model": wire("1", 0), "clip": wire("1", 1), "lora_name": s.LoRA, "strength_model": s.LoRAWeight, "strength_clip": s.LoRAWeight})
		k["model"] = wire("20", 0)
		in("2")["clip"], in("3")["clip"] = wire("20", 1), wire("20", 1)
	}
	if !s.UsesFrame() {
		return
	}
	g["21"] = node("LoadImage", object{"image": name})
	if s.Control != "" {
		g["22"] = node("ControlNetLoader", object{"control_net_name": s.Control})
		guide := wire("21", 0)
		if s.Edges {
			g["23"] = node("Canny", object{"image": guide, "low_threshold": 0.4, "high_threshold": 0.8})
			guide = wire("23", 0)
		}
		g["24"] = node("ControlNetApplyAdvanced", object{"positive": wire("2", 0), "negative": wire("3", 0), "control_net": wire("22", 0), "image": guide, "vae": wire("1", 2), "strength": s.ControlWeight, "start_percent": 0, "end_percent": 1})
		k["positive"], k["negative"] = wire("24", 0), wire("24", 1)
	}
	if s.Mask != "" {
		delete(g, "4")
		g["25"] = node("VAEEncode", object{"pixels": wire("21", 0), "vae": wire("1", 2)})
		g["26"] = node("SetLatentNoiseMask", object{"samples": wire("25", 0), "mask": wire("21", 1)})
		k["latent_image"], k["denoise"] = wire("26", 0), s.Denoise
		g["27"] = node("ImageCompositeMasked", object{"destination": wire("21", 0), "source": wire("6", 0), "mask": wire("21", 1), "x": 0, "y": 0, "resize_source": false})
		in("9")["images"] = wire("27", 0)
	}
}
