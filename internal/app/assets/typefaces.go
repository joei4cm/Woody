package assets

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"woody/internal/locale"
)

// Typefaces is a value belonging to a single window. Zero values use the
// built-in stack, even if the system has no fonts or is offline.
type Typefaces struct {
	Latin, CJK, Code string
	Tracking         int
	CodePercent      int
}

func (f Typefaces) codeScale() float32 {
	switch f.CodePercent {
	case 90, 110, 125, 150:
		return float32(f.CodePercent) / 100
	}
	return 1
}
func (f Typefaces) CodeSize(c *ui.Context, base float32) float32 {
	return ReadingSize(c, base) * f.codeScale()
}

func (f Typefaces) Sans() string {
	if f.Latin == "" && f.CJK == "" {
		return FontUI
	}
	return f.stack(f.Latin, FontUI)
}

func (f Typefaces) Mono() string {
	if f.Code == "" && f.CJK == "" {
		return FontMono
	}
	return f.stack(f.Code, FontMono)
}

const codeFeatures = "liga=0,calt=0"

// Monospace keeps operators such as != and => visibly separate in code and diffs.
func (f Typefaces) Monospace(e ui.Element) ui.Element {
	return e.Font(f.Mono()).FontFeatures(codeFeatures)
}

func (f Typefaces) stack(first, fallback string) string {
	prefix, tail, _ := strings.Cut(fallback, ", ")
	if first != "" {
		prefix = first + ", " + prefix
		tail = strings.TrimPrefix(tail, first+", ")
	}
	if f.CJK != "" {
		prefix += ", " + f.CJK
	}
	return prefix + ", " + tail
}

// Apply tracking to Latin control labels only. Code grid widths, joined
// scripts and text from the user's repository must remain unchanged.
func (f Typefaces) Spacing(label string) float32 {
	if strings.IndexFunc(label, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) }) >= 0 {
		return 0
	}
	switch f.Tracking {
	case 1:
		return 0
	case 2:
		return .8
	}
	return .42
}

// Fonts are opt-in and app-local. No endpoint, path or family is supplied
// by a host, repository or language model.
type optionalFont struct {
	family, path, digest string
	mono                 bool
}

var optionalFonts = []optionalFont{
	{"Atkinson Hyperlegible", "atkinsonhyperlegible/AtkinsonHyperlegible-Regular.ttf", "7fb917c89019896d0b52ee84b7cbb3304c18cb90b19a62f5e32712bd23e97669", false},
	{"Fira Mono", "firamono/FiraMono-Regular.ttf", "2e00b0cf3106a3d792f35711b7722740b76c02ee7300ea8c60f940584b7a8ac9", true},
	{"DM Mono", "dmmono/DMMono-Regular.ttf", "55b4c98f123daebb3ed27947ba47b2af00554fc6284d639a540bcef5e6258ad2", true},
}

const fontBase = "https://raw.githubusercontent.com/google/fonts/main/ofl/"
const maxFontSize = 1 << 20

func (face optionalFont) verified(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFontSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFontSize || fmt.Sprintf("%x", sha256.Sum256(data)) != face.digest {
		return nil, fmt.Errorf("font checksum mismatch: %s", face.family)
	}
	return data, nil
}

func (face optionalFont) fetch(client *http.Client) ([]byte, error) {
	resp, err := client.Get(fontBase + face.path)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("font server: %s", resp.Status)
	}
	return face.verified(resp.Body)
}

func writeFontFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".type-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

type TypePicker struct {
	Active Typefaces
	Open   bool
	path   string
	busy   string
	result <-chan fontResult
	notice string
	local  []ui.FontFamily
}
type fontResult struct {
	face optionalFont
	data []byte
	err  error
}

func (p *TypePicker) file(face optionalFont) string {
	return filepath.Join(filepath.Dir(p.path), "fonts", face.digest+".ttf")
}

func (p *TypePicker) Load(appearancePath string) {
	*p = TypePicker{}
	if appearancePath == "" {
		return
	}
	p.path = appearancePath + ".fonts"
	for _, face := range optionalFonts {
		f, e := os.Open(p.file(face))
		if e != nil {
			continue
		}
		data, e := face.verified(f)
		f.Close()
		if e == nil {
			_ = ui.RegisterFont(data, face.family)
		}
	}
	var prefs Typefaces
	data, e := os.ReadFile(p.path)
	if e != nil || json.Unmarshal(data, &prefs) != nil {
		return
	}
	if prefs.Tracking < 0 || prefs.Tracking > 2 {
		prefs.Tracking = 0
	}
	if prefs.Latin != "" || prefs.Code != "" || prefs.CJK != "" {
		p.scan()
		if !p.has(prefs.Latin, false) {
			prefs.Latin = ""
		}
		if !p.has(prefs.Code, true) {
			prefs.Code = ""
		}
		if !chineseFamily(prefs.CJK) || !p.has(prefs.CJK, false) {
			prefs.CJK = ""
		}
	}
	p.Active = prefs
}

func (p *TypePicker) scan() {
	p.local = nil
	for _, font := range ui.FontFamilies() {
		if font.Name == "" || strings.ContainsAny(font.Name, ",\r\n") || strings.HasPrefix(font.Name, "@") {
			continue
		}
		// Some platforms mark symbol-only faces as monospaced.
		name := strings.ToLower(font.Name)
		if strings.Contains(name, "emoji") || strings.Contains(name, "symbol") || strings.Contains(name, "dingbat") || strings.Contains(name, "signwriting") || strings.Contains(name, "icon") || strings.Contains(name, "wingdings") {
			continue
		}
		for _, face := range optionalFonts {
			if font.Name == face.family {
				font.Monospaced = face.mono
			}
		}
		p.local = append(p.local, font)
	}
}

// The native family list exposes names and pitch, but no script coverage.
// Offer common CJK families here instead of every Latin-only system face.
func chineseFamily(name string) bool {
	if strings.ContainsFunc(name, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return true
	}
	lower := strings.ToLower(name)
	for _, part := range []string{"cjk", "pingfang", "heiti", "songti", "hiragino sans gb", "yahei", "source han", "wenquanyi", "simsun", "simhei", "dengxian", "jhenghei", "harmonyos sans", "noto sans sc", "noto sans tc", "noto serif sc", "noto serif tc", "sarasa", "lxgw", "kaiti", "fangsong", "mingliu"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

func (p *TypePicker) has(name string, mono bool) bool {
	for _, family := range p.local {
		if family.Name == name && (!mono || family.Monospaced || name == "JetBrains Mono" || name == "IBM Plex Mono") {
			return true
		}
	}
	return false
}

func (p *TypePicker) start(face optionalFont) {
	if p.result != nil || p.path == "" {
		return
	}
	ch := make(chan fontResult, 1)
	p.result, p.busy, p.notice = ch, face.family, ""
	cache := p.file(face)
	go func() {
		client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		data, err := face.fetch(client)
		if err == nil {
			err = writeFontFile(cache, data)
		}
		ch <- fontResult{face, data, err}
	}()
}

// Poll registers a completed download on the render thread. Downloading
// makes a face available but never overrides a later selection or reset.
func (p *TypePicker) Poll(c *ui.Context) {
	if p.result == nil {
		return
	}
	select {
	case r := <-p.result:
		p.result, p.busy = nil, ""
		if r.err != nil || ui.RegisterFont(r.data, r.face.family) != nil {
			p.notice = "字体下载或校验失败"
			return
		}
		p.scan()
		p.notice = "已下载，请在上方选择"
	default:
		c.After(100 * time.Millisecond)
	}
}

func (p *TypePicker) save() {
	p.notice = ""
	if p.path == "" {
		return
	}
	data, e := json.Marshal(p.Active)
	if e != nil || writeFontFile(p.path, data) != nil {
		p.notice = "无法保存外观，仅在当前窗口生效"
	}
}

var typeBack = Icon("back")

func (p *TypePicker) Entry(c *ui.Context) {
	label := locale.T(c, "字体与间距")
	b := Control(c).Label(label).Tooltip(label).Center().Padding(0, 10).Gap(8).Radius(8).Height(48).Background(c.Theme().SurfaceHover)
	b.Children(func() {
		ui.Text(c, "Aa").Font(FontUI).FontSize(16).FontWeight(500)
		ui.Text(c, label).FontSize(13).Shrink(1).SingleLine()
	})
	if b.Clicked() {
		p.Open = true
		p.scan()
	}
}

func (p *TypePicker) View(c *ui.Context) {
	t := c.Theme()
	f := p.Active
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		b := Control(c).Label(locale.T(c, "返回")).Size(48, 48).Radius(9).Center()
		b.Children(func() {
			face := Feedback(c, ui.Box(c).Size(28, 28).Radius(7).Center())
			fg := Selection(c, b, face, false)
			face.Children(func() { PressIcon(c, b, typeBack).TextColor(fg) })
		})
		if b.Clicked() {
			p.Open = false
		}
		ui.Text(c, locale.T(c, "字体与间距")).FontSize(16).Bold().Basis(0).Grow(1)
		if f.TouchAction(c, locale.T(c, "重置"), nil, false, false).Clicked() {
			p.Active = Typefaces{}
		}
	})
	ui.Column(c).Padding(12).Gap(8).Radius(10).Background(t.SurfaceHover).Children(func() {
		ui.Text(c, "Brainstorm   ·   Review changes").FontSize(13.5).LetterSpacing(f.Spacing("Brainstorm")).FontWeight(500).SingleLine()
		ui.Text(c, "项目协作   "+locale.T(c, "验收标准")).FontSize(15).SingleLine()
		f.Monospace(ui.Text(c, "if id1 != list[0]")).Direction(ui.LeftToRight).FontSize(f.CodeSize(c, 13)).SingleLine()
	})
	row := func(label string, selected *string, names []string, resetFirst bool) {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(13).Basis(0).Grow(1)
			item := names[0]
			if *selected != "" {
				item = *selected
			}
			if ui.Select(c, &item, names).Label(label).Tooltip(item).WidthPercent(62).FontSize(13).Clip().Height(48).Changed() {
				*selected = item
				if item == names[0] && resetFirst {
					*selected = ""
				}
			}
		})
	}
	latin, cjk, mono := []string{"Lato", "Inter"}, []string{"Noto Sans SC"}, []string{"IBM Plex Mono", "JetBrains Mono"}
	for _, family := range p.local {
		name := family.Name
		if name == "IBM Plex Mono" || name == "JetBrains Mono" || name == "Lato" || name == "Inter" || name == "Woody Sans Arabic" || name == "Woody Sans KR" || name == "Woody Noto SC" || name == "Noto Sans SC" {
			continue
		}
		if family.Monospaced {
			mono = append(mono, name)
		} else {
			latin = append(latin, name)
		}
		if chineseFamily(name) {
			cjk = append(cjk, name)
		}
	}
	row(locale.T(c, "界面字体"), &p.Active.Latin, latin, true)
	row(locale.T(c, "中文字体"), &p.Active.CJK, cjk, true)
	row(locale.T(c, "等宽字体"), &p.Active.Code, mono, true)
	sizes := []string{"90%", "100%", "110%", "125%", "150%"}
	selected := fmt.Sprintf("%.0f%%", p.Active.codeScale()*100)
	row(locale.T(c, "代码字号"), &selected, sizes, false)
	if i := slices.Index(sizes, selected); i >= 0 {
		p.Active.CodePercent = []int{90, 0, 110, 125, 150}[i]
	}
	spacing := []string{locale.T(c, "标准"), locale.T(c, "紧凑"), locale.T(c, "宽松")}
	choice := spacing[p.Active.Tracking]
	row(locale.T(c, "按钮字距"), &choice, spacing, true)
	p.Active.Tracking = max(0, slices.Index(spacing, choice))
	if p.Active != f {
		p.save()
		c.After(0)
	}
	if p.notice != "" {
		ui.Text(c, locale.T(c, p.notice)).FontSize(12).TextColor(t.TextMuted)
	}
	if p.path == "" {
		return
	}
	ui.Text(c, locale.T(c, "可选字体")+"  ·  Google Fonts").FontSize(13).FontWeight(500)
	for _, face := range optionalFonts {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			kind := "Aa"
			if face.mono {
				kind = "</>"
			}
			ui.Text(c, kind).Font(FontMono).FontSize(12).Width(24).TextColor(t.TextMuted)
			ui.Text(c, face.family).FontSize(13).Basis(0).Grow(1)
			if p.has(face.family, face.mono) {
				ui.Text(c, locale.T(c, "已安装")).FontSize(12).TextColor(t.TextMuted)
				return
			}
			label := locale.T(c, "下载")
			if p.busy == face.family {
				label = "…"
			}
			b := f.TouchAction(c, label, nil, false, p.result != nil).Label(label + " " + face.family)
			if b.Clicked() && p.result == nil {
				p.start(face)
				c.After(0)
			}
		})
	}
}
