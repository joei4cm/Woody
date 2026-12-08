package app

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

// Peter's icon pack, embedded. Mono icons are currentColor strokes drawn by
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

	markColor         = ui.MustParseSVG(svgMark)
	agentLocalColor   = ui.MustParseSVG(svgAgentLocalColor)
	agentWoodyColor   = ui.MustParseSVG(svgAgentWoodyColor)
	protectedColor    = ui.MustParseSVG(svgProtected)
	conflictColorIcon = ui.MustParseSVG(svgConflictColor)
	handoffColor      = ui.MustParseSVG(svgHandoff)
)

// colorIcon draws a full-color SVG at size DIPs. ui.Image follows the
// theme, so the SVG's prefers-color-scheme rules switch with the system.
func colorIcon(c *ui.Context, svg *ui.SVG, size float32) {
	ui.Image(c, svg).Size(size, size)
}
