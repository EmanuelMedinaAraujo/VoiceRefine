package main

import "testing"

func TestHotkeys(t *testing.T) {
	fixable := true
	h := hotkeys{fixKey: func() bool { return fixable }}
	none, win, ctrlWin, ctrlWinAlt := mods{}, mods{win: true}, mods{ctrl: true, win: true}, mods{ctrl: true, win: true, alt: true}
	const vkF10 = 0x79

	step := func(vk uint32, down bool, m mods, wantSwallow, wantMask bool, want *keyEvent) {
		t.Helper()
		swallow, ev, mask := h.handle(vk, down, m)
		if swallow != wantSwallow || mask != wantMask {
			t.Fatalf("key %#x down=%v: swallow %v mask %v", vk, down, swallow, mask)
		}
		if (ev == nil) != (want == nil) || ev != nil && *ev != *want {
			t.Fatalf("key %#x down=%v: event %+v, want %+v", vk, down, ev, want)
		}
	}

	// F9 push-to-talk: the press starts, repeats are swallowed, the release stops.
	step(vkF9, true, none, true, false, &keyEvent{kind: keyStart, vk: vkF9})
	step(vkF9, true, none, true, false, nil)
	step(vkF9, false, none, true, false, &keyEvent{kind: keyStop, vk: vkF9})

	// Win+F9 is private, and keeps the Start menu shut.
	step(vkF9, true, win, true, true, &keyEvent{kind: keyStart, vk: vkF9, private: true})
	step(vkF9, false, none, true, false, &keyEvent{kind: keyStop, vk: vkF9})

	step(vkX, true, ctrlWin, true, true, &keyEvent{kind: keyToggle})
	step(vkX, false, ctrlWin, true, false, nil)

	// The German keys are gone: F10, Win+F10 and Ctrl+Win+Alt+X reach the app.
	step(vkF10, true, none, false, false, nil)
	step(vkF10, false, none, false, false, nil)
	step(vkF10, true, win, false, false, nil)
	step(vkF10, false, none, false, false, nil)
	step(vkX, true, ctrlWinAlt, false, false, nil)
	step(vkX, false, none, false, false, nil)

	step(vkF5, true, none, true, false, &keyEvent{kind: keyFix})
	step(vkF5, false, none, true, false, nil)
	step(vkF5, true, mods{shift: true}, true, false, &keyEvent{kind: keyAccept})
	step(vkF5, false, none, true, false, nil)

	// Once the fix can no longer replace the text, F5 reaches the app.
	fixable = false
	step(vkF5, true, none, false, false, nil)
	step(vkF5, false, none, false, false, nil)
	step(vkF5, true, mods{shift: true}, false, false, nil)
	step(vkF5, false, none, false, false, nil)
	fixable = true

	// Everything else reaches the app: Ctrl+F5, Shift+F9, a plain X, and their releases.
	step(vkF5, true, mods{ctrl: true}, false, false, nil)
	step(vkF5, false, none, false, false, nil)
	step(vkF9, true, mods{shift: true}, false, false, nil)
	step(vkF9, false, none, false, false, nil)
	step(vkX, true, none, false, false, nil)
	step(vkX, false, none, false, false, nil)
}

func TestDispatchStopsOnlyTheTakeItsKeyStarted(t *testing.T) {
	r := newRig(t)
	events := make(chan keyEvent, 10)
	fixes := 0
	events <- keyEvent{kind: keyToggle}
	events <- keyEvent{kind: keyStart, vk: vkF9} // ignored: the toggle records
	events <- keyEvent{kind: keyStop, vk: vkF9}
	events <- keyEvent{kind: keyFix}
	close(events)
	dispatch(events, r.d, func() { fixes++ })
	if r.d.state != Recording || fixes != 1 {
		t.Fatalf("state %s, fixes %d", r.d.state, fixes)
	}
}

func TestIconPixels(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32, 48} {
		px := iconPixels(size, stateColors[Recording])
		if len(px) != size*size*4 {
			t.Fatalf("size %d: %d bytes", size, len(px))
		}
		if px[3] != 0 {
			t.Fatalf("size %d: the corner is not clear", size)
		}
		c := (size/2*size + size/2) * 4
		if px[c+3] != 255 {
			t.Fatalf("size %d: the centre is not solid", size)
		}
	}
}
