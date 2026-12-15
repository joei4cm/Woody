package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
)

// Icon pack, embedded. Mono icons are currentColor strokes drawn by
// ui.Icon; color icons carry their own prefers-color-scheme styles and are
// drawn by ui.Image, which follows the theme. Names match svg/manifest.json.

//go:embed assets/svg/mono/repo.svg
var svgRepo []byte

//go:embed assets/svg/mono/dm.svg
var svgDM []byte

//go:embed assets/svg/mono/canvas.svg
var svgCanvas []byte

//go:embed assets/svg/mono/board.svg
var svgBoard []byte

//go:embed assets/svg/mono/settings-providers.svg
var svgSettings []byte

//go:embed assets/svg/mono/agent-local.svg
var svgAgentLocal []byte

//go:embed assets/svg/mono/agent-woody.svg
var svgAgentWoody []byte

//go:embed assets/svg/mono/prompt.svg
var svgPrompt []byte

//go:embed assets/svg/mono/scan.svg
var svgScan []byte

//go:embed assets/svg/mono/plan.svg
var svgPlan []byte

//go:embed assets/svg/mono/play.svg
var svgPlay []byte

//go:embed assets/svg/mono/send-up.svg
var svgSend []byte

//go:embed assets/svg/mono/stop.svg
var svgStop []byte

//go:embed assets/svg/mono/retry.svg
var svgRetry []byte

//go:embed assets/svg/mono/keep.svg
var svgKeep []byte

//go:embed assets/svg/mono/revert.svg
var svgRevert []byte

//go:embed assets/svg/mono/branch.svg
var svgBranch []byte

//go:embed assets/svg/mono/diff.svg
var svgDiff []byte

//go:embed assets/svg/mono/test-flask.svg
var svgTest []byte

//go:embed assets/svg/mono/key.svg
var svgKey []byte

//go:embed assets/svg/mono/status-ready.svg
var svgReady []byte

//go:embed assets/svg/mono/status-unverified.svg
var svgUnverified []byte

//go:embed assets/svg/mono/status-conflict.svg
var svgConflict []byte

//go:embed assets/svg/color/woody-mark-color.svg
var svgMark []byte

//go:embed assets/svg/color/agent-local-duotone.svg
var svgAgentLocalColor []byte

//go:embed assets/svg/color/agent-woody-duotone.svg
var svgAgentWoodyColor []byte

//go:embed assets/svg/color/status-protected-duotone.svg
var svgProtected []byte

//go:embed assets/svg/color/status-conflict-duotone.svg
var svgConflictColor []byte

//go:embed assets/svg/color/handoff-duotone.svg
var svgHandoff []byte

//go:embed assets/svg/manifest.json
var manifestJSON []byte

var (
	iconRepo       = ui.MustParseSVG(svgRepo)
	iconDM         = ui.MustParseSVG(svgDM)
	iconCanvas     = ui.MustParseSVG(svgCanvas)
	iconBoard      = ui.MustParseSVG(svgBoard)
	iconSettings   = ui.MustParseSVG(svgSettings)
	iconAgentLocal = ui.MustParseSVG(svgAgentLocal)
	iconAgentWoody = ui.MustParseSVG(svgAgentWoody)
	iconPrompt     = ui.MustParseSVG(svgPrompt)
	iconScan       = ui.MustParseSVG(svgScan)
	iconPlan       = ui.MustParseSVG(svgPlan)
	iconPlay       = ui.MustParseSVG(svgPlay)
	iconSend       = ui.MustParseSVG(svgSend)
	iconStop       = ui.MustParseSVG(svgStop)
	iconRetry      = ui.MustParseSVG(svgRetry)
	iconKeep       = ui.MustParseSVG(svgKeep)
	iconRevert     = ui.MustParseSVG(svgRevert)
	iconBranch     = ui.MustParseSVG(svgBranch)
	iconDiff       = ui.MustParseSVG(svgDiff)
	iconTest       = ui.MustParseSVG(svgTest)
	iconKey        = ui.MustParseSVG(svgKey)
	iconReady      = ui.MustParseSVG(svgReady)
	iconUnverified = ui.MustParseSVG(svgUnverified)
	iconConflict   = ui.MustParseSVG(svgConflict)

	markColor = ui.MustParseSVG(svgMark)

	agentLocalColor   = ui.MustParseSVG(svgAgentLocalColor)
	agentWoodyColor   = ui.MustParseSVG(svgAgentWoodyColor)
	protectedColor    = ui.MustParseSVG(svgProtected)
	conflictColorIcon = ui.MustParseSVG(svgConflictColor)
	handoffColor      = ui.MustParseSVG(svgHandoff)
)

var colorSchemes = func() map[*ui.SVG][2]*ui.SVG {
	variants := make(map[*ui.SVG][2]*ui.SVG)
	for _, svg := range []*ui.SVG{markColor, agentLocalColor, agentWoodyColor, protectedColor, conflictColorIcon, handoffColor} {
		variants[svg] = [2]*ui.SVG{svg.WithDark(false), svg.WithDark(true)}
	}
	return variants
}()

// colorIcon draws a full-color SVG at size DIPs through ui.Image, so its
// own fills and strokes show instead of the text color. The scheme follows
// the theme the view set, not the desktop: a forced dark screenshot on a
// light desktop must still draw the dark colors.
func colorIcon(c *ui.Context, svg *ui.SVG, size float32) {
	variant := 0
	if c.Theme().Dark {
		variant = 1
	}
	ui.Image(c, colorSchemes[svg][variant]).Size(size, size)
}

var brandMark = assets.BrandMark

func strokeIcon(content string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + content + `</svg>`))
}

var (
	iconPalette  = strokeIcon(`<path d="M12 3a9 9 0 0 0 0 18c3 0 1-3 1-4 0-3 8 1 8-6 0-4-4-8-9-8z"/><path d="M7 12h.6M9 8h.6M14 7h.6M17 10h.6" stroke-width="2.7"/>`)
	iconClose    = strokeIcon(`<path d="M6 6l12 12M6 18L18 6"/>`)
	iconExpand   = strokeIcon(`<path d="M4 9V4h5m6 0h5v5M4 15v5h5m6 0h5v-5"/>`)
	iconCollapse = strokeIcon(`<path d="M9 4v5H4m11-5v5h5M9 20v-5H4m11 5v-5h5"/>`)
	iconDown     = strokeIcon(`<path d="M6 9l6 6 6-6"/>`)
	iconPlus     = strokeIcon(`<path d="M5 12h14M12 5v14"/>`)
	iconGroup    = strokeIcon(`<circle cx="9" cy="8" r="3.5"/><path d="M2 20v-1a7 6 0 0 1 14 0v1M16 5a3.5 3.5 0 0 1 0 6.5M17 14q5 1 5 6"/>`)
)

var (
	iconComposeNote = strokeIcon(`<path d="M13 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-7M18 3l3 3-9 9-4 1 1-4z"/>`)
	iconForward     = strokeIcon(`<path d="M9 6l6 6-6 6"/>`)
	iconSource      = strokeIcon(`<path d="M8 7l-5 5 5 5m8-10 5 5-5 5M14 4l-4 16"/>`)
	iconClipFile    = strokeIcon(`<path d="M20 11l-8 8a6 6 0 0 1-8-8l8-8a4 4 0 0 1 6 6l-8 8a2 2 0 0 1-3-3l8-8"/>`)
)
