package main

import (
	"testing"
	"time"
)

func testGate(t *testing.T) (*interceptGate, []byte) {
	t.Helper()
	d := make([]byte, midiFiltSize)
	return &interceptGate{data: func() []byte { return d }}, d
}

func TestInterceptWaitsForLiveMode(t *testing.T) {
	g, d := testGate(t)
	g.modeSwitch(true)
	g.set(true)
	if d[4] != 0 || !g.wanted() {
		t.Fatalf("in User mode: byte %d wanted %v, want 0 true", d[4], g.wanted())
	}
	g.modeSwitch(false)
	g.resume()
	if d[4] != 1 {
		t.Error("back in Live mode the owner's intercept stayed off: presses leak to Live")
	}
}

func TestInterceptOffOnEnteringUserMode(t *testing.T) {
	g, d := testGate(t)
	g.set(true)
	g.modeSwitch(true)
	if d[4] != 0 {
		t.Error("the intercept stayed on in User mode")
	}
	g.modeSwitch(false)
	g.resume()
	if d[4] != 1 {
		t.Error("the intercept did not come back")
	}
}

func TestInterceptReleasedInUserModeStaysOff(t *testing.T) {
	g, d := testGate(t)
	g.set(true)
	g.modeSwitch(true)
	g.set(false)
	g.modeSwitch(false)
	g.resume()
	if d[4] != 0 || g.wanted() {
		t.Error("the owner left in User mode, but the intercept came back")
	}
}

func TestInterceptResumeAfterQuickToggle(t *testing.T) {
	g, d := testGate(t)
	g.set(true)
	g.modeSwitch(true)
	g.modeSwitch(false)
	g.modeSwitch(true)
	g.resume() // the timer of the first return, late
	if d[4] != 0 {
		t.Error("a late timer switched the intercept on in User mode")
	}
}

// The real timer, not a direct call to resume.
func TestInterceptTimerResumes(t *testing.T) {
	g, d := testGate(t)
	g.modeSwitch(true)
	g.set(true)
	g.modeSwitch(false)
	time.Sleep(liveSettle + 200*time.Millisecond)
	g.mu.Lock()
	defer g.mu.Unlock()
	if d[4] != 1 {
		t.Error("the intercept did not come back by itself")
	}
}

func TestUserLEDBusy(t *testing.T) {
	g, _ := testGate(t)
	if g.userLEDBusy() {
		t.Error("no switch seen: CC 59 is cleared like the others")
	}
	g.modeSwitch(true)
	if !g.userLEDBusy() {
		t.Error("CC 59 written in User mode")
	}
	g.modeSwitch(false)
	if !g.userLEDBusy() {
		t.Error("CC 59 written right after a switch")
	}
	g.switched = time.Now().Add(-2 * userLEDQuiet)
	if g.userLEDBusy() {
		t.Error("CC 59 left alone long after the switch")
	}
}

func TestParseModeSwitch(t *testing.T) {
	msg := func(b ...byte) []byte { return append(append([]byte{}, modeSwitchPrefix...), b...) }
	if u, ok := parseModeSwitch(msg(1, 0xF7)); !u || !ok {
		t.Error("User mode not read")
	}
	if u, ok := parseModeSwitch(msg(0, 0xF7)); u || !ok {
		t.Error("Live mode not read")
	}
	for _, p := range [][]byte{nil, msg(1), msg(2, 0xF7), msg(1, 0), pwr(0x22, 0x63)} {
		if _, ok := parseModeSwitch(p); ok {
			t.Errorf("% X read as a mode switch", p)
		}
	}
}
