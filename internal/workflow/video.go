package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Profile is a supported local graph, not a claim about the contents of
// a safetensors file. ComfyUI's checkpoints endpoint mixes model families.
type Profile struct {
	Name          string
	Frames, FPS   int
	TextOnly, Wan bool
}

func (p Profile) Label() string {
	if IsCloud(p.Name) {
		return p.Name
	}
	if p.Name == "" {
		return ""
	}
	return fmt.Sprintf("%s  ·  %d f  ·  %d fps", p.Name, p.Frames, p.FPS)
}

const (
	wanText   = "umt5_xxl_fp8_e4m3fn_scaled.safetensors"
	wanVAE    = "wan_2.1_vae.safetensors"
	wanVision = "clip_vision_h.safetensors"
)

var (
	svdName = regexp.MustCompile(`^(svd|stable[-_ ]video[-_ ]diffusion)([-_]img2vid)?([-_ ]?xt)?([-_.](1[._]1|fp16|fp32|f16|image[-_]decoder))*$`)
	wanName = regexp.MustCompile(`^wan2\.1_(i2v_480p_14b|t2v_(1\.3b|14b))_(fp16|bf16|fp8_e4m3fn|fp8_e4m3fn_scaled|fp8_scaled)$`)
)

func stem(model string) string {
	base := model[strings.LastIndexAny(model, "/\\")+1:]
	return strings.TrimSuffix(strings.ToLower(base), ".safetensors")
}

func VideoProfile(model string) Profile {
	if IsCloud(model) {
		if IsImage(model) {
			return Profile{}
		}
		return Profile{Name: model, TextOnly: model != SeedanceFrame}
	}
	if !validModel(model) {
		return Profile{}
	}
	name := stem(model)
	if svdName.MatchString(name) {
		if strings.Contains(name, "xt") {
			return Profile{"SVD XT", 25, 6, false, false}
		}
		return Profile{"SVD", 14, 6, false, false}
	}
	if wanName.MatchString(name) {
		if strings.Contains(name, "_t2v_") {
			return Profile{"Wan 2.1 T2V", 33, 16, true, true}
		}
		return Profile{"Wan 2.1 I2V", 33, 16, false, true}
	}
	return Profile{}
}

func IsImage(model string) bool {
	if IsCloud(model) {
		return model == Soul || strings.HasPrefix(model, CloudProvider(model)+" · Image")
	}
	if !validModel(model) {
		return false
	}
	name := stem(model)
	for _, s := range []string{"svd", "stable_video", "stable-video", "stable video", "wan2", "wan_2", "ltx", "hunyuan_video", "hunyuanvideo", "cogvideo", "mochi", "video", "flux", "umt5", "clip_vision"} {
		if strings.HasPrefix(name, s) {
			return false
		}
	}
	return true
}

// ModelsFor restricts the single-image and frame-animation editors. A
// text-to-video node has no image input and lives on the graph instead.
func ModelsFor(all []string, video bool) []string {
	var out []string
	for _, model := range all {
		if IsCloud(model) {
			continue
		}
		if !video && IsImage(model) {
			out = append(out, model)
		}
		if video {
			p := VideoProfile(model)
			if p.Name != "" && !p.TextOnly {
				out = append(out, model)
			}
		}
	}
	return out
}

type Library struct {
	LoRAs, Controls []string
	Models          []string
	Missing         []string
}

func (e Engine) Library(ctx context.Context) (Library, error) {
	ckpt, err := e.Models(ctx)
	if err != nil {
		return Library{}, err
	}
	var lib Library
	for _, name := range ckpt {
		p := VideoProfile(name)
		if p.Name != "" && !p.Wan || IsImage(name) {
			lib.Models = append(lib.Models, name)
		}
	}
	list := func(folder string) []string {
		b, err := e.request(ctx, "/models/"+folder, "", nil, 1<<20)
		var names []string
		if err != nil || json.Unmarshal(b, &names) != nil {
			return nil
		}
		return names
	}
	weights := func(folder string) []string {
		files := slices.DeleteFunc(list(folder), func(n string) bool { return !validModel(n) })
		slices.Sort(files)
		return slices.Compact(files)
	}
	lib.LoRAs, lib.Controls = weights("loras"), weights("controlnet")
	// Only ask for companion weights if a supported diffusion model exists.
	var candidates []string
	vision := false
	for _, file := range list("diffusion_models") {
		if p := VideoProfile(file); p.Wan {
			candidates = append(candidates, file)
			vision = vision || !p.TextOnly
		}
	}
	if len(candidates) > 0 {
		for _, file := range []struct{ folder, name string }{{"text_encoders", wanText}, {"vae", wanVAE}} {
			if !slices.Contains(list(file.folder), file.name) {
				lib.Missing = append(lib.Missing, file.name)
			}
		}
		if len(lib.Missing) == 0 {
			if vision && !slices.Contains(list("clip_vision"), wanVision) {
				lib.Missing = append(lib.Missing, wanVision)
			}
			for _, file := range candidates {
				if len(lib.Missing) == 0 || VideoProfile(file).TextOnly {
					lib.Models = append(lib.Models, file)
				}
			}
		}
	}
	slices.Sort(lib.Models)
	lib.Models = slices.Compact(lib.Models)
	return lib, ctx.Err()
}

func wanGraph(model, prompt, name string, seed int64) object {
	p := VideoProfile(model)
	graph := object{
		"1":  node("UNETLoader", object{"unet_name": model, "weight_dtype": "default"}),
		"10": node("ModelSamplingSD3", object{"model": wire("1", 0), "shift": 8}),
		"11": node("CLIPLoader", object{"clip_name": wanText, "type": "wan", "device": "default"}),
		"12": node("VAELoader", object{"vae_name": wanVAE}),
		"13": node("CLIPTextEncode", object{"clip": wire("11", 0), "text": prompt}),
		"14": node("CLIPTextEncode", object{"clip": wire("11", 0), "text": ""}),
		"6":  node("VAEDecode", object{"samples": wire("5", 0), "vae": wire("12", 0)}),
		"7":  node("CreateVideo", object{"images": wire("6", 0), "fps": p.FPS}),
		"9":  saveVideo(),
	}
	latent := object{"width": 832, "height": 480, "length": p.Frames, "batch_size": 1}
	positive, negative, source, steps := wire("13", 0), wire("14", 0), wire("3", 0), 30
	if p.TextOnly {
		graph["3"] = node("EmptyHunyuanLatentVideo", latent)
	} else {
		graph["2"] = node("LoadImage", object{"image": name})
		graph["15"] = node("CLIPVisionLoader", object{"clip_name": wanVision})
		graph["16"] = node("CLIPVisionEncode", object{"clip_vision": wire("15", 0), "image": wire("2", 0), "crop": "none"})
		latent["positive"], latent["negative"], latent["vae"] = positive, negative, wire("12", 0)
		latent["start_image"], latent["clip_vision_output"] = wire("2", 0), wire("16", 0)
		graph["3"] = node("WanImageToVideo", latent)
		positive, negative, source, steps = wire("3", 0), wire("3", 1), wire("3", 2), 20
	}
	graph["5"] = node("KSampler", object{"model": wire("10", 0), "positive": positive, "negative": negative, "latent_image": source, "seed": seed, "steps": steps, "cfg": 6, "sampler_name": "uni_pc", "scheduler": "simple", "denoise": 1})
	return graph
}
