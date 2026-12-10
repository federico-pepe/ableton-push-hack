// ui_shadow.go — Shadow UI: hardware-driven interface rendered on Push 3 display.
//
// Activated when MIDI intercept is turned ON; deactivated when intercept turns OFF.
//
// Input mapping:
//   Jog wheel CW (CC70 val=127)       scroll / move down
//   Jog wheel CCW (CC70 val=1)        scroll / move up
//   Jog wheel press (CC94)            enter / select
//   Jog wheel click-left (CC93)       back
//   D-pad up/down (CC46/47)           scroll / move
//   D-pad right (CC45)                enter / select
//   D-pad center (CC91)               enter / select
//   D-pad left (CC44)                 back
//   Top button 1 (CC102)              Files panel
//   Top button 2 (CC103)              System panel
//
// Display layout (960×160):
//   y=0..17    top strip  — panel tabs (18px)
//   y=18..141  content    — panel content (124px)
//   y=142..159 bot strip  — action hints (18px)

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/federico-pepe/ableton-push-hack/core/gfx"
	gtext "github.com/federico-pepe/ableton-push-hack/core/gfx/text"
	"github.com/federico-pepe/ableton-push-hack/core/gfx/widgets"
	"github.com/federico-pepe/ableton-push-hack/core/push3"

	"push-manager/rscript"
)

// ── Layout constants ──────────────────────────────────────────────────────────

const (
	suiW          = push3.VisW
	suiH          = push3.VisH
	suiTopH       = 18                      // top strip height
	suiBotH       = 18                      // bottom strip height
	suiContentY   = suiTopH                 // content starts at y=18
	suiContentBot = suiH - suiBotH          // content ends at y=142
	suiContentH   = suiContentBot - suiTopH // 124px
	suiColW       = 120                     // 960/8 per column
)

// ── Colors ────────────────────────────────────────────────────────────────────

var (
	suiBlack    = color.NRGBA{0, 0, 0, 255}
	suiWhite    = color.NRGBA{255, 255, 255, 255}
	suiGray     = color.NRGBA{120, 120, 120, 255}
	suiDarkGray = color.NRGBA{30, 30, 30, 255}
	suiSelect   = color.NRGBA{0, 90, 200, 255}
	suiDirColor = color.NRGBA{180, 210, 255, 255}
	suiAccent   = color.NRGBA{200, 40, 40, 255} // red — delete confirm highlight
)

// ── Icon loader ───────────────────────────────────────────────────────────────

const suiIconBase = "/opt/push3/products/push3/assets/Images/Browser/"
const suiIconH = 13 // target icon height in pixels

var (
	suiIconCache   = map[string]*image.NRGBA{}
	suiIconCacheMu sync.Mutex
)

// loadSuiIcon loads, scales, and caches a Push Browser PNG icon by filename.
// Returns nil if the file cannot be read or decoded.
func loadSuiIcon(name string) *image.NRGBA {
	suiIconCacheMu.Lock()
	if img, ok := suiIconCache[name]; ok {
		suiIconCacheMu.Unlock()
		return img
	}
	suiIconCacheMu.Unlock()

	f, err := os.Open(suiIconBase + name)
	if err != nil {
		return nil
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil
	}

	// Scale to suiIconH maintaining aspect ratio
	sb := src.Bounds()
	dstW := sb.Dx() * suiIconH / sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, suiIconH))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, sb, xdraw.Over, nil)

	suiIconCacheMu.Lock()
	suiIconCache[name] = dst
	suiIconCacheMu.Unlock()
	return dst
}

// iconNameForEntry returns the Browser PNG filename for a file panel entry.
func iconNameForEntry(e filePanelEntry) string {
	if e.isUSB {
		return "Sidebar_Computer.png"
	}
	if e.isDir {
		n := strings.ToLower(e.name)
		if strings.HasSuffix(n, " project") || strings.HasSuffix(n, " project files") || strings.HasSuffix(n, ".als project") {
			return "Sidebar_CurrentProject.png"
		}
		return "Sidebar_Folder.png"
	}
	switch strings.ToLower(filepath.Ext(e.name)) {
	case ".als":
		return "Set.png"
	case ".asd":
		return "DefaultSet.png"
	case ".wav", ".aif", ".aiff", ".flac", ".mp3", ".ogg", ".m4a", ".opus", ".aac":
		return "Audio.png"
	}
	return ""
}

// drawIcon composites a cached icon onto img at pixel (x, y).
func drawIcon(img *image.NRGBA, icon *image.NRGBA, x, y int) {
	gfx.DrawIcon(img, icon, x, y)
}

// ── Panel interface ────────────────────────────────────────────────────────────

// jogHandler is implemented by panels that respond to jog-wheel rotation
// (which arrives as CCJogWheel val=127 CW / val=1 CCW, not a normal press).
type jogHandler interface{ handleJog(uint8) }

// panelDef declares one built-in Shadow UI tab: its stable id (what the
// user's tab config in shadow_ui.json refers to), the label drawn on the top
// strip, and the hack id it depends on. requires == "" means always
// available; any other value gates the tab on that hack being deployed,
// checked live via hackInstalled so installing/removing it through the
// catalog takes effect without a push-manager restart.
//
// This is only the *built-in* half of the tab list. shadow_tabs.go merges it
// with any installed hack declaring shadow_ui, then applies the user's own
// order/on-off — which is why no tab's screen position is hardcoded here any
// more: the CC for a tab is CCScreenTopN(its position in the resolved list).
var panelDefs = []struct {
	id       string
	label    string
	requires string
	new      func() Panel
}{
	{"files", "FILES", "", func() Panel { return newFilePanel() }},
	{"stats", "SYSTEM", "", func() Panel { return newStatsPanel() }},
	{"midi", "MIDI", "", func() Panel { return newMidiPanel() }},
	{"browser", "BROWSER", needsPushHack, func() Panel { return newBrowserPanel() }},
	{"plugins", "PLUGINS", needsPushHack, func() Panel { return newPluginsPanel() }},
	{"catalog", "CATALOG", "", func() Panel { return newCatalogPanel() }},
}

type Panel interface {
	Render(img *image.NRGBA)
	HandleCC(cc, val uint8)
	Label() string
	// SoftBotStrip returns up to 8 soft-buttons for the under-screen bottom
	// buttons (CC20-27) and a navigation hint shown on the right side of the
	// bottom strip. State drives styling (see widgets.SoftButtonState)
	// instead of the label text itself — see
	// discovery/shadow-ui-component-framework.md.
	SoftBotStrip() ([8]widgets.SoftButton, string)
	// BotLEDColors returns the LED color (0–127) for each of the 8 bottom
	// buttons. 0 = off; non-zero = lit at that palette index. Called on
	// panel activation and whenever state changes (e.g. clipboard filled,
	// USB cursor moved).
	BotLEDColors() [8]uint8
}

// ── ShadowUI ──────────────────────────────────────────────────────────────────

type ShadowUI struct {
	mu       sync.Mutex
	active   bool
	tabs     []uiEntry // resolved at start: user order, switched on, available
	panels   []Panel   // one per tab, same index
	panelIdx int
	stopCh   chan struct{}
	updShown bool // render loop only: the update bar was up last frame
}

var shadowUI = &ShadowUI{}

// shadowUIStart activates the shadow UI: sets display takeover mode and starts
// the render loop. Safe to call multiple times — no-op if already active.
// shadowTabColor is the LED color for the active panel tab button.
const shadowTabColor = 122 // WHITE_MIDI_VALUE — standard lit-white CC button

// Shadow UI under-screen soft-button LED colors.
const (
	suiBotWhite = uint8(122) // resting lit-white
	suiBotGreen = uint8(11)  // active / momentary-press feedback
)

// shadowTabColor is the LED color for the active panel tab button.
// (already declared above — kept here for reference)

// shadowRegisterLEDs registers shadow UI LED configs and lights initial state.
//   - CCScreenTop1/2/3: exclusive group "shadow-tabs" (tabs switch panels)
//   - CCSettings (CC30): exclusive solo group "settings-anchor" — single press
//     re-sends same value, keeping the anchor LED lit while shadow UI is active
//
// Must be called without ledConfigMu held.
func shadowRegisterLEDs(nTabs, activePanelIdx int) {
	ledConfigMu.Lock()
	for i := 0; i < maxShadowTabs; i++ {
		cc := CCScreenTopN(i)
		if i < nTabs {
			ledConfigs[cc] = LEDConfig{Mode: LEDModeExclusive, Color: shadowTabColor, Group: "shadow-tabs"}
		} else {
			delete(ledConfigs, cc)
		}
	}
	ledConfigs[CCSettings] = LEDConfig{Mode: LEDModeExclusive, Color: 127, Group: "settings-anchor"}
	ledConfigMu.Unlock()
	// Bottom button LEDs are managed dynamically via updateBotLEDs — no static config needed.

	if activePanelIdx < nTabs {
		go exclusiveLED(CCScreenTopN(activePanelIdx), shadowTabColor)
	}
}

// shadowUnregisterLEDs removes shadow UI LED configs.
// Tab LEDs are turned off explicitly; CCSettings is cleared by the intercept-OFF
// sequence (clearAllLEDs) so no explicit send needed here.
func shadowUnregisterLEDs() {
	ledConfigMu.Lock()
	for i := 0; i < maxShadowTabs; i++ {
		delete(ledConfigs, CCScreenTopN(i))
	}
	delete(ledConfigs, CCSettings)
	ledConfigMu.Unlock()
	for i := 0; i < maxShadowTabs; i++ {
		sendSeqCC(0, CCScreenTopN(i), 0) //nolint:errcheck
	}
	// Clear all bottom button LEDs.
	for _, cc := range []uint8{CCScreenBot1, CCScreenBot2, CCScreenBot3, CCScreenBot4,
		CCScreenBot5, CCScreenBot6, CCScreenBot7, CCScreenBot8} {
		sendSeqCC(0, cc, 0) //nolint:errcheck
	}
}

// updateBotLEDs sends the correct LED values for all 8 bottom buttons based
// on the active panel's current state. Call in a goroutine to avoid blocking
// MIDI.
func updateBotLEDs(panel Panel) {
	colors := panel.BotLEDColors()
	updateOverrideLEDs(&colors) // the update bar's button (ui_update.go)
	for i := 0; i < 8; i++ {
		sendSeqCC(0, CCScreenBotN(i), int32(colors[i])) //nolint:errcheck
	}
}

// shadowUIRefreshBotLEDs relights the under-screen buttons for the current
// panel, with the update bar's changes on top.
func shadowUIRefreshBotLEDs() {
	shadowUI.mu.Lock()
	var panel Panel
	if shadowUI.active && shadowUI.panelIdx < len(shadowUI.panels) {
		panel = shadowUI.panels[shadowUI.panelIdx]
	}
	shadowUI.mu.Unlock()
	if panel != nil {
		updateBotLEDs(panel)
	}
}

// buildTabs resolves the user's tab config into live panels. Caller holds
// shadowUI.mu. An existing panel is kept when its tab survives the change, so
// reordering the list from the web UI does not throw away a browser's cursor
// or a catalog's fetched listing. keyed by id + port: a hack reinstalled
// through the catalog gets a new port, and a kept panel would poll the old one.
func (s *ShadowUI) buildTabs() {
	key := func(t uiEntry) string { return t.ID + ":" + strconv.Itoa(t.Port) }
	prev := make(map[string]Panel, len(s.tabs))
	for i, t := range s.tabs {
		if i < len(s.panels) {
			prev[key(t)] = s.panels[i]
		}
	}
	tabs := activeShadowTabs()
	// Build the whole list, then swap it in. renderFrame copies s.panels
	// under the lock, but a half-filled s.panels (nil entries) must never be
	// visible: a nil Panel's Label() panics, and that crashed push-manager
	// with the intercept on and the screen taken (catalog install, 2026-10-19).
	panels := make([]Panel, len(tabs))
	for i, t := range tabs {
		if p, ok := prev[key(t)]; ok {
			panels[i] = p
		} else {
			panels[i] = t.newPanel()
		}
	}
	s.tabs, s.panels = tabs, panels
	if s.panelIdx >= len(s.panels) {
		s.panelIdx = 0
	}
}

// shadowUIReload re-resolves the tab config while the UI is running — called
// when the web UI saves new settings. No-op when the Shadow UI is not up;
// shadowUIStart resolves fresh anyway.
func shadowUIReload() {
	shadowUI.mu.Lock()
	if !shadowUI.active {
		shadowUI.mu.Unlock()
		return
	}
	shadowUI.buildTabs()
	n, idx := len(shadowUI.tabs), shadowUI.panelIdx
	var panel Panel
	if n > 0 {
		panel = shadowUI.panels[idx]
	}
	shadowUI.mu.Unlock()
	shadowRegisterLEDs(n, idx)
	if panel != nil {
		go updateBotLEDs(panel)
	}
}

func shadowUIStart() {
	shadowUI.mu.Lock()
	defer shadowUI.mu.Unlock()
	if shadowUI.active || directDisplayOn() {
		return // direct mode: the screen belongs to another app
	}
	shadowUI.buildTabs()
	shadowUI.panelIdx = 0
	shadowUI.stopCh = make(chan struct{})
	shadowUI.active = true
	if err := shmSetMode(2); err != nil {
		log.Printf("shadow_ui: shmSetMode(2): %v", err)
	}
	go shadowUI.renderLoop()
	shadowRegisterLEDs(len(shadowUI.tabs), 0)
	if len(shadowUI.panels) > 0 {
		go updateBotLEDs(shadowUI.panels[0])
	}
	log.Printf("shadow_ui: started (%d tabs)", len(shadowUI.tabs))
}

// shadowUIStop deactivates the shadow UI and restores passthrough display mode.
func shadowUIStop() {
	shadowUI.mu.Lock()
	defer shadowUI.mu.Unlock()
	if !shadowUI.active {
		return
	}
	shadowUI.active = false
	close(shadowUI.stopCh)
	if err := shmSetMode(0); err != nil {
		log.Printf("shadow_ui: shmSetMode(0): %v", err)
	}
	shadowUnregisterLEDs()
	log.Printf("shadow_ui: stopped")
}

// shadowUISwitchToBrowse switches the active shadow UI to the Browse panel and
// lights its tab. No-op if the shadow UI is not running.
func shadowUISwitchToBrowse() { shadowUISwitchTo("browser") }

// shadowUISwitchTo switches the running Shadow UI to the tab with this id
// and lights it: Push Hack Home opening a tool. No-op if the Shadow UI is
// not running or the tab is not shown.
func shadowUISwitchTo(id string) {
	shadowUI.mu.Lock()
	idx := -1
	for i, t := range shadowUI.tabs {
		if t.ID == id {
			idx = i
			break
		}
	}
	if !shadowUI.active || idx < 0 {
		shadowUI.mu.Unlock()
		return // the tab is switched off, or its hack is not installed
	}
	shadowUI.panelIdx = idx
	panel := shadowUI.panels[idx]
	shadowUI.mu.Unlock()
	go exclusiveLED(CCScreenTopN(idx), shadowTabColor)
	go updateBotLEDs(panel)
}

// shadowUIExitAfterLoad closes the shadow UI after a preset is loaded — turns
// MIDI intercept OFF (so pads/keys play the new device) and stops the UI,
// mirroring the intercept-OFF path. Shows a brief confirmation OSD.
func shadowUIExitAfterLoad(name string) {
	if filt := ensureMidiFilt(); filt != nil {
		filt[4] = 0
	}
	shadowUIStop()
	select {
	case osdCh <- OSDRequest{
		Lines: []OSDLine{
			{Text: "PUSH HACK", Scale: 2},
			{Text: "Loaded", Scale: 1},
			{Text: truncate(name, 24), Scale: 1},
		},
		Duration: 1500 * time.Millisecond,
	}:
	default:
	}
}

// shadowUIIsActive reports whether the shadow UI is currently running.
func shadowUIIsActive() bool {
	shadowUI.mu.Lock()
	defer shadowUI.mu.Unlock()
	return shadowUI.active
}

// shadowUIHandleCC routes a CC event into the active shadow UI.
// Called from the MIDI reader goroutine.
func shadowUIHandleCC(cc, val uint8) {
	if shadowUIIsActive() && updateCC(cc, val) { // update bar and prompt (ui_update.go)
		return
	}
	shadowUI.mu.Lock()
	if !shadowUI.active {
		shadowUI.mu.Unlock()
		return
	}
	// Top buttons switch panels (press only). A tab's CC is its position in
	// the resolved list, so a button past the last tab is simply a no-op.
	if val == 127 && cc >= CCScreenTop1 && cc < CCScreenTop1+maxShadowTabs {
		i := int(cc - CCScreenTop1)
		if i >= len(shadowUI.panels) {
			shadowUI.mu.Unlock()
			return
		}
		already := shadowUI.panelIdx == i
		shadowUI.panelIdx = i
		panel := shadowUI.panels[i]
		shadowUI.mu.Unlock()
		// Re-pressing the MIDI tab exits the monitor sub-view; entering the
		// panel fresh always lands on the main (intercept/forward) view.
		if mp, ok := panel.(*MidiPanel); ok {
			if already {
				mp.handleTabReenter()
			} else {
				mp.monitor = false
			}
		}
		go exclusiveLED(cc, shadowTabColor)
		go updateBotLEDs(panel)
		return
	}
	if len(shadowUI.panels) == 0 {
		shadowUI.mu.Unlock()
		return
	}
	panel := shadowUI.panels[shadowUI.panelIdx]
	shadowUI.mu.Unlock()
	// Jog wheel sends val=127 (CW) and val=1 (CCW) — special case
	if cc == CCJogWheel {
		if jh, ok := panel.(jogHandler); ok {
			jh.handleJog(val)
		}
		return
	}
	panel.HandleCC(cc, val)
}

func (s *ShadowUI) renderLoop() {
	ticker := time.NewTicker(33 * time.Millisecond) // ~30 fps
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.renderFrame()
		}
	}
}

func (s *ShadowUI) renderFrame() {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return
	}
	if len(s.panels) == 0 {
		s.mu.Unlock()
		return // every tab switched off: leave the last frame up
	}
	panel := s.panels[s.panelIdx]
	panelIdx := s.panelIdx
	// A copy: the tab strip below is drawn after the lock is released, and
	// buildTabs may replace s.panels meanwhile.
	panels := append([]Panel(nil), s.panels...)
	s.mu.Unlock()

	img := image.NewNRGBA(image.Rect(0, 0, suiW, suiH))
	fillRect(img, 0, 0, suiW, suiH, suiBlack)

	// Strips
	drawPanelTabs(img, panels, panelIdx)
	buttons, hint := panel.SoftBotStrip()
	buttons, hint = updateStrip(buttons, hint)
	widgets.DrawBotStrip(img, widgets.Default, suiContentBot, suiW, suiColW, suiBotH, buttons, hint)

	// Panel content (clipped to content area)
	panel.Render(img)
	drawUpdate(img)
	if shown := updateBarShown(); shown != s.updShown {
		s.updShown = shown
		go updateBotLEDs(panel) // the 8th button's LED follows the bar
	}

	pixels := imageToBGR565(img)
	if err := shmWritePixels(pixels); err != nil {
		log.Printf("shadow_ui: shmWritePixels: %v", err)
	}
}

// ── Drawing helpers ───────────────────────────────────────────────────────────

func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	gfx.FillRect(img, x, y, w, h, c)
}

// drawText draws string at pixel (x, baseline) using basicfont at 1× scale.
func drawText(img *image.NRGBA, x, baseline int, s string, col color.NRGBA) {
	gtext.Draw(img, x, baseline, s, col)
}

// textWidth returns pixel width of s at 1× scale.
func textWidth(s string) int { return gtext.Width(s) }

// drawPanelTabs renders the top 18px strip with panel labels.
// Active panel gets a white background with black text. The slice is already
// the resolved, switched-on, dependency-satisfied list (ui_tabs.go), so every
// entry gets a column — nothing to skip here.
func drawPanelTabs(img *image.NRGBA, panels []Panel, activeIdx int) {
	fillRect(img, 0, 0, suiW, suiTopH, suiDarkGray)
	for i, p := range panels {
		x := i * suiColW
		label := p.Label()
		if i == activeIdx {
			fillRect(img, x, 0, suiColW, suiTopH, suiWhite)
			// Center label
			lx := x + (suiColW-textWidth(label))/2
			drawText(img, lx, suiTopH-4, label, suiBlack)
		} else {
			lx := x + (suiColW-textWidth(label))/2
			drawText(img, lx, suiTopH-4, label, suiGray)
		}
	}
}

// truncate truncates s to at most maxRunes runes, appending "…" if cut.
func truncate(s string, maxRunes int) string {
	return gtext.Truncate(s, maxRunes)
}

// ── FilePanel ─────────────────────────────────────────────────────────────────

const (
	fileRowH = 16                     // px per row
	fileRows = suiContentH / fileRowH // = 7 rows
)

type filePanelEntry struct {
	name  string
	path  string
	isDir bool
	isUSB bool
}

// FilePanel is a hierarchical file browser panel.
type FilePanel struct {
	mu            sync.Mutex
	stack         []string // dir navigation stack; empty = roots view
	entries       []filePanelEntry
	cursor        int
	scroll        int
	clipboard     string    // path of copied item; "" = nothing
	status        string    // transient status message shown in breadcrumb
	statusTime    time.Time // when status was set; cleared after 3s
	deleteConfirm bool      // waiting for second DELETE press to confirm
}

func newFilePanel() *FilePanel {
	fp := &FilePanel{}
	fp.loadRoots()
	return fp
}

func (fp *FilePanel) Label() string { return "FILES" }

// loadRoots populates entries with the configured allowed roots + USB drives.
func (fp *FilePanel) loadRoots() {
	fp.stack = nil
	fp.entries = nil
	fp.cursor = 0
	fp.scroll = 0

	seen := map[string]bool{}
	for _, root := range fileOps.allowedRoots {
		if seen[root] {
			continue
		}
		seen[root] = true

		if root == "/run/media" {
			// Expand to mounted drives — same filtering as handleRoots in main.go:
			// skip "swap*" dirs and dirs on the same device as /run/media (not actually mounted).
			var parentStat syscall.Stat_t
			if err := syscall.Stat(root, &parentStat); err != nil {
				continue
			}
			dirs, err := os.ReadDir(root)
			if err != nil {
				continue
			}
			for _, d := range dirs {
				if !d.IsDir() || strings.HasPrefix(d.Name(), "swap") {
					continue
				}
				p := root + "/" + d.Name()
				var childStat syscall.Stat_t
				if err := syscall.Stat(p, &childStat); err != nil {
					continue
				}
				if childStat.Dev == parentStat.Dev {
					continue // same filesystem — not actually mounted
				}
				fp.entries = append(fp.entries, filePanelEntry{
					name:  d.Name(),
					path:  p,
					isDir: true,
					isUSB: true,
				})
			}
		} else {
			label := root
			if root == "/data/Music/Ableton" || root == "/data/Music" {
				label = "Ableton Library"
			}
			fp.entries = append(fp.entries, filePanelEntry{
				name:  label,
				path:  root,
				isDir: true,
			})
		}
	}
}

// loadDir populates entries from a directory path via fileOps.List.
func (fp *FilePanel) loadDir(path string) {
	entries, err := fileOps.List(path, false)
	if err != nil {
		log.Printf("shadow_ui FilePanel: list %q: %v", path, err)
		fp.entries = nil
		fp.cursor = 0
		fp.scroll = 0
		return
	}
	fp.entries = make([]filePanelEntry, 0, len(entries))
	fp.cursor = 0
	fp.scroll = 0
	for _, e := range entries {
		fp.entries = append(fp.entries, filePanelEntry{
			name:  e.Name,
			path:  e.Path,
			isDir: e.IsDir,
		})
	}
}

func (fp *FilePanel) HandleCC(cc, val uint8) {
	fp.mu.Lock()
	defer fp.mu.Unlock()

	if val != 127 {
		return // only handle press events
	}

	switch cc {
	case CCJogWheel:
		return // handled below with val check
	// ── Navigation ──────────────────────────────────────────────────────────
	case CCDPadDown:
		fp.deleteConfirm = false
		fp.moveCursor(1)
	case CCDPadUp:
		fp.deleteConfirm = false
		fp.moveCursor(-1)
	case CCJogPress, CCDPadCenter, CCDPadRight:
		fp.deleteConfirm = false
		fp.enter()
	case CCJogClickLeft, CCDPadLeft:
		fp.deleteConfirm = false
		fp.back()
	// ── Actions (bottom buttons) ─────────────────────────────────────────────
	case CCScreenBot1: // COPY
		fp.copyEntry()
	case CCScreenBot2: // PASTE
		fp.pasteEntry()
	case CCScreenBot3: // DELETE (two-press confirm)
		fp.deleteEntry()
	case CCScreenBot4: // EJECT
		fp.ejectUSB()
	}
}

func (fp *FilePanel) handleJog(val uint8) {
	fp.mu.Lock()
	defer fp.mu.Unlock()
	fp.deleteConfirm = false
	switch val {
	case 127: // CW → move up
		fp.moveCursor(-1)
	case 1: // CCW → move down
		fp.moveCursor(1)
	}
}

func (fp *FilePanel) moveCursor(delta int) {
	if len(fp.entries) == 0 {
		return
	}
	fp.cursor += delta
	if fp.cursor < 0 {
		fp.cursor = 0
	}
	if fp.cursor >= len(fp.entries) {
		fp.cursor = len(fp.entries) - 1
	}
	// Keep cursor in visible window
	if fp.cursor < fp.scroll {
		fp.scroll = fp.cursor
	}
	if fp.cursor >= fp.scroll+fileRows {
		fp.scroll = fp.cursor - fileRows + 1
	}
}

func (fp *FilePanel) enter() {
	if len(fp.entries) == 0 || fp.cursor >= len(fp.entries) {
		return
	}
	e := fp.entries[fp.cursor]
	if !e.isDir {
		return // files: no action yet
	}
	fp.stack = append(fp.stack, e.path)
	fp.loadDir(e.path)
}

func (fp *FilePanel) back() {
	if len(fp.stack) == 0 {
		return // already at roots
	}
	fp.stack = fp.stack[:len(fp.stack)-1]
	if len(fp.stack) == 0 {
		fp.loadRoots()
	} else {
		fp.loadDir(fp.stack[len(fp.stack)-1])
	}
}

// setStatus sets a transient status message (call under fp.mu held).
func (fp *FilePanel) setStatus(msg string) {
	fp.status = msg
	fp.statusTime = time.Now()
}

// SoftBotStrip returns context-sensitive bottom buttons and nav hint.
func (fp *FilePanel) SoftBotStrip() ([8]widgets.SoftButton, string) {
	fp.mu.Lock()
	clipboard := fp.clipboard
	deleteConfirm := fp.deleteConfirm
	isAtRoots := len(fp.stack) == 0
	var isUSBCursor bool
	if fp.cursor < len(fp.entries) {
		isUSBCursor = fp.entries[fp.cursor].isUSB && isAtRoots
	}
	fp.mu.Unlock()

	var buttons [8]widgets.SoftButton
	buttons[0] = widgets.SoftButton{Label: "COPY"}
	if clipboard != "" {
		buttons[1] = widgets.SoftButton{Label: "PASTE"}
	}
	if deleteConfirm {
		buttons[2] = widgets.SoftButton{Label: "CONFIRM?", State: widgets.SoftConfirm}
	} else {
		buttons[2] = widgets.SoftButton{Label: "DELETE", State: widgets.SoftOff}
	}
	if isUSBCursor {
		buttons[3] = widgets.SoftButton{Label: "EJECT"}
	}
	return buttons, ""
}

// BotLEDColors returns LED colors for the 8 bottom buttons reflecting current state.
// Bot1 (COPY) always lit; Bot2 (PASTE) lit when clipboard non-empty;
// Bot3 (DELETE) always lit; Bot4 (EJECT) lit only when USB drive is under cursor.
func (fp *FilePanel) BotLEDColors() [8]uint8 {
	fp.mu.Lock()
	clipboard := fp.clipboard
	isAtRoots := len(fp.stack) == 0
	var isUSBCursor bool
	if fp.cursor < len(fp.entries) {
		isUSBCursor = fp.entries[fp.cursor].isUSB && isAtRoots
	}
	fp.mu.Unlock()

	const white = uint8(122) // WHITE_MIDI_VALUE
	const red = uint8(1)     // palette index 1 = red
	var colors [8]uint8
	colors[0] = white // COPY — always available
	if clipboard != "" {
		colors[1] = white // PASTE — only when clipboard has something
	}
	colors[2] = red // DELETE — always available, red to signal destructive
	if isUSBCursor {
		colors[3] = white // EJECT — only for USB drives at root
	}
	return colors
}

// copyEntry copies the cursor entry path to clipboard.
// Call under fp.mu held.
func (fp *FilePanel) copyEntry() {
	if fp.cursor >= len(fp.entries) {
		return
	}
	e := fp.entries[fp.cursor]
	fp.clipboard = e.path
	fp.deleteConfirm = false
	fp.setStatus("Copied: " + e.name)
	go updateBotLEDs(fp) // Bot2 (PASTE) should light up
}

// pasteEntry copies clipboard item into current directory.
// Spawns goroutine; call under fp.mu held (releases before goroutine starts).
func (fp *FilePanel) pasteEntry() {
	if fp.clipboard == "" {
		fp.setStatus("Nothing to paste")
		return
	}
	if len(fp.stack) == 0 {
		fp.setStatus("Navigate into a folder first")
		return
	}
	src := fp.clipboard
	dstDir := fp.stack[len(fp.stack)-1]
	dstPath := filepath.Join(dstDir, filepath.Base(src))
	fp.setStatus("Copying...")
	go func() {
		err := fileOps.Copy(src, dstPath)
		fp.mu.Lock()
		if err != nil {
			fp.setStatus("Copy error: " + err.Error())
			fp.mu.Unlock()
			return
		}
		fp.clipboard = ""
		fp.setStatus("Pasted!")
		fp.loadDir(dstDir)
		fp.mu.Unlock()
		updateBotLEDs(fp) // Bot2 (PASTE) should go dark — clipboard cleared
	}()
}

// deleteEntry deletes cursor entry with two-press confirmation.
// Call under fp.mu held.
func (fp *FilePanel) deleteEntry() {
	if fp.cursor >= len(fp.entries) {
		return
	}
	e := fp.entries[fp.cursor]
	if !fp.deleteConfirm {
		fp.deleteConfirm = true
		fp.setStatus("Delete \"" + truncate(e.name, 30) + "\"? Press DELETE again")
		return
	}
	// Confirmed
	fp.deleteConfirm = false
	path := e.path
	// Determine reload target before entry disappears
	var reloadPath string
	if len(fp.stack) > 0 {
		reloadPath = fp.stack[len(fp.stack)-1]
	}
	fp.setStatus("Deleting...")
	go func() {
		err := fileOps.DeleteAll(path)
		fp.mu.Lock()
		defer fp.mu.Unlock()
		if err != nil {
			fp.setStatus("Delete error: " + err.Error())
			return
		}
		fp.setStatus("Deleted!")
		if reloadPath != "" {
			fp.loadDir(reloadPath)
		} else {
			fp.loadRoots()
		}
	}()
}

// ejectUSB unmounts the USB drive under cursor (only valid at roots view).
// Call under fp.mu held.
func (fp *FilePanel) ejectUSB() {
	if len(fp.stack) != 0 || fp.cursor >= len(fp.entries) {
		return
	}
	e := fp.entries[fp.cursor]
	if !e.isUSB {
		fp.setStatus("Not a USB drive")
		return
	}
	path := e.path
	if err := syscall.Unmount(path, 0); err != nil {
		fp.setStatus("Eject failed: " + err.Error())
		return
	}
	// Remove automount lock so drive can re-mount on replug
	os.Remove("/tmp/.automount-" + filepath.Base(path))
	fp.setStatus("Ejected: " + e.name)
	fp.loadRoots()
	go updateBotLEDs(fp) // Bot4 (EJECT) should go dark — no USB cursor anymore
}

// currentPath returns a display string for the breadcrumb.
func (fp *FilePanel) currentPath() string {
	if len(fp.stack) == 0 {
		return "/ roots"
	}
	p := fp.stack[len(fp.stack)-1]
	if len(p) > 50 {
		p = "…" + p[len(p)-49:]
	}
	return p
}

func (fp *FilePanel) Render(img *image.NRGBA) {
	fp.mu.Lock()
	entries := fp.entries
	cursor := fp.cursor
	scroll := fp.scroll
	breadcrumb := fp.currentPath()
	// Show status for 3s, then fall back to breadcrumb
	statusText := ""
	if fp.status != "" && time.Since(fp.statusTime) < 3*time.Second {
		statusText = fp.status
	} else if fp.status != "" {
		fp.status = ""
	}
	fp.mu.Unlock()

	rows := make([]widgets.ListRow, len(entries))
	for i, e := range entries {
		bg, textCol := widgets.Default.Black, widgets.Default.White
		if e.isDir {
			textCol = widgets.Default.DirColor
		}
		var icon *image.NRGBA
		if iconName := iconNameForEntry(e); iconName != "" {
			icon = loadSuiIcon(iconName)
		}
		rows[i] = widgets.ListRow{
			Icon:    icon,
			Text:    gtext.Truncate(e.name, 110),
			Bg:      bg,
			TextCol: textCol,
		}
	}
	emptyText := ""
	if len(entries) == 0 {
		emptyText = "(empty)"
	}
	widgets.RenderList(img, widgets.Default, widgets.ListView{
		Rows:       rows,
		Cursor:     cursor,
		Scroll:     scroll,
		Breadcrumb: gtext.Truncate(breadcrumb, 100),
		Status:     statusText,
		EmptyText:  emptyText,
	}, suiContentY, suiW, fileRowH, suiContentBot)
}

// ── StatsPanel (the SYSTEM tab) ───────────────────────────────────────────────

// StatsPanel is the SYSTEM tab: the same facts as the web System page, in two
// columns. Data refreshes in the background at most every 3s (collectStats
// samples CPU over 250ms and the script check may wait on Live), so Render
// never blocks the frame loop.
type StatsPanel struct {
	mu        sync.Mutex
	cache     SystemStats
	script    rscript.State
	loaded    bool
	busy      bool
	lastFetch time.Time
}

func newStatsPanel() *StatsPanel              { return &StatsPanel{} }
func (sp *StatsPanel) Label() string          { return "SYSTEM" }
func (sp *StatsPanel) HandleCC(cc, val uint8) {} // no navigation
func (sp *StatsPanel) SoftBotStrip() ([8]widgets.SoftButton, string) {
	return [8]widgets.SoftButton{}, ""
}
func (sp *StatsPanel) BotLEDColors() [8]uint8 { return [8]uint8{} } // no actions on System

// snapshot returns the cached data and starts a refresh when it is stale.
func (sp *StatsPanel) snapshot() (SystemStats, rscript.State, bool) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if !sp.busy && time.Since(sp.lastFetch) >= 3*time.Second {
		sp.busy = true
		go func() {
			fresh := collectStats("/data")
			scr := rscript.Read(remoteScriptsRoot, bridgeHello)
			sp.mu.Lock()
			sp.cache, sp.script, sp.loaded = fresh, scr, true
			sp.lastFetch = time.Now()
			sp.busy = false
			sp.mu.Unlock()
		}()
	}
	return sp.cache, sp.script, sp.loaded
}

type sysLine struct{ label, value string }

// scriptLine says what state the PushHack Remote Script is in.
func scriptLine(st rscript.State) string {
	switch {
	case st.Running && st.NeedsRestart:
		return "v" + st.RunningVersion + " running, restart Live to update"
	case st.Running:
		return "v" + st.RunningVersion + " running"
	case st.Installed:
		return "installed, not running in Live"
	}
	return "not installed"
}

func (sp *StatsPanel) lines() (left, right []sysLine) {
	stats, scr, loaded := sp.snapshot()
	if !loaded {
		return []sysLine{{"System", "reading..."}}, nil
	}
	left = append(left, sysLine{"CPU", fmt.Sprintf("%.1f%%", stats.CPUPercent)})
	if stats.Memory != nil {
		usedMB := float64(stats.Memory.Used) / 1024 / 1024
		totalMB := float64(stats.Memory.Total) / 1024 / 1024
		left = append(left, sysLine{"Memory", fmt.Sprintf("%.0f / %.0f MB", usedMB, totalMB)})
	}
	if stats.Disk != nil {
		usedGB := float64(stats.Disk.Used) / 1024 / 1024 / 1024
		totalGB := float64(stats.Disk.Total) / 1024 / 1024 / 1024
		left = append(left, sysLine{"Storage", fmt.Sprintf("%.1f / %.1f GB", usedGB, totalGB)})
	}
	if stats.Battery != nil {
		left = append(left, sysLine{"Battery", fmt.Sprintf("%d%% %s", stats.Battery.Percent, stats.Battery.Status)})
	}
	uptime := time.Duration(stats.UptimeSeconds * float64(time.Second))
	left = append(left, sysLine{"Uptime", fmt.Sprintf("%dh %02dm", int(uptime.Hours()), int(uptime.Minutes())%60)})

	right = append(right, sysLine{"Push Hack", "v" + buildVersion})
	right = append(right, sysLine{"Script", scriptLine(scr)})
	for _, ip := range stats.IPAddresses {
		right = append(right, sysLine{"Network", ip})
	}
	if stats.HotspotPassword != "" {
		right = append(right, sysLine{"Hotspot PW", stats.HotspotPassword})
	}
	return left, right
}

func (sp *StatsPanel) Render(img *image.NRGBA) {
	const rowH, labelW, colW = 16, 84, suiW / 2
	left, right := sp.lines()
	for ci, col := range [][]sysLine{left, right} {
		x := ci * colW
		y := suiContentY + 4
		for _, l := range col {
			if y+rowH > suiContentBot {
				break
			}
			gtext.Draw(img, x+8, y+rowH-4, l.label, widgets.Default.Gray)
			gtext.Draw(img, x+8+labelW, y+rowH-4, gtext.Truncate(l.value, (colW-labelW-16)/7), widgets.Default.White)
			gfx.FillRect(img, x+4, y+rowH-1, colW-12, 1, widgets.Default.DarkGray)
			y += rowH
		}
	}
}

// ── MidiPanel ─────────────────────────────────────────────────────────────────

// MidiPanel shows MIDI routing state and lets the user toggle intercept and
// forward directly from Push hardware buttons. It has two views:
//   - main view: Intercept / Forward toggles (Bot1/Bot2), MONITOR enter (Bot3)
//   - monitor sub-view: live MIDI event log; Bot1-4 toggle the 4 display-filter
//     categories (matching the web UI), Encoder 1 selects the input port.
type MidiPanel struct {
	monitor      bool // sub-view active
	hideSens     bool // hide Active Sensing (default true — matches web)
	hideSysex    bool // hide SysEx          (default true — matches web)
	hideCC       bool // hide CC             (default false)
	hideNote     bool // hide Note On/Off    (default false)
	hideChanPres bool // hide Channel Pressure (default true — aftertouch noise)
}

func newMidiPanel() *MidiPanel {
	return &MidiPanel{hideSens: true, hideSysex: true, hideChanPres: true}
}
func (mp *MidiPanel) Label() string { return "MIDI" }

func (mp *MidiPanel) HandleCC(cc, val uint8) {
	if mp.monitor {
		// Filter toggles fire on press.
		if val != 127 {
			return
		}
		switch cc {
		case CCScreenBot1:
			mp.hideSens = !mp.hideSens
		case CCScreenBot2:
			mp.hideSysex = !mp.hideSysex
		case CCScreenBot3:
			mp.hideCC = !mp.hideCC
		case CCScreenBot4:
			mp.hideNote = !mp.hideNote
		case CCScreenBot5:
			mp.hideChanPres = !mp.hideChanPres
		default:
			return
		}
		go updateBotLEDs(mp)
		return
	}

	if val != 127 {
		return
	}
	switch cc {
	case CCScreenBot1: // INTERCEPT toggle
		mp.toggleIntercept()
	case CCScreenBot2: // FORWARD toggle
		mp.toggleForward()
	case CCScreenBot3: // enter MONITOR sub-view
		mp.monitor = true
		go updateBotLEDs(mp)
	}
}

// handleTabReenter exits the monitor sub-view when the MIDI tab is pressed again.
func (mp *MidiPanel) handleTabReenter() {
	if mp.monitor {
		mp.monitor = false
		go updateBotLEDs(mp)
	}
}

// midiInterceptEnabled reads the current intercept state from shm.
func midiInterceptEnabled() bool {
	data := ensureMidiFilt()
	return data != nil && data[4] == 1
}

func (mp *MidiPanel) toggleIntercept() {
	data := ensureMidiFilt()
	if data == nil {
		return
	}
	if data[4] != 1 {
		data[4] = 1
	} else {
		data[4] = 0
	}
	go updateBotLEDs(mp)
}

func (mp *MidiPanel) toggleForward() {
	midiForwardMu.Lock()
	midiForwardEnabled = !midiForwardEnabled
	midiForwardMu.Unlock()
	go updateBotLEDs(mp)
}

func (mp *MidiPanel) SoftBotStrip() ([8]widgets.SoftButton, string) {
	if mp.monitor {
		return [8]widgets.SoftButton{{Label: "SENS"}, {Label: "SYSEX"}, {Label: "CC"}, {Label: "NOTE"}, {Label: "CHPRES"}}, ""
	}
	interceptOn := midiInterceptEnabled()
	midiForwardMu.RLock()
	forwardOn := midiForwardEnabled
	midiForwardMu.RUnlock()

	stateButton := func(onLabel, offLabel string, on bool) widgets.SoftButton {
		if on {
			return widgets.SoftButton{Label: onLabel, State: widgets.SoftOn}
		}
		return widgets.SoftButton{Label: offLabel, State: widgets.SoftOff}
	}
	return [8]widgets.SoftButton{
		stateButton("INTRCPT ON", "INTRCPT OFF", interceptOn),
		stateButton("FWRD ON", "FWRD OFF", forwardOn),
		{Label: "MONITOR"},
		{},
	}, ""
}

// BotLEDColors:
//   - main view: Bot1/Bot2 green(11) if intercept/forward on, red(1) if off;
//     Bot3 white to show MONITOR is actionable.
//   - monitor view: each button green(11) if that filter category is shown,
//     red(1) if hidden, including Bot5 (CHPRES).
func (mp *MidiPanel) BotLEDColors() [8]uint8 {
	const green = uint8(11)
	const red = uint8(1)
	shownLED := func(hidden bool) uint8 {
		if hidden {
			return red
		}
		return green
	}
	if mp.monitor {
		return [8]uint8{
			shownLED(mp.hideSens),
			shownLED(mp.hideSysex),
			shownLED(mp.hideCC),
			shownLED(mp.hideNote),
			shownLED(mp.hideChanPres),
		}
	}
	interceptOn := midiInterceptEnabled()
	midiForwardMu.RLock()
	forwardOn := midiForwardEnabled
	midiForwardMu.RUnlock()

	var colors [8]uint8
	if interceptOn {
		colors[0] = green
	} else {
		colors[0] = red
	}
	if forwardOn {
		colors[1] = green
	} else {
		colors[1] = red
	}
	colors[2] = suiBotWhite // MONITOR
	return colors
}

// midiEventHidden reports whether ev should be dropped given the active filters.
// Classification matches the web UI (by decoded-string prefix).
func (mp *MidiPanel) midiEventHidden(dec string) bool {
	switch {
	case mp.hideSens && dec == "Active Sensing":
		return true
	case mp.hideSysex && strings.HasPrefix(dec, "SysEx"):
		return true
	case mp.hideCC && strings.HasPrefix(dec, "CC "):
		return true
	case mp.hideNote && (strings.HasPrefix(dec, "Note On") || strings.HasPrefix(dec, "Note Off")):
		return true
	case mp.hideChanPres && strings.HasPrefix(dec, "Chan Pres"):
		return true
	}
	return false
}

func (mp *MidiPanel) renderMonitor(img *image.NRGBA) {
	// Snapshot recent events newest-first (same ring walk as handleMidiEvents).
	const maxRows = 10
	midiRingMu.RLock()
	writeIdx := midiWriteIdx
	total := midiTotal
	available := int(total)
	if available > midiRingSize {
		available = midiRingSize
	}
	events := make([]midiEventJSON, 0, available)
	for i := 0; i < available; i++ {
		slot := (uint32(int(writeIdx)-1-i) + midiRingSize*4) % midiRingSize
		events = append(events, midiRing[slot])
	}
	midiRingMu.RUnlock()

	y := suiContentY + 12
	const rowPitch = 12
	shown := 0
	for _, ev := range events {
		if shown >= maxRows {
			break
		}
		if mp.midiEventHidden(ev.Decoded) {
			continue
		}
		hex := make([]string, 0, len(ev.Data))
		for _, b := range ev.Data {
			hex = append(hex, fmt.Sprintf("%02X", b&0xFF))
		}
		line := fmt.Sprintf("%-5s %-48s %s", ev.Dir, truncate(ev.Decoded, 48), strings.Join(hex, " "))
		drawText(img, 8, y, truncate(line, 135), suiWhite)
		y += rowPitch
		shown++
	}
	if shown == 0 {
		drawText(img, 8, y, "(no events)", suiGray)
	}
}

func (mp *MidiPanel) Render(img *image.NRGBA) {
	if mp.monitor {
		mp.renderMonitor(img)
		return
	}
	interceptOn := midiInterceptEnabled()
	midiForwardMu.RLock()
	forwardOn := midiForwardEnabled
	midiForwardMu.RUnlock()

	stateRow := func(label string, on bool) widgets.KVRow {
		val, col := "OFF", widgets.Default.OffColor
		if on {
			val, col = "ON", widgets.Default.OnColor
		}
		return widgets.KVRow{Label: label, Value: val, ValueCol: col}
	}
	rows := []widgets.KVRow{
		stateRow("Intercept", interceptOn),
		stateRow("Forward", forwardOn),
	}
	widgets.DrawKVRows(img, widgets.Default, suiContentY+10, suiW, 28, 120, suiContentBot, rows)
}

// ── BrowserPanel ────────────────────────────────────────────────────────────
//
// Preset browser (loads go through the PushHack Remote Script). Browse/search/filter are served from
// the filesystem-scanned index (presets.go) — no Live access. LOAD sends the
// preset name+category to the PushHack Remote Script (live_bridge.go),
// which instantiates it onto Live's selected track.

// browserFilter is one entry in the Bot3 (FILTER) cycle.
type browserFilter struct {
	Label      string
	Cat        PresetCategory
	Fav        bool
	TypeFilter string // "preset", "sample", "" = all
	RackOnly   bool   // .adg racks only within the category
}

// filterCycle is the order Bot3 (FILTER) cycles through. Rack-only entries follow
// their category so the user can land directly on Instrument/Audio/MIDI racks.
var filterCycle = []browserFilter{
	{"All", "", false, "", false},
	{"Instruments", CatInstruments, false, "preset", false},
	{"Instrument Racks", CatInstruments, false, "preset", true},
	{"Audio FX", CatAudioFX, false, "preset", false},
	{"Audio FX Racks", CatAudioFX, false, "preset", true},
	{"MIDI FX", CatMidiFX, false, "preset", false},
	{"MIDI FX Racks", CatMidiFX, false, "preset", true},
	{"Drums", CatDrums, false, "preset", false},
	{"Samples", "", false, "sample", false},
	{"Favourites", "", true, "", false},
}

// kbKeys is the on-screen keyboard grid (10 columns). basicfont is ASCII-only,
// so special keys use short words rather than glyphs.
var kbKeys = buildKbKeys()

const kbCols = 10

func buildKbKeys() []string {
	var k []string
	for c := 'A'; c <= 'Z'; c++ {
		k = append(k, string(c))
	}
	for c := '0'; c <= '9'; c++ {
		k = append(k, string(c))
	}
	return append(k, "SP", "DEL", "OK")
}

type BrowserPanel struct {
	mu         sync.Mutex
	entries    []PresetEntry
	cursor     int
	scroll     int
	filterIdx  int
	search     bool   // keyboard view active
	query      string // current search text
	kbCursor   int
	status     string
	statusTime time.Time
}

func newBrowserPanel() *BrowserPanel {
	bp := &BrowserPanel{}
	bp.reload()
	return bp
}

func (bp *BrowserPanel) Label() string { return "BROWSER" }

// reload re-queries the index into entries (call under bp.mu held).
func (bp *BrowserPanel) reload() {
	fc := filterCycle[bp.filterIdx]
	bp.entries = QueryPresets(PresetFilter{
		Category:   fc.Cat,
		Q:          bp.query,
		FavOnly:    fc.Fav,
		TypeFilter: fc.TypeFilter,
		RackOnly:   fc.RackOnly,
	})
	if bp.cursor >= len(bp.entries) {
		bp.cursor = 0
	}
	bp.scroll = 0
}

func (bp *BrowserPanel) setStatus(msg string) {
	bp.status = msg
	bp.statusTime = time.Now()
}

func (bp *BrowserPanel) HandleCC(cc, val uint8) {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	// FILTER/REFRESH are momentary in list mode: lit green while held, back to
	// white on release. The generic LED toggle is suppressed for these buttons
	// while the Shadow UI is active (see midi.go), so we drive them directly.
	if !bp.search && (cc == CCScreenBot3 || cc == CCScreenBot4) {
		if val == 127 {
			sendSeqCC(0, cc, int32(suiBotGreen)) //nolint:errcheck
		} else if val == 0 {
			sendSeqCC(0, cc, int32(suiBotWhite)) //nolint:errcheck
		}
	}
	if val != 127 {
		return
	}
	if bp.search {
		bp.handleKeyboardCC(cc)
		return
	}
	switch cc {
	case CCDPadDown:
		bp.moveCursor(1)
	case CCDPadUp:
		bp.moveCursor(-1)
	case CCJogPress, CCDPadCenter, CCDPadRight:
		bp.loadCursor()
	case CCJogClickLeft, CCDPadLeft:
		if bp.query != "" {
			bp.query = ""
			bp.reload()
			bp.setStatus("Search cleared")
		}
	case CCScreenBot1: // LOAD
		bp.loadCursor()
	case CCScreenBot2: // SEARCH
		bp.search = true
		bp.kbCursor = 0
		go updateBotLEDs(bp)
	case CCScreenBot3: // FILTER
		bp.filterIdx = (bp.filterIdx + 1) % len(filterCycle)
		bp.reload()
	case CCScreenBot4: // REFRESH
		bp.setStatus("Refreshing…")
		go func() {
			RefreshPresets()
			bp.mu.Lock()
			bp.reload()
			bp.setStatus(fmt.Sprintf("Refreshed: %d presets", presetCount()))
			bp.mu.Unlock()
		}()
	}
}

func (bp *BrowserPanel) handleKeyboardCC(cc uint8) {
	switch cc {
	case CCDPadDown:
		bp.kbMove(kbCols)
	case CCDPadUp:
		bp.kbMove(-kbCols)
	case CCDPadRight:
		bp.kbMove(1)
	case CCDPadLeft:
		bp.kbMove(-1)
	case CCJogPress, CCDPadCenter:
		bp.kbActivate()
	case CCScreenBot2: // SEARCH again = done
		bp.search = false
		go updateBotLEDs(bp)
	}
}

func (bp *BrowserPanel) kbMove(delta int) {
	n := len(kbKeys)
	bp.kbCursor = (bp.kbCursor + delta + n) % n
}

func (bp *BrowserPanel) kbActivate() {
	if bp.kbCursor >= len(kbKeys) {
		return
	}
	switch key := kbKeys[bp.kbCursor]; key {
	case "OK":
		bp.search = false
		go updateBotLEDs(bp)
	case "DEL":
		if bp.query != "" {
			bp.query = bp.query[:len(bp.query)-1]
			bp.reload()
		}
	case "SP":
		bp.query += " "
		bp.reload()
	default:
		bp.query += key
		bp.reload()
	}
}

func (bp *BrowserPanel) handleJog(val uint8) {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	if bp.search {
		switch val {
		case 127:
			bp.kbMove(-1)
		case 1:
			bp.kbMove(1)
		}
		return
	}
	switch val {
	case 127:
		bp.moveCursor(-1)
	case 1:
		bp.moveCursor(1)
	}
}

func (bp *BrowserPanel) moveCursor(delta int) {
	if len(bp.entries) == 0 {
		return
	}
	bp.cursor += delta
	if bp.cursor < 0 {
		bp.cursor = 0
	}
	if bp.cursor >= len(bp.entries) {
		bp.cursor = len(bp.entries) - 1
	}
	const visRows = (suiContentBot - suiContentY - 13) / fileRowH
	if bp.cursor < bp.scroll {
		bp.scroll = bp.cursor
	}
	if bp.cursor >= bp.scroll+visRows {
		bp.scroll = bp.cursor - visRows + 1
	}
}

// loadCursor sends the cursor entry to Live (async; call under bp.mu held).
func (bp *BrowserPanel) loadCursor() {
	if bp.cursor >= len(bp.entries) {
		return
	}
	e := bp.entries[bp.cursor]
	bp.setStatus("Loading: " + e.Name)
	go func() {
		var err error
		if e.EntryType == "sample" {
			err = liveSampleLoad(e.Name)
		} else {
			err = liveLoad(e.Name, e.Category)
		}
		bp.mu.Lock()
		if err != nil {
			bp.setStatus("Load failed: " + err.Error())
			bp.mu.Unlock()
			return
		}
		// The socket OK is only an enqueue ack — Live loads asynchronously.
		bp.setStatus("Sent: " + e.Name)
		bp.mu.Unlock()
		// Auto-exit the Shadow UI so the user can play the loaded device.
		time.Sleep(500 * time.Millisecond)
		shadowUIExitAfterLoad(e.Name)
	}()
}

func (bp *BrowserPanel) filterLabel() string {
	return filterCycle[bp.filterIdx].Label
}

func (bp *BrowserPanel) SoftBotStrip() ([8]widgets.SoftButton, string) {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	if bp.search {
		return [8]widgets.SoftButton{{}, {Label: "DONE"}, {}, {}}, "L/R move - CTR pick"
	}
	hint := fmt.Sprintf("%s - %d", bp.filterLabel(), len(bp.entries))
	return [8]widgets.SoftButton{{Label: "LOAD"}, {Label: "SEARCH"}, {Label: "FILTER"}, {Label: "REFRESH"}}, hint
}

func (bp *BrowserPanel) BotLEDColors() [8]uint8 {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	if bp.search {
		// Keyboard mode: only DONE (Bot2) lit, green.
		return [8]uint8{0, suiBotGreen, 0, 0}
	}
	return [8]uint8{suiBotWhite, suiBotWhite, suiBotWhite, suiBotWhite}
}

// iconNameForPreset maps a preset/sample to a Push Browser PNG (under suiIconBase).
func iconNameForPreset(e PresetEntry) string {
	if e.EntryType == "sample" {
		return "Audio.png"
	}
	switch e.Category {
	case CatDrums:
		return "Browser_DrumRack.png"
	case CatAudioFX:
		if e.IsRack {
			return "Browser_AudioEffectRack.png"
		}
		return "Browser_AudioEffectPreset.png"
	case CatMidiFX:
		if e.IsRack {
			return "Browser_MidiEffectRack.png"
		}
		return "Browser_MidiEffectPreset.png"
	case CatInstruments:
		if e.IsRack {
			return "Browser_InstrumentRack.png"
		}
		return "Browser_InstrumentPreset.png"
	}
	return "PresetDevice.png"
}

func (bp *BrowserPanel) Render(img *image.NRGBA) {
	bp.mu.Lock()
	search := bp.search
	query := bp.query
	entries := bp.entries
	cursor := bp.cursor
	scroll := bp.scroll
	kbCursor := bp.kbCursor
	filterLabel := bp.filterLabel()
	statusText := ""
	if bp.status != "" && time.Since(bp.statusTime) < 3*time.Second {
		statusText = bp.status
	} else if bp.status != "" {
		bp.status = ""
	}
	bp.mu.Unlock()

	if search {
		bp.renderKeyboard(img, query, len(entries), kbCursor)
		return
	}

	crumbText := fmt.Sprintf("[%s]  %d items", filterLabel, len(entries))
	if query != "" {
		crumbText = fmt.Sprintf("[%s]  q=\"%s\"  %d", filterLabel, query, len(entries))
	}

	rows := make([]widgets.ListRow, len(entries))
	for i, e := range entries {
		rows[i] = widgets.ListRow{
			Icon:    loadSuiIcon(iconNameForPreset(e)),
			Text:    gtext.Truncate(e.Name, 108),
			Bg:      widgets.Default.Black,
			TextCol: widgets.Default.White,
		}
	}
	emptyText := ""
	if len(entries) == 0 {
		emptyText = "(no items - press REFRESH)"
	}
	widgets.RenderList(img, widgets.Default, widgets.ListView{
		Rows:       rows,
		Cursor:     cursor,
		Scroll:     scroll,
		Breadcrumb: crumbText,
		Status:     statusText,
		EmptyText:  emptyText,
	}, suiContentY, suiW, fileRowH, suiContentBot)
}

func (bp *BrowserPanel) renderKeyboard(img *image.NRGBA, query string, matches, kbCursor int) {
	// Header: query + match count
	const headH = 16
	y0 := suiContentY
	fillRect(img, 0, y0, suiW, headH, color.NRGBA{20, 20, 20, 255})
	drawText(img, 4, y0+headH-3, truncate(fmt.Sprintf("Search: %s_   (%d)", query, matches), 130), suiWhite)

	// Key grid
	gridY := y0 + headH + 2
	rows := (len(kbKeys) + kbCols - 1) / kbCols
	cellW := suiW / kbCols
	cellH := (suiContentBot - gridY) / rows
	for i, key := range kbKeys {
		r := i / kbCols
		c := i % kbCols
		x := c * cellW
		y := gridY + r*cellH
		bg := suiDarkGray
		col := suiWhite
		if i == kbCursor {
			bg = suiSelect
		}
		fillRect(img, x+1, y+1, cellW-2, cellH-2, bg)
		lx := x + (cellW-textWidth(key))/2
		drawText(img, lx, y+(cellH+10)/2, key, col)
	}
}
