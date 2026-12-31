// intercept.go -- the one place that switches the MIDI intercept (midiflt
// byte 4) on and off.
//
// Rule: intercept never on while Push 3 is in firmware User mode. Turning it
// on there wedged the device on hardware (2026-12-23): every control stuck on
// the User Port, only a power cycle helped. User mode already routes every
// control away from the Live Port. See docs/push3-internals.md, "User Mode".
//
// Owner can still ask for it in User mode. Gate remembers, and switches it on
// when Push goes back to Live mode. Without that, an app that keeps the
// surface through the switch leaks its presses to Live.
package main

import (
	"bytes"
	"sync"
	"time"
)

type interceptGate struct {
	mu       sync.Mutex
	data     func() []byte // the midiflt map, nil if not there
	want     bool          // the owner asked for it; the byte can be off (User mode)
	userMode bool
	switched time.Time // last MODE_SWITCH seen
}

var intercept = &interceptGate{data: ensureMidiFilt}

// set switches the intercept, or remembers the wish while in User mode.
func (g *interceptGate) set(on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.want = on
	g.apply()
}

// wanted: someone holds the buttons, even if User mode keeps the byte off.
// The byte counts too: it survives a push-manager restart, want does not.
func (g *interceptGate) wanted() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.wantedLocked()
}

func (g *interceptGate) wantedLocked() bool {
	d := g.data()
	return g.want || d != nil && d[4] != 0
}

// apply writes the byte. g.mu held.
func (g *interceptGate) apply() {
	d := g.data()
	if d == nil {
		return
	}
	if g.want && !g.userMode {
		d[4] = 1
	} else {
		d[4] = 0
	}
}

// modeSwitch: Push 3 said it changed mode. Into User mode: off at once. Back
// to Live mode: on again after liveSettle, so Push3 reads the User button's
// release first, as settleLive does for Shift and Help.
func (g *interceptGate) modeSwitch(user bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.switched = time.Now()
	if user {
		g.want = g.wantedLocked()
		g.userMode = true
		g.apply()
		return
	}
	g.userMode = false
	if g.want {
		time.AfterFunc(liveSettle, g.resume)
	}
}

// resume applies the wish as it is now: owner or mode can have changed.
func (g *interceptGate) resume() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.apply()
}

// userLEDQuiet: how long after a mode switch CC 59 is left alone.
const userLEDQuiet = time.Second

// userLEDBusy: do not write the User button's LED (CC 59) now. The same CC is
// the firmware's mode button, so stay away from it in User mode and right
// after a switch. Otherwise it is cleared like every other LED, and an app
// can use it.
func (g *interceptGate) userLEDBusy() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.userMode || time.Since(g.switched) < userLEDQuiet
}

// skipLED: a clear must not touch this button now.
func skipLED(cc uint8) bool { return cc == CCUserMode && intercept.userLEDBusy() }

var modeSwitchPrefix = []byte{0xF0, 0x00, 0x21, 0x1D, 0x01, 0x01, 0x0A}

// parseModeSwitch reads the MODE_SWITCH SysEx (0x0A) Push 3 sends when its
// mode changes, by the User button or by a hack's own SysEx.
func parseModeSwitch(p []byte) (user, ok bool) {
	if len(p) != 9 || !bytes.Equal(p[:7], modeSwitchPrefix) || p[7] > 1 || p[8] != 0xF7 {
		return false, false
	}
	return p[7] == 1, true
}
