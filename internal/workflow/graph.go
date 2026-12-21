package workflow

type object = map[string]any

func node(kind string, inputs object) object { return object{"class_type": kind, "inputs": inputs} }
func wire(id string, index int) []any        { return []any{id, index} }

func imageGraph(model, text string, seed int64) object {
	return object{
		"1": node("CheckpointLoaderSimple", object{"ckpt_name": model}),
		"2": node("CLIPTextEncode", object{"text": text, "clip": wire("1", 1)}),
		"3": node("CLIPTextEncode", object{"text": "", "clip": wire("1", 1)}),
		"4": node("EmptyLatentImage", object{"width": 1024, "height": 576, "batch_size": 1}),
		"5": node("KSampler", object{"model": wire("1", 0), "positive": wire("2", 0), "negative": wire("3", 0), "latent_image": wire("4", 0), "seed": seed, "steps": 24, "cfg": 6, "sampler_name": "euler", "scheduler": "normal", "denoise": 1}),
		"6": node("VAEDecode", object{"samples": wire("5", 0), "vae": wire("1", 2)}),
		"9": node("SaveImage", object{"images": wire("6", 0), "filename_prefix": "woody"}),
	}
}

func videoGraph(model, name string, seed int64) object {
	return object{
		"1": node("ImageOnlyCheckpointLoader", object{"ckpt_name": model}),
		"2": node("LoadImage", object{"image": name}),
		"3": node("SVD_img2vid_Conditioning", object{"init_image": wire("2", 0), "clip_vision": wire("1", 1), "vae": wire("1", 2), "width": 1024, "height": 576, "video_frames": VideoProfile(model).Frames, "motion_bucket_id": 127, "fps": 6, "augmentation_level": 0}),
		"4": node("VideoLinearCFGGuidance", object{"model": wire("1", 0), "min_cfg": 1}),
		"5": node("KSampler", object{"model": wire("4", 0), "positive": wire("3", 0), "negative": wire("3", 1), "latent_image": wire("3", 2), "seed": seed, "steps": 20, "cfg": 2.5, "sampler_name": "euler", "scheduler": "karras", "denoise": 1}),
		"6": node("VAEDecode", object{"samples": wire("5", 0), "vae": wire("1", 2)}),
		"7": node("CreateVideo", object{"images": wire("6", 0), "fps": 6}),
		"9": saveVideo(),
	}
}

func saveVideo() object {
	return node("SaveVideo", object{"video": wire("7", 0), "filename_prefix": "woody", "format": "mp4", "codec": "h264", "format.codec": "h264", "format.codec.encoding": "auto"})
}
