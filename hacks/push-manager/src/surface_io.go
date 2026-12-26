// surface_io.go -- Push Hack Home on the device: the gesture, the real
// surfaceIO, the input queue and the HTTP API. The state machine itself is
// surface.go; the screen is home.go.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/alsaseq"
)

// surface is push-manager's one owner of Push's surface (surface.go).
var surface = newSurface(&deviceIO{}, homeEntries, setStarPref)

func init() { surface.setDevView = setDeviceViewPref } // Home's DEVICE button

// ---- the gesture ----------------------------------------------------------------

// helpGesture recognises Shift + Help and Shift + Help, Help: hold Shift,
// tap Help once or twice, let go of Shift. It fires on Shift's release, so
// Live (which sees the presses while it owns the surface) has seen Shift go
// up again and is never left thinking Shift is held. Any other button
// pressed with Shift spoils it: Shift + something else is that something's
// own shortcut (Live's, or Home's Shift + STAR).
//
// Help alone (no Shift) is the third gesture: helpAlone, on Help's release.
// Home and apps take it as "back to Live"; in Live it stays Live's Help.
// Held helpHold, it is Shift + Help instead (Home), at once, and its
// release is nothing. Shift going down, or another button pressed while
// Help is held, spoils both.
//
// The MIDI reader feeds cc; hold comes from a timer: mu keeps them apart.
type helpGesture struct {
	mu             sync.Mutex
	shift, spoiled bool
	taps           int
	alone          bool // Help is down and was pressed without Shift
	gen            int  // counts those presses, so a timer knows its own
}

const (
	helpAlone = -1 // cc: Help pressed and let go without Shift
	helpDown  = -2 // cc: Help pressed without Shift; time it (hold)
)

// helpHold is how long Help is held to open Home.
const helpHold = 500 * time.Millisecond

// hold is the timer of the press counted gen: true, once, if Help is still
// down from that press and nothing spoiled it. Its release then fires nothing.
func (g *helpGesture) hold(gen int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.alone || g.gen != gen {
		return false
	}
	g.alone = false
	return true
}

// cc feeds one CC message and returns the taps when the gesture fires,
// helpAlone for Help alone, helpDown when Help goes down alone, 0 when
// nothing fires.
func (g *helpGesture) cc(cc, val uint8) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case cc == CCShift && val > 0:
		g.shift, g.taps, g.spoiled, g.alone = true, 0, false, false
	case cc == CCShift:
		fire := 0
		if g.shift && g.taps > 0 && !g.spoiled {
			fire = g.taps
		}
		g.shift, g.taps = false, 0
		return fire
	case !g.shift && cc == CCHelp && val > 0:
		g.alone = true
		g.gen++
		return helpDown
	case !g.shift && cc == CCHelp:
		fire := 0
		if g.alone {
			fire = helpAlone
		}
		g.alone = false
		return fire
	case !g.shift && val > 0 && isTogglableCC(cc): // Help + something: not ours
		g.alone = false
	case !g.shift || val == 0:
	case cc == CCHelp:
		g.taps++
	case isTogglableCC(cc): // a button, not an encoder turning
		g.spoiled = true
	}
	return 0
}

// ---- input --------------------------------------------------------------------------

var (
	gesture  helpGesture
	surfaceQ = make(chan func(), 256)
)

// surfaceInputCC is every CC from Push's hardware, from the MIDI reader.
// It reports whether Home took the message, so nothing else acts on it.
func surfaceInputCC(cc, val uint8) bool {
	if directDisplayOn() { // another app owns screen and buttons (display.go)
		return false
	}
	if cc == CCShift { // Home's Shift + STAR needs Shift's real state, whoever had the press
		down := val > 0
		queueSurface(func() { surface.SetShift(down) })
	}
	if standInButtons[cc] && surface.AutoOwns() {
		if val > 0 {
			queueSurface(func() { surface.ViewButton(cc) })
		}
		return true // its release too: Live never saw the press
	}
	if val > 0 && (cc == CCDeviceView || cc == CCMixerView || cc == CCClipView || cc == CCSessionView) {
		if data := ensureMidiFilt(); data != nil && data[4] == 0 {
			devView.pressed(cc) // Live has the buttons: Push switches its view
		}
	}
	switch taps := gesture.cc(cc, val); {
	case taps > 0:
		queueSurface(func() { surface.Gesture(taps) })
		return true
	case taps == helpAlone:
		if o, _ := surface.Owner(); o == ownHome || o == ownApp {
			queueSurface(surface.HelpAlone)
			return true
		}
	case taps == helpDown:
		// Intercept off: Live has the buttons and saw this press too.
		data := ensureMidiFilt()
		liveSaw := data != nil && data[4] == 0
		gesture.mu.Lock()
		gen := gesture.gen
		gesture.mu.Unlock()
		time.AfterFunc(helpHold, func() {
			if gesture.hold(gen) {
				queueSurface(func() { surface.LongHelp(liveSaw) })
			}
		})
	}
	if o, _ := surface.Owner(); o == ownHome {
		queueSurface(func() { surface.HomeCC(cc, val) })
		return true
	}
	return false
}

// surfaceInputPad is a pad from Push's hardware.
func surfaceInputPad(note, vel uint8) bool {
	if directDisplayOn() {
		return false
	}
	if o, _ := surface.Owner(); o != ownHome {
		return false
	}
	queueSurface(func() { surface.HomePad(note, vel) })
	return true
}

// queueSurface hands work to the one goroutine that runs the surface, so
// presses act in order and the MIDI reader never waits on the screen or
// the LEDs.
func queueSurface(f func()) {
	select {
	case surfaceQ <- f:
	default:
		log.Printf("surface: input queue full, a press was dropped")
	}
}

func runSurface() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case f := <-surfaceQ:
			f()
		case <-tick.C:
			surface.Tick()
		}
	}
}

// ---- the device -------------------------------------------------------------------

// deviceIO is surfaceIO on Push: the intercept (midiflt), the display shm,
// the LEDs, the Shadow UI and push-catalog.
type deviceIO struct {
	mu       sync.Mutex
	pads     map[uint8]uint8 // what Home last lit, so a redraw sends only changes
	ccs      map[uint8]uint8
	padsLive bool // the owner leaves the pads to Live: they show Live's lights
}

// modeSwitchRaceMargin covers the race between two independent consumers
// of the same MODE_SWITCH broadcast: push-manager's own MIDI listener
// (which sets pushInUserMode, midi.go) and whichever app's SurfaceOpen
// call lands here, through its own, separately-timed detection of the
// same event. Nothing orders the two, so a request arriving within this
// margin of the last broadcast gets one short wait and a second look at
// pushInUserMode before trusting it -- cheap, and only taken on the rare
// request that's unlucky enough to race it.
const modeSwitchRaceMargin = 50 * time.Millisecond

// intercept turns the MIDI neutering on or off -- except turning it on
// while Push3 is in firmware User mode (pushInUserMode, midi.go), which is
// skipped entirely: found 2026-12-23 to reliably wedge the device, and
// it's redundant there anyway, since hardware has already rerouted every
// control away from the Live Port. See lastModeSwitchNs's comment.
func (d *deviceIO) intercept(on bool, pass []int) {
	if on {
		if last := lastModeSwitchNs.Load(); last != 0 && time.Since(time.Unix(0, last)) < modeSwitchRaceMargin {
			time.Sleep(modeSwitchRaceMargin)
		}
		if pushInUserMode.Load() {
			return
		}
	}
	data := ensureMidiFilt()
	if data == nil {
		return
	}
	setMidiFiltPass(data, pass)
	if on {
		setMidiPass(pass) // the pads and CCs above 87 (midipass.go), before the intercept goes on
	} else {
		setMidiPass(nil)
	}
	data[4] = map[bool]byte{true: 1, false: 0}[on]
}

func takeDisplay() {
	if shmGetMode() != ModeTakeover {
		if err := shmWritePixels(make([]byte, dispFrameB*2)); err != nil {
			log.Printf("surface: clear the screen: %v", err)
		}
		if err := shmSetMode(ModeTakeover); err != nil {
			log.Printf("surface: take the screen: %v", err)
		}
	}
}

func (d *deviceIO) forget() {
	d.mu.Lock()
	d.pads, d.ccs = nil, nil
	d.mu.Unlock()
}

// liveSettle is how long push-manager waits, after the gesture that takes
// the buttons from Live, before switching the intercept on.
const liveSettle = 120 * time.Millisecond

// settleLive runs before the intercept goes on while Live has the buttons.
// The gesture fires on Shift's release, and push-manager reads that
// release in the same moment Push3 does -- then switches the intercept on
// in microseconds, often before Push3 has taken the release, which the hook
// then swallows. Live keeps believing Shift is held, and Play arrives as
// Shift + Play: the button lights, nothing runs (seen on device in Riffs,
// 2026-10-17; Stacks hit the same before Home). So: tell Push3 Shift and
// Help are up, through its own input, and give it time to read them.
//
// (A similar-looking race with the User Mode button was suspected and
// tried here first -- delaying this function didn't fix the wedge it
// caused; see intercept's comment and lastModeSwitchNs for the actual
// cause and fix, which isn't timing-related at all.)
func settleLive() {
	if data := ensureMidiFilt(); data == nil || data[4] != 0 {
		return // the intercept is on already: Live sees no buttons anyway
	}
	if p, ok := alsaseq.FindByName(appInputPortName, alsaseq.CapWrite); ok {
		midiOutMu.Lock()
		c := midiOut
		midiOutMu.Unlock()
		if c != nil {
			c.SendCC(p.Addr, 0, CCHelp, 0)  //nolint:errcheck
			c.SendCC(p.Addr, 0, CCShift, 0) //nolint:errcheck
		}
	}
	time.Sleep(liveSettle)
}

func (d *deviceIO) take(pass []int) {
	settleLive()
	d.intercept(true, pass)
	d.forget()
	// The owner paints its own; Help stays lit. What the session leaves to
	// Live (its pass list, the pads) keeps Live's lights: Live does not
	// paint them again until they change.
	pads, ccs := passKeeps(pass)
	if pads || len(ccs) > 0 {
		clearLEDsBut(CCHelp, ccs, pads)
	} else {
		clearAllLEDs(CCHelp)
	}
	d.padsLive = pads
	takeDisplay()
}

// setPass: a new owner's pass list. Pads that go to Live after Home drew
// them show Home's lights until Live paints them again.
func (d *deviceIO) setPass(pass []int) {
	pads, _ := passKeeps(pass)
	d.intercept(true, pass)
	if pads && !d.padsLive {
		go repaintLivePads()
	}
	d.padsLive = pads
}

// screenOnly gives the pads and buttons to Live, the screen stays the
// app's. Every LED goes dark first, as release does: Push3's repaint (a
// Shift and a pad-mode toggle, led_restore.go) sends only what changed in
// its own view, so a pad dark in both Session and Note kept the app's
// colour. Seen on device in Stacks' listening mode with a chromatic pad
// layout: "multi-colored pads". The clear marks them cleared, so the
// repaint runs when the intercept goes off.
func (d *deviceIO) screenOnly() {
	d.padsLive = false
	d.forget()
	clearAllLEDs(0)
	d.intercept(false, nil)
}

// release gives the surface back to Live. Every LED goes dark first, as
// the Shadow UI's exit does: Push3 repaints only the LEDs it holds on (a
// Shift and a pad-mode toggle, led_restore.go), so whatever Home or an app
// lit that Live holds off stayed lit -- top and bottom buttons, arrows,
// pads (reported: "when exiting the Home, most of the time all the LEDs
// are still lit"). The clear also marks them cleared, so the repaint runs.
//
// The repaint is asked for here, always, and not left to watchInterceptOff:
// that polls every 100 ms and sees no change in two cases, and Live's LEDs
// then stayed dark until each was next changed. From screen-only the
// intercept is off already. And an app can hold the surface for less than
// one poll: a device loaded from Push's browser while an app stood in for
// the device view makes Push light Device View a moment before Live reports
// the new device, so the app opens on the old selection and closes again
// at once (seen on a Push with Pung: every pad dark after the load, each
// lighting again only once played). restorePushLEDs runs once however
// often it is asked (ledsCleared), so the poller's call is harmless.
func (d *deviceIO) release() {
	d.padsLive = false
	d.forget()
	clearAllLEDs(0)
	releaseSurface() // release.go
	go func() {
		time.Sleep(ledRestoreDelay)
		restorePushLEDs()
	}()
}

// closeLiveHelp taps Help into Live's own input, after Live has read the
// user's release. Runs before release and take, while Live still has the
// buttons, so its tap gets through and never meets the repaint's Shift
// (Shift + Help is another thing in Live). held: the user still holds Help
// (a long press), so Live is told it is up first, or the tap is a second
// press of a button Live thinks is down.
func (d *deviceIO) closeLiveHelp(held bool) {
	p, ok := alsaseq.FindByName(appInputPortName, alsaseq.CapWrite)
	if !ok {
		log.Printf("surface: %q not found, Live's help stays open", appInputPortName)
		return
	}
	liveTaps.Lock()
	defer liveTaps.Unlock()
	if held {
		midiOutMu.Lock()
		c := midiOut
		midiOutMu.Unlock()
		if c != nil {
			c.SendCC(p.Addr, 0, CCHelp, 0) //nolint:errcheck
		}
	}
	time.Sleep(liveSettle)
	tapAppButton(p.Addr, CCHelp)
	log.Printf("surface: closed Live's help (Live had the buttons and saw Help too)")
}

// homeCover draws Home's frame and takes the screen, nothing else: the
// buttons and LEDs come with take and homeShow. takeDisplay then sees the
// screen taken already and does not clear it to black.
func (d *deviceIO) homeCover(v homeView) {
	if err := shmWritePixels(imageToBGR565(renderHome(v))); err != nil {
		log.Printf("surface: draw Home: %v", err)
	}
	if err := shmSetMode(ModeTakeover); err != nil {
		log.Printf("surface: take the screen: %v", err)
	}
}

func (d *deviceIO) homeShow(v homeView) {
	if err := shmWritePixels(imageToBGR565(renderHome(v))); err != nil {
		log.Printf("surface: draw Home: %v", err)
	}
	takeDisplay()
	pads, ccs := homeLEDs(v)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pads == nil {
		d.pads, d.ccs = map[uint8]uint8{}, map[uint8]uint8{}
	}
	for n, c := range pads {
		if old, ok := d.pads[n]; !ok || old != c {
			sendSeqNote(0, n, c) //nolint:errcheck
			d.pads[n] = c
		}
	}
	for cc, c := range ccs {
		if old, ok := d.ccs[cc]; !ok || old != c {
			sendSeqCC(0, cc, int32(c)) //nolint:errcheck
			d.ccs[cc] = c
		}
	}
}

func (d *deviceIO) homeHide() { d.forget() }

func (d *deviceIO) openTool(id string) {
	settleLive()
	d.intercept(true, nil)
	d.forget()
	if !shadowUIIsActive() {
		clearAllLEDs(CCSettings)
		shadowUIStart()
	}
	shadowUISwitchTo(id)
}

func (d *deviceIO) closeTool() {
	if shadowUIIsActive() {
		shadowUIStop()
	}
}

// releaseHeld: the Shadow UI stops; then, if the intercept is on or the
// screen is not Push3's, all goes back to Live as in release. With nothing
// held a power press in Live changes nothing, LEDs included.
func (d *deviceIO) releaseHeld() {
	d.closeTool()
	data := ensureMidiFilt()
	if (data != nil && data[4] != 0) || shmGetMode() != ModePassthrough {
		d.release()
	}
}

// startApp asks push-catalog to start a stopped app: enable restarts its
// service (and switches its boot start back on).
func (d *deviceIO) startApp(id string) {
	go func() {
		c := http.Client{Timeout: 30 * time.Second}
		resp, err := c.Post(fmt.Sprintf("%s/api/enable?id=%s", catalogAPIBase, id), "application/json", nil)
		if err != nil {
			log.Printf("surface: start %s: %v", id, err)
			return
		}
		resp.Body.Close()
		log.Printf("surface: asked push-catalog to start %s", id)
	}()
}

// liveOwns: Live has the screen and the buttons. Not the Shadow UI, not an
// old hack through /api/display/mode or /api/midi/filter, not direct display.
func (d *deviceIO) liveOwns() bool {
	data := ensureMidiFilt()
	return data != nil && data[4] == 0 && shmGetMode() == 0 && !shadowUIIsActive() && !directDisplayOn()
}

// tapLive presses a button in Live once the surface is back: the press the
// user meant for Push (Mixer, Clip) while an app stood in for its device
// view. After the release's own settling, and never inside the LED
// repaint's taps (liveTaps).
func (d *deviceIO) tapLive(cc uint8) {
	go func() {
		time.Sleep(liveSettle)
		p, ok := alsaseq.FindByName(appInputPortName, alsaseq.CapWrite)
		if !ok {
			log.Printf("surface: %q not found, the view button is lost", appInputPortName)
			return
		}
		liveTaps.Lock()
		defer liveTaps.Unlock()
		tapAppButton(p.Addr, cc)
	}()
}

func (d *deviceIO) now() time.Time { return time.Now() }

// ---- HTTP -------------------------------------------------------------------------------

// appHeader names the app a frame or a surface call comes from.
const appHeader = "X-Push-Hack-App"

func surfaceState() map[string]any {
	o, app := surface.Owner()
	surface.mu.Lock()
	v := surface.view()
	surface.mu.Unlock()
	dv := devView.status()
	for k, v := range surface.DeviceViewState() {
		dv[k] = v
	}
	return map[string]any{"owner": o.String(), "app": app, "last": v.Last, "entries": v.Entries, "device_view": dv}
}

// GET /api/surface
func handleSurface(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, surfaceState())
}

// isApp is whether id is an installed hack that declares `surface`.
func isApp(id string) bool {
	for _, e := range homeEntries() {
		if e.ID == id && e.App {
			return true
		}
	}
	return false
}

// GET /api/surface/session?app=ID&pass_cc=85,86,...
//
// Server-sent events, held open while the app runs: ready, focus
// ({"input": true}), blur, and a comment line every second. The deadline
// on each write ends a session whose app stopped reading.
func handleSurfaceSession(w http.ResponseWriter, r *http.Request) {
	app := r.URL.Query().Get("app")
	if !isApp(app) {
		http.Error(w, fmt.Sprintf("no app %q: an installed, enabled hack with \"surface\" in its hack.json", app), http.StatusNotFound)
		return
	}
	var pass []int
	for _, f := range strings.Split(r.URL.Query().Get("pass_cc"), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil && n >= 0 && n < 128 {
			pass = append(pass, n) // above 87 through midipass (midipass.go)
		}
	}
	if r.URL.Query().Get("pads") == "1" {
		pass = append(pass, passPads) // the pads stay Live's (midipass.go)
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	write := func(s string) error {
		rc.SetWriteDeadline(time.Now().Add(5 * time.Second)) //nolint:errcheck
		if _, err := fmt.Fprint(w, s); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}
	event := func(name string, data any) error {
		b, _ := json.Marshal(data)
		return write("event: " + name + "\ndata: " + string(b) + "\n\n")
	}
	ss := surface.SessionOpen(app, pass)
	defer surface.SessionClosed(ss)
	o, owning := surface.Owner()
	if event("ready", map[string]string{"owner": o.String(), "app": owning}) != nil {
		return
	}
	// An app that restarted (an update, a crash) while it stood in for
	// Push's device view: nothing else changes when it is back (the same
	// selection, the same view), so look again now (devview.go).
	go devView.evaluate()
	ping := time.NewTicker(time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ss.done:
			return
		case ev := <-ss.events:
			data := ev.Data
			if data == nil {
				data = map[string]any{}
			}
			if event(ev.Name, data) != nil {
				return
			}
		case <-ping.C:
			if write(": ping\n\n") != nil {
				return
			}
		}
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(v); err != nil {
		http.Error(w, "bad JSON: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func surfaceReply(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	jsonResponse(w, surfaceState())
}

// POST /api/surface/status {"app", "lines": ["...", "..."]}
func handleSurfaceStatus(w http.ResponseWriter, r *http.Request) {
	var b struct {
		App   string   `json:"app"`
		Lines []string `json:"lines"`
	}
	if !decode(w, r, &b) {
		return
	}
	var lines [2]string
	for i := 0; i < len(b.Lines) && i < 2; i++ {
		lines[i] = asciiOnly(b.Lines[i])
	}
	if err := surface.Status(b.App, lines); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	jsonResponse(w, map[string]bool{"ok": true})
}

// POST /api/surface/input {"app", "input": bool}
func handleSurfaceInput(w http.ResponseWriter, r *http.Request) {
	var b struct {
		App   string `json:"app"`
		Input bool   `json:"input"`
	}
	if decode(w, r, &b) {
		surfaceReply(w, surface.Input(b.App, b.Input))
	}
}

// POST /api/surface/leave {"app", "to": "live"|"home"}
func handleSurfaceLeave(w http.ResponseWriter, r *http.Request) {
	var b struct{ App, To string }
	if decode(w, r, &b) {
		surfaceReply(w, surface.Leave(b.App, b.To))
	}
}

// POST /api/surface/open {"id"}
func handleSurfaceOpen(w http.ResponseWriter, r *http.Request) {
	var b struct{ ID string }
	if decode(w, r, &b) {
		surfaceReply(w, surface.Open(b.ID))
	}
}

// POST /api/surface/star {"id", "star": bool, "super": bool}
func handleSurfaceStar(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ID    string `json:"id"`
		Star  bool   `json:"star"`
		Super bool   `json:"super"`
	}
	if !decode(w, r, &b) {
		return
	}
	setStarPref(b.ID, b.Star, b.Super)
	surface.mu.Lock()
	surface.redraw()
	surface.mu.Unlock()
	jsonResponse(w, surfaceState())
}

// asciiOnly keeps what Push's font can draw.
func asciiOnly(s string) string {
	b := []byte(s)
	out := b[:0]
	for _, c := range b {
		if c >= 32 && c < 127 {
			out = append(out, c)
		}
	}
	return string(out)
}
