package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// holdWord holds a finger on paragraph text at rune at for a long press.
func holdWord(t *testing.T, tt *Tester, text string, at int) {
	t.Helper()
	x, y := selectableAt(t, tt, text, at)
	tt.FingerDown(x, y)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
}

// A finger held on a Selectable container's text chooses a word; moved on,
// still down, it extends the selection, as iOS's text does, and neither
// scrolls what holds the text nor clicks as it lifts.
func TestTouchHoldExtendsContainerSelection(t *testing.T) {
	defer func(k overscroll) { overscrollKind = k }(overscrollKind)
	overscrollKind = overscrollBounce
	var s ScrollState
	tt := coreNewTester(func(c *context) {
		coreScroll(c).Fill().TrackScroll(&s).Children(func() {
			coreColumn(c).Selectable().Padding(12).Gap(8).Children(func() {
				coreText(c, "Alpha beta")
				coreText(c, "Gamma delta")
				coreBox(c).Height(600).Shrink(0)
			})
		})
	}, 300, 200)
	tt.Frame()
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "beta" {
		t.Fatalf("held: chose %q", got)
	}
	x, y := selectableAt(t, tt, "Gamma delta", 2)
	tt.FingerMove(x, y)
	tt.Frame()
	tt.FingerUp(x, y)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "beta\nGamma" {
		t.Errorf("held and moved: chose %q, want %q", got, "beta\nGamma")
	}
	if s.Y != 0 {
		t.Errorf("the move scrolled to %v", s.Y)
	}
	// Moved back before where it started, the word stays chosen. (A tap
	// first, away from the handles, which take a finger near them.)
	x, y = selectableAt(t, tt, "Alpha beta", 0)
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	tt.Frame()
	holdWord(t, tt, "Gamma delta", 8)
	x, y = selectableAt(t, tt, "Alpha beta", 1)
	tt.FingerMove(x, y)
	tt.Frame()
	tt.FingerUp(x, y)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "Alpha beta\nGamma delta" {
		t.Errorf("moved back: chose %q", got)
	}
}

// A finger held on what asks for its own long press (LongPressed) still
// gives it the press: its moves do not select.
func TestTouchHoldLongPressedDoesNotSelect(t *testing.T) {
	var held bool
	tt := coreNewTester(func(c *context) {
		col := coreColumn(c).Selectable().Padding(12).Gap(8)
		col.Children(func() {
			b := coreBox(c).Padding(4)
			b.Children(func() { coreText(c, "Alpha beta").Unselectable() })
			if b.LongPressed() {
				held = true
			}
			coreText(c, "Gamma delta")
		})
	}, 300, 150)
	tt.Frame()
	tt.Frame()
	tt.FingerDown(30, 22)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if !held {
		t.Fatal("no long press")
	}
	if tt.rt.touch.selecting {
		t.Error("a LongPressed element's press selects")
	}
	tt.FingerUp(30, 22)
	tt.Frame()
}

// The system taking the finger away ends the selecting.
func TestTouchHoldSelectingCanceled(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Selectable().Padding(12).Gap(8).Children(func() {
			coreText(c, "Alpha beta")
			coreText(c, "Gamma delta")
		})
	}, 300, 150)
	tt.Frame()
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	if !tt.rt.touch.selecting {
		t.Fatal("not selecting after the hold")
	}
	tt.FingerCancel()
	tt.Frame()
	if tt.rt.touch.selecting || tt.rt.selection.dragging {
		t.Errorf("after the cancel: selecting %v dragging %v", tt.rt.touch.selecting, tt.rt.selection.dragging)
	}
}

// A read-only text area takes a held word and its handles as an editable
// one does: the end handle dragged extends the selection, and nothing in
// it changes.
func TestTouchReadOnlyAreaHandles(t *testing.T) {
	defer func(k overscroll) { overscrollKind = k }(overscrollKind)
	overscrollKind = overscrollBounce
	const text = "hello big world\nsecond line here"
	v := text
	var in *node
	tt := coreNewTester(func(c *context) {
		in = coreTextArea(c, &v).ReadOnly(true).Fill()
	}, 300, 120)
	tt.Frame()
	tt.Frame()
	tt.FingerDown(20, 12)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(20, 12)
	tt.Frame()
	if got := in.st.editor.selectedText(); got != "hello" {
		t.Fatalf("held: chose %q", got)
	}
	_, _, end, sel, ok := tt.rt.handles()
	if !ok || sel.End != 5 {
		t.Fatalf("handles: %v %v", ok, sel)
	}
	x, y := float32(end.X), float32(end.Y+end.H)
	tt.FingerDown(x, y)
	if tt.rt.touchText.held != handleEnd {
		t.Fatalf("near the end handle, it holds %d", tt.rt.touchText.held)
	}
	tt.FingerMove(x+200, y+30)
	tt.Frame()
	tt.FingerUp(x+200, y+30)
	tt.Frame()
	if got := in.st.editor.selectedText(); got != text {
		t.Errorf("dragged to the end: chose %q", got)
	}
	if v != text {
		t.Errorf("the read-only text changed: %q", v)
	}
	// The input methods still do not see it.
	if c, _ := in.st.textAdapter.client(); c != nil {
		t.Error("a read-only input is open to input methods")
	}
}

// A container's selection that a finger made has handles at its ends,
// which drag them across its paragraphs; a tap elsewhere takes them away.
func TestTouchContainerHandles(t *testing.T) {
	defer func(k overscroll) { overscrollKind = k }(overscrollKind)
	overscrollKind = overscrollBounce
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Selectable().Padding(12).Gap(8).Children(func() {
			coreText(c, "Alpha beta")
			coreText(c, "Gamma delta")
		})
	}, 300, 150)
	tt.Frame()
	tt.Frame()
	if _, _, _, _, ok := tt.rt.containerHandles(); ok {
		t.Fatal("handles before any selection")
	}
	holdWord(t, tt, "Alpha beta", 7)
	x, y := selectableAt(t, tt, "Alpha beta", 7)
	tt.FingerUp(x, y)
	tt.Frame()
	start, end, showStart, showEnd, ok := tt.rt.containerHandles()
	if !ok || !showStart || !showEnd {
		t.Fatalf("handles: %v %v %v", ok, showStart, showEnd)
	}
	// The end handle, dragged to the end of the second paragraph.
	hx, hy := float32(end.X), float32(end.Y+end.H)
	tt.FingerDown(hx, hy)
	if tt.rt.touchText.held != handleEnd {
		t.Fatalf("near the end handle, it holds %d", tt.rt.touchText.held)
	}
	tx, ty := selectableAt(t, tt, "Gamma delta", 11)
	tt.FingerMove(tx+20, ty+12)
	tt.Frame()
	tt.FingerUp(tx+20, ty+12)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "beta\nGamma delta" {
		t.Fatalf("end dragged: chose %q", got)
	}
	// The start handle, dragged to the start of the first.
	start, _, _, _, _ = tt.rt.containerHandles()
	hx, hy = float32(start.X), float32(start.Y)
	tt.FingerDown(hx, hy)
	if tt.rt.touchText.held != handleStart {
		t.Fatalf("near the start handle, it holds %d", tt.rt.touchText.held)
	}
	tx, ty = selectableAt(t, tt, "Alpha beta", 0)
	tt.FingerMove(tx-20, ty+12)
	tt.Frame()
	tt.FingerUp(tx-20, ty+12)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "Alpha beta\nGamma delta" {
		t.Fatalf("start dragged: chose %q", got)
	}
	// A tap on the text leaves a caret: no handles.
	tx, ty = selectableAt(t, tt, "Gamma delta", 3)
	tt.FingerDown(tx, ty)
	tt.FingerUp(tx, ty)
	tt.Frame()
	if _, _, _, _, ok := tt.rt.containerHandles(); ok {
		t.Error("handles after a tap")
	}
}

// A mouse's selection in a container has no handles.
func TestMouseContainerSelectionHasNoHandles(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Selectable().Padding(12).Gap(8).Children(func() {
			coreText(c, "Alpha beta")
			coreText(c, "Gamma delta")
		})
	}, 300, 150)
	tt.Frame()
	x, y := selectableAt(t, tt, "Alpha beta", 0)
	tt.Press(x, y)
	x, y = selectableAt(t, tt, "Gamma delta", 5)
	tt.Move(x, y)
	tt.Release(x, y)
	tt.Frame()
	if _, _, _, _, ok := tt.rt.containerHandles(); ok {
		t.Error("a mouse's selection has handles")
	}
}

// manyLines is a Selectable container of lines taller than the window,
// in a scroll view.
func manyLines(c *context, s *ScrollState) {
	coreScroll(c).Fill().TrackScroll(s).Children(func() {
		coreColumn(c).Selectable().Padding(12).Gap(8).Children(func() {
			for i := range 30 {
				coreText(c, fmt.Sprintf("Line %02d here", i))
			}
		})
	})
}

// A finger extending a container's selection near the bottom of its
// scroll view scrolls it, as the mouse does, and the selection follows to
// the lines that come under it.
func TestTouchSelectingScrollsNearEdge(t *testing.T) {
	var s ScrollState
	tt := coreNewTester(func(c *context) { manyLines(c, &s) }, 300, 200)
	tt.Frame()
	tt.Frame()
	holdWord(t, tt, "Line 01 here", 1)
	if !tt.rt.touch.selecting {
		t.Fatal("not selecting after the hold")
	}
	tt.FingerMove(60, 195)
	for range 40 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if s.Y <= 0 {
		t.Fatalf("held near the bottom edge: scrolled to %v", s.Y)
	}
	tt.FingerUp(60, 195)
	tt.Frame()
	tt.Key(Cmd, KeyC)
	got := tt.Clipboard()
	if !strings.HasPrefix(got, "Line 01 here\nLine 02") || strings.Count(got, "\n") < 8 {
		t.Errorf("selected while scrolling: %q", got)
	}
}

// A long press that chooses nothing (on an Unselectable text in the
// container) does not take up the container's selection from before.
func TestTouchHoldExtendsOnlyItsOwnSelection(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Selectable().Padding(12).Gap(8).Children(func() {
			coreText(c, "Alpha beta")
			coreBox(c).Unselectable().Height(120).Shrink(0).Children(func() {
				coreText(c, "Fixed label")
			})
			coreText(c, "Gamma delta")
		})
	}, 300, 250)
	tt.Frame()
	tt.Frame()
	x, y := selectableAt(t, tt, "Alpha beta", 0)
	tt.Press(x, y)
	x, y = selectableAt(t, tt, "Alpha beta", 5)
	tt.Move(x, y)
	tt.Release(x, y)
	tt.Frame()
	if tt.rt.selection.scope == 0 {
		t.Fatal("no selection from the mouse")
	}
	// The Unselectable box sits between the two paragraphs.
	_, y0 := selectableAt(t, tt, "Alpha beta", 0)
	_, y1 := selectableAt(t, tt, "Gamma delta", 0)
	ly := (y0 + y1) / 2
	tt.FingerDown(30, ly)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if tt.rt.touch.selecting {
		t.Error("a hold that chose nothing extends the selection from before")
	}
	tt.FingerUp(30, ly)
	tt.Frame()
}

// A mouse's selection in a container where a finger chose before has no
// handles: they are a finger's.
func TestMouseSelectionAfterTouchHasNoHandles(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Selectable().Padding(12).Gap(8).Children(func() {
			coreText(c, "Alpha beta")
			coreText(c, "Gamma delta")
		})
	}, 300, 150)
	tt.Frame()
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	x, y := selectableAt(t, tt, "Alpha beta", 7)
	tt.FingerUp(x, y)
	tt.Frame()
	if _, _, _, _, ok := tt.rt.containerHandles(); !ok {
		t.Fatal("no handles for the finger's selection")
	}
	x, y = selectableAt(t, tt, "Alpha beta", 0)
	tt.Press(x, y)
	x, y = selectableAt(t, tt, "Gamma delta", 5)
	tt.Move(x, y)
	tt.Release(x, y)
	tt.Frame()
	if _, _, _, _, ok := tt.rt.containerHandles(); ok {
		t.Error("the mouse's selection has the finger's handles")
	}
}
