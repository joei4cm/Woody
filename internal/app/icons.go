package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"

	"woody/internal/app/assets"
)

// Icon pack, embedded. Mono icons are currentColor strokes drawn by
// ui.Icon; color icons carry their own prefers-color-scheme styles and are
// drawn by ui.Image, which follows the theme. Names match svg/manifest.json.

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
	iconRepo       = assets.Icon("repo")
	iconDM         = assets.Icon("dm")
	iconCanvas     = assets.Icon("canvas")
	iconBoard      = assets.Icon("board")
	iconSettings   = assets.Icon("settings-providers")
	iconAgentLocal = assets.Icon("agent-local")
	iconAgentWoody = assets.Icon("agent-woody")
	iconPrompt     = assets.Icon("prompt")
	iconScan       = assets.Icon("scan")
	iconPlan       = assets.Icon("plan")
	iconPlay       = assets.Icon("play")
	iconSend       = assets.Icon("send-up")
	iconStop       = assets.Icon("stop")
	iconRetry      = assets.Icon("retry")
	iconKeep       = assets.Icon("keep")
	iconBack       = assets.Icon("back")
	iconRevert     = assets.Icon("revert")
	iconBranch     = assets.Icon("branch")
	iconDiff       = assets.Icon("diff")
	iconTest       = assets.Icon("test-flask")
	iconKey        = assets.Icon("key")
	iconReady      = assets.Icon("status-ready")
	iconUnverified = assets.Icon("status-unverified")
	iconConflict   = assets.Icon("status-conflict")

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

func brandMark(c *ui.Context, size float32) { colorIcon(c, markColor, size) }

var (
	iconPalette  = assets.Icon("palette")
	iconClose    = assets.Icon("close")
	iconExpand   = assets.Icon("expand")
	iconCollapse = assets.Icon("collapse")
	iconCheck    = assets.Icon("check")
	iconDown     = assets.Icon("down")
	iconPlus     = assets.Icon("plus")
	iconGroup    = assets.Icon("group")
)

var (
	iconComposeNote = assets.Icon("compose-note")
	iconForward     = assets.Icon("forward")
	iconSource      = assets.Icon("source")
	iconClipFile    = assets.Icon("attach")
)

var iconSave = assets.Icon("save")
