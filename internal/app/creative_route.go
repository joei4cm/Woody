package app

import (
	"slices"
	"strings"

	"woody/internal/workflow"
)

// Enter the editor for review. Existing drafts use openCreative's incoming
// text banner. The video editor animates a selected PNG and takes no prompt.
func (m *Model) routeCreative(text string, video bool) {
	if video {
		m.openCreative("")
		m.creative.mode = videoMode
		return
	}
	m.openCreative(text)
	m.creative.mode = imageMode
}

// Keep inferred choices separate from the explicit model shared with the
// director. A rescan must never substitute another file for a reviewed one.
type mediaRoute struct {
	automatic string
	reselect  bool
}

func (d *creativeSpace) installMediaLibrary(lib workflow.Library, err error) {
	d.scanned = err == nil
	if err != nil {
		// Library can return partial results on cancellation.
		lib = workflow.Library{}
	}
	d.loras, d.controls = lib.LoRAs, lib.Controls
	d.models, d.missing = lib.Models, lib.Missing
	if !d.scanned {
		return
	}
	for i, manual := range d.model {
		if workflow.IsCloud(manual) {
			continue
		}
		models := workflow.ModelsFor(lib.Models, i == 1)
		r := &d.routes[i]
		switch {
		case manual != "":
			*r = mediaRoute{}
			if !slices.Contains(models, manual) {
				d.model[i] = ""
				r.reselect = true
			}
		case r.automatic != "" && !slices.Contains(models, r.automatic):
			*r = mediaRoute{reselect: true}
		case !r.reselect && len(models) == 1:
			r.automatic = models[0]
		}
	}
}

func (d *creativeSpace) mediaModel(models []string) string {
	if !d.scanned || d.mode != imageMode && d.mode != videoMode {
		return ""
	}
	i := d.mode - imageMode
	name := d.model[i]
	if name == "" {
		name = d.routes[i].automatic
	}
	if slices.Contains(models, name) {
		return name
	}
	return ""
}

// Auto keeps the current compatible selection. With no prior choice, prefer
// the standard SDXL base or a shorter video graph, then stable filename order.
func recommendMedia(models []string, current string, video bool) string {
	if slices.Contains(models, current) {
		return current
	}
	score := func(name string) int {
		if video {
			return workflow.VideoProfile(name).Frames
		}
		base := name[strings.LastIndexAny(name, "/\\")+1:]
		if strings.EqualFold(base, "sd_xl_base_1.0.safetensors") {
			return 0
		}
		return 1
	}
	var best string
	var rank int
	for _, name := range models {
		if n := score(name); best == "" || n < rank || n == rank && name < best {
			best, rank = name, n
		}
	}
	return best
}

const autoMediaKey = "@auto"

func (d *creativeSpace) chooseMedia(key string) {
	if !d.scanned || d.mode != imageMode && d.mode != videoMode {
		return
	}
	video := d.mode == videoMode
	models := workflow.ModelsFor(d.models, video)
	i := d.mode - imageMode
	switch {
	case key == autoMediaKey:
		d.routes[i] = mediaRoute{automatic: recommendMedia(models, d.mediaModel(models), video)}
		d.model[i] = ""
	case key == "":
		d.routes[i] = mediaRoute{reselect: true}
		d.model[i] = ""
	case slices.Contains(models, key):
		d.routes[i] = mediaRoute{}
		d.model[i] = key
	}
}
