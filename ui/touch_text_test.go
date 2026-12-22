package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// textTester is a text input holding "hello world", 300 wide.
func textTester(t *testing.T) (*Tester, *Signal[string]) {
	t.Helper()
	v := NewSignal("hello world")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			TextInput(v).Label("Note").Style(style.Width(300))
		})
	}, 400, 200)
	return tt, v
}

// selected returns the selection of the focused input, in runes.
func selected(tt *Tester) (int, int) {
	in := tt.TextInputState()
	return in.Start, in.End
}

// TestTouchTextHandles: a finger held on a word chooses it, with the
// system's edit menu over it; a finger on a handle drags its end, with
// the magnifier, and the menu shows again as it lifts; keys typed take
// the menu away.
func TestTouchTextHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	// On "world", past the middle.
	at := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
	tt.FingerDown(at)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(at)
	tt.Frame()
	if a, b := selected(tt); a != 6 || b != 11 {
		t.Fatalf("held on world: selected %d to %d", a, b)
	}
	menu, _ := tt.EditMenu()
	if !slices.Contains(menu, "copy") || !slices.Contains(menu, "cut") {
		t.Fatalf("the edit menu shows %q", menu)
	}
	f := tt.e.touch.(*fingers)
	_, start, end, _, ok := f.handles()
	if !ok {
		t.Fatal("no handles show")
	}
	// iOS's knob at the end of the selection, below its line.
	knob := tt.Image().RGBAAt(int(end.X), int(end.Y+end.H+4))
	if accent := tt.e.theme.Resolve(tt.e.theme.Accent); knob.R != accent.R || knob.G != accent.G || knob.B != accent.B {
		t.Errorf("the end's knob shows %v, not the accent %v", knob, accent)
	}
	// The end handle, dragged back to before "world"'s second letter.
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("a finger landing leaves the edit menu")
	}
	to := Point{float32(start.X) + (float32(end.X-start.X))/5 + 1, from.Y}
	tt.FingerMove(Point{(from.X + to.X) / 2, from.Y})
	tt.FingerMove(to)
	if a, b := selected(tt); a != 6 || b >= 11 || b <= 6 {
		t.Errorf("the end dragged: selected %d to %d", a, b)
	}
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the handle moves")
	}
	tt.FingerUp(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays as the finger lifts")
	}
	if menu, _ := tt.EditMenu(); menu == nil {
		t.Error("no edit menu as the finger lifts off the handle")
	}
	tt.Type("X")
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("typing leaves the edit menu")
	}
}

// TestTouchTextTapCaret: a tap places the caret; another on it shows the
// edit menu, and one more takes it away. On Android, the caret has a
// handle for a while.
func TestTouchTextTapCaret(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	tt, _ := textTester(t)
	r := box(t, tt, "Note")
	tap := func(p Point) {
		t.Helper()
		tt.FingerDown(p)
		tt.Advance(50 * time.Millisecond)
		tt.FingerUp(p)
		tt.Advance(16 * time.Millisecond)
	}
	p := Point{r.X + r.W - 10, r.Y + r.H/2}
	tap(p)
	if a, b := selected(tt); a != 11 || b != 11 {
		t.Fatalf("a tap at the end: %d to %d", a, b)
	}
	f := tt.e.touch.(*fingers)
	if menu, _ := tt.EditMenu(); menu != nil || !f.caretHandle() {
		t.Errorf("a first tap: menu %q, caret handle %v", menu, f.caretHandle())
	}
	tap(p)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "paste") && !slices.Contains(menu, "selectAll") {
		t.Errorf("a tap on the caret shows %q", menu)
	}
	tap(p)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Errorf("a tap with the menu showing leaves %q", menu)
	}
	tt.Advance(5 * time.Second)
	if f.caretHandle() {
		t.Error("the caret's handle stays")
	}
}

// TestTouchTextZoom: zoomed, the system's edit menu and magnifier show
// where the text is in the window, and the input method's client tells
// the window's places, as the window's DIPs are the zoom's times the
// content's.
func TestTouchTextZoom(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	type told struct {
		menu, magnifier, finger Point
		bounds                  Rect
		index                   int
	}
	at := func(z float32) told {
		t.Helper()
		tt, _ := textTester(t)
		tt.SetZoom(z)
		r := box(t, tt, "Note") // in the window's DIPs
		win := func(p Point) Point { return Point{p.X * z, p.Y * z} }
		// Held on "world".
		p := Point{r.X + r.W*0.75 - 100*z, r.Y + r.H/2}
		tt.FingerDown(p)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(p)
		tt.Frame()
		if a, b := selected(tt); a != 6 || b != 11 {
			t.Fatalf("zoomed %v, held on world: selected %d to %d", z, a, b)
		}
		var w told
		_, w.menu = tt.EditMenu()
		c := tt.TextInputState().Client
		b, _, ok := c.BoundsForRange(platform.TextRange{Start: 6, End: 6})
		if !ok {
			t.Fatalf("zoomed %v: no bounds", z)
		}
		w.bounds = Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}
		w.index, _ = c.IndexForPoint(b.X+1, b.Y+b.H/2)
		f := tt.e.touch.(*fingers)
		_, _, end, _, _ := f.handles()
		from := win(Point{float32(end.X), float32(end.Y + end.H)})
		tt.FingerDown(from)
		w.finger = Point{from.X - 10*z, from.Y}
		tt.FingerMove(Point{from.X - 5*z, from.Y})
		tt.FingerMove(w.finger)
		w.magnifier, _ = tt.Magnifier()
		tt.FingerUp(w.finger)
		return w
	}
	a, b := at(1), at(2)
	if a.menu == (Point{}) || b.menu != (Point{2 * a.menu.X, 2 * a.menu.Y}) {
		t.Errorf("edit menu at %v zoomed 2 times, %v unzoomed", b.menu, a.menu)
	}
	if a.magnifier != a.finger || b.magnifier != b.finger {
		t.Errorf("magnifier at %v under the finger at %v, %v under %v unzoomed", b.magnifier, b.finger, a.magnifier, a.finger)
	}
	if b.bounds != (Rect{2 * a.bounds.X, 2 * a.bounds.Y, 2 * a.bounds.W, 2 * a.bounds.H}) {
		t.Errorf("the client's bounds %v zoomed 2 times, %v unzoomed", b.bounds, a.bounds)
	}
	if a.index != 6 || b.index != 6 {
		t.Errorf("the client's index at the bounds: %d zoomed, %d unzoomed", b.index, a.index)
	}
}

// TestTouchPansSelectableText: a finger dragging over a text that can be
// selected, alone or in a Selectable container, pans what scrolls around
// it rather than selecting, also once it rested past the press delay, as
// before 1.0 (#3450); what the app gave OnPointer still follows it.
func TestTouchPansSelectableText(t *testing.T) {
	long := strings.Repeat("A line of text to drag a finger over. ", 200)
	cases := []struct {
		name  string
		body  func()
		still bool
	}{
		{"text", func() { Text(long).Selectable() }, false},
		{"column", func() { Column().Children(func() { Text(long) }).Selectable() }, false},
		{"rich text", func() {
			RichText(func() { Text(long); Link("a link", "https://example.com") }).Selectable()
		}, false},
		{"rich text in a column", func() {
			Column().Children(func() { RichText(func() { Text(long) }) }).Selectable()
		}, false},
		{"OnPointer", func() { Text(long).Selectable().OnPointer(func(PointerEvent) {}) }, true},
	}
	for _, c := range cases {
		for _, rest := range []time.Duration{0, 150 * time.Millisecond} {
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(c.body)
			}, 390, 760)
			tt.Frame()
			tt.FingerDown(Point{200, 500})
			tt.Advance(rest)
			for i := 1; i <= 20; i++ {
				tt.FingerMove(Point{200, 500 - float32(i)*15})
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(Point{200, 200})
			tt.Advance(16 * time.Millisecond)
			y, _ := scrollOf(tt, sv)
			if c.still && y != 0 {
				t.Errorf("%s, rested %v: scrolled %v, not following the finger", c.name, rest, y)
			} else if !c.still && y < 250 {
				t.Errorf("%s, rested %v: scrolled %v", c.name, rest, y)
			}
			tt.Close()
		}
	}
}

// TestTouchHoldSelectsWord: a finger held on a text that can be selected
// chooses the word under it, with the system's edit menu, as before 1.0.
func TestTouchHoldSelectsWord(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, name := range []string{"text", "column"} {
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
				if name == "text" {
					Text("alpha beta gamma").Selectable()
				} else {
					Column().Children(func() { Text("alpha beta gamma") }).Selectable()
				}
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		}, 390, 760)
		tt.Frame()
		r := box(t, tt, "alpha beta gamma")
		at := Point{r.X + r.W/2, r.Y + r.H/2} // on "beta"
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("%s: the edit menu shows %q", name, menu)
		}
		if !tt.Command("copy") || tt.Clipboard() != "beta" {
			t.Errorf("%s: held on beta, copied %q", name, tt.Clipboard())
		}
		tt.Close()
	}
}

// hold holds a finger still at p, long enough to long-press.
func hold(tt *Tester, p Point) {
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
}

// TestTouchHoldExtendsSelection: a finger held on a word of a Selectable
// container, moved on without lifting, extends the selection from that
// word, as iOS's text does, rather than panning what holds it; moved back
// before the word, it keeps the word. It lifts with the edit menu.
func TestTouchHoldExtendsSelection(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const first, second = "Alpha beta", "Gamma delta"
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
				Text(first)
				Text(second)
				Box().Style(style.Height(600), style.NoShrink(true))
			})
		})
	}, 300, 200)
	tt.Frame()
	hold(tt, textAt(t, tt, first, 7))
	to := textAt(t, tt, second, 2)
	tt.FingerMove(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the finger selects")
	}
	tt.FingerUp(to)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("lifted: the edit menu shows %q", menu)
	}
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays as the finger lifts")
	}
	// By words, as from a double click.
	if got := copied(tt); got != "beta\nGamma" {
		t.Errorf("held on beta and moved: copied %q", got)
	}
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("the finger scrolled to %v", y)
	}
	// A tap first, away from the handles, which take a finger near them.
	p := textAt(t, tt, first, 0)
	tt.FingerDown(p)
	tt.FingerUp(p)
	hold(tt, textAt(t, tt, second, 8))
	to = textAt(t, tt, first, 1)
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "Alpha beta\nGamma delta" {
		t.Errorf("held on delta and moved back: copied %q", got)
	}
}

// TestTouchHoldSelectsNearEdge: a finger extending a Selectable
// container's selection near the bottom of its ScrollView scrolls it, as
// the mouse does, the selection following the lines coming in.
func TestTouchHoldSelectsNearEdge(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
				for i := range 30 {
					Text(fmt.Sprintf("Line %02d here", i))
				}
			})
		})
	}, 300, 200)
	tt.Frame()
	hold(tt, textAt(t, tt, "Line 01 here", 1))
	tt.FingerMove(Point{60, 195})
	for range 40 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, _ := scrollOf(tt, sv); y <= 0 {
		t.Fatalf("held near the bottom edge: scrolled to %v", y)
	}
	tt.FingerUp(Point{60, 195})
	if got := copied(tt); !strings.HasPrefix(got, "Line 01 here\nLine 02") || strings.Count(got, "\n") < 8 {
		t.Errorf("selected while scrolling: %q", got)
	}
}

// TestTouchHoldSelectingCanceled: the system taking the finger away
// leaves the selection as it was, and the finger's moves select no more.
func TestTouchHoldSelectingCanceled(t *testing.T) {
	const first, second = "Alpha beta", "Gamma delta"
	var col Element
	tt := NewTester(func() {
		col = Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
			Text(first)
			Text(second)
		})
	}, 300, 150)
	tt.Frame()
	hold(tt, textAt(t, tt, first, 7))
	tt.FingerMove(textAt(t, tt, second, 2))
	tt.FingerCancel()
	if col.Selecting() {
		t.Error("still selecting after the cancel")
	}
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays after the cancel")
	}
	if got := copied(tt); got != "beta\nGamma" {
		t.Errorf("canceled: copied %q", got)
	}
}

// pairTester is a Selectable column of two paragraphs, 300 by 150.
func pairTester() *Tester {
	return NewTester(func() {
		Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
			Text("Alpha beta")
			Text("Gamma delta")
		})
	}, 300, 150)
}

// holdWord long-presses rune at of text s, and lifts the finger.
func holdWord(t *testing.T, tt *Tester, s string, at int) {
	t.Helper()
	p := textAt(t, tt, s, at)
	hold(tt, p)
	tt.FingerUp(p)
}

// scopeEnds returns the ends of the selection a finger edits.
func scopeEnds(t *testing.T, tt *Tester) selEnds {
	t.Helper()
	s, ok := tt.e.touch.(*fingers).ends()
	if !ok {
		t.Fatal("no handles show")
	}
	return s
}

// TestTouchScopeHandles: a Selectable container's selection that a finger
// chose has handles at its ends, which drag them across its paragraphs;
// a tap leaves a caret, without them.
func TestTouchScopeHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt := pairTester()
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	s := scopeEnds(t, tt)
	if !s.startShows || !s.endShows || s.caret {
		t.Fatalf("held on beta: %+v", s)
	}
	f := tt.e.touch.(*fingers)
	from := Point{float32(s.end.X), float32(s.end.Y + s.end.H)}
	tt.FingerDown(from)
	if f.tx.held != handleEnd {
		t.Fatalf("on the end's handle, the finger holds %d", f.tx.held)
	}
	to := textAt(t, tt, "Gamma delta", 11)
	to = Point{to.X + 20, to.Y + 12}
	tt.FingerMove(to)
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the handle moves")
	}
	tt.FingerUp(to)
	if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
		t.Errorf("the handle let go: the edit menu shows %q", menu)
	}
	if got := copied(tt); got != "beta\nGamma delta" {
		t.Fatalf("the end dragged: copied %q", got)
	}
	s = scopeEnds(t, tt)
	from = Point{float32(s.start.X), float32(s.start.Y)}
	tt.FingerDown(from)
	if f.tx.held != handleStart {
		t.Fatalf("on the start's handle, the finger holds %d", f.tx.held)
	}
	to = textAt(t, tt, "Alpha beta", 0)
	to = Point{to.X - 10, to.Y + 12}
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "Alpha beta\nGamma delta" {
		t.Fatalf("the start dragged: copied %q", got)
	}
	p := textAt(t, tt, "Gamma delta", 3)
	tt.FingerDown(p)
	tt.FingerUp(p)
	if _, ok := f.ends(); ok {
		t.Error("handles after a tap")
	}
}

// TestTouchScopeHandleStopsShort: a container's handle dragged past the
// other end stops a grapheme short of it, as an input's does.
func TestTouchScopeHandleStopsShort(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt := pairTester()
	tt.Frame()
	holdWord(t, tt, "Gamma delta", 8)
	f := tt.e.touch.(*fingers)
	s := scopeEnds(t, tt)
	tt.FingerDown(Point{float32(s.end.X), float32(s.end.Y + s.end.H)})
	if f.tx.held != handleEnd {
		t.Fatalf("on the end's handle, the finger holds %d", f.tx.held)
	}
	to := textAt(t, tt, "Alpha beta", 2)
	to.Y += 12
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "d" {
		t.Errorf("the end dragged before the start: copied %q", got)
	}
	holdWord(t, tt, "Gamma delta", 1)
	s = scopeEnds(t, tt)
	tt.FingerDown(Point{float32(s.start.X), float32(s.start.Y)})
	if f.tx.held != handleStart {
		t.Fatalf("on the start's handle, the finger holds %d", f.tx.held)
	}
	to = textAt(t, tt, "Gamma delta", 11)
	to = Point{to.X + 20, to.Y + 12}
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != "a" {
		t.Errorf("the start dragged past the end: copied %q", got)
	}
}

// TestTouchScopeMouseNoHandles: a selection the mouse makes in a
// Selectable container has no handles, though a finger's had.
func TestTouchScopeMouseNoHandles(t *testing.T) {
	tt := pairTester()
	tt.Frame()
	holdWord(t, tt, "Alpha beta", 7)
	scopeEnds(t, tt)
	selectBetween(t, tt, "Alpha beta", 0, "Gamma delta", 5)
	if got := copied(tt); got != "Alpha beta\nGamma" {
		t.Fatalf("the mouse selected %q", got)
	}
	if _, ok := tt.e.touch.(*fingers).ends(); ok {
		t.Error("the mouse's selection has handles")
	}
}

// TestTouchScopeShownEnd: an end of a container's selection scrolled or
// clipped out of what holds it has no handle, and the edit menu shows
// over the end that does, in the window.
func TestTouchScopeShownEnd(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
				for i := range 30 {
					Text(fmt.Sprintf("Line %02d here", i))
				}
			})
		})
	}, 300, 200)
	tt.Frame()
	hold(tt, textAt(t, tt, "Line 01 here", 1))
	to := textAt(t, tt, "Line 05 here", 4)
	tt.FingerMove(to)
	tt.FingerUp(to)
	sv.ScrollTo(0, 80)
	tt.Frame()
	s := scopeEnds(t, tt)
	if s.startShows || !s.endShows || s.start.Y >= 0 {
		t.Fatalf("scrolled: %+v", s)
	}
	tt.e.touch.(*fingers).showEditMenu()
	if menu, at := tt.EditMenu(); menu == nil || at != (Point{float32(s.end.X), float32(s.end.Y)}) {
		t.Errorf("the menu shows %q at %v, not over the end at %v,%v", menu, at, s.end.X, s.end.Y)
	}
	// A text area's selection from above the window shows the menu at its
	// top.
	v := NewSignal(strings.Repeat("A line of a text area\n", 40))
	tt = NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
			TextArea(v).Label("Area").Style(style.Width(style.Fill), style.Height(1200), style.NoShrink(true))
		})
	}, 300, 200)
	tt.Frame()
	at := Point{40, 60}
	hold(tt, at)
	tt.FingerUp(at)
	tt.Command("selectAll")
	sv.ScrollTo(0, 100)
	tt.Frame()
	tt.e.touch.(*fingers).showEditMenu()
	if menu, at := tt.EditMenu(); menu == nil || at.Y != 0 {
		t.Errorf("the menu over a selection from above shows %q at %v", menu, at)
	}
	// Sideways, in a box narrower than its line.
	const long = "Alpha beta gamma delta epsilon zeta"
	tt = NewTester(func() {
		Box().Style(style.Width(120), style.Overflow(style.Clip)).Children(func() {
			Column().Selectable().Style(style.Padding(12)).Children(func() {
				Text(long).Style(style.NoWrap(true))
			})
		})
	}, 300, 150)
	tt.Frame()
	holdWord(t, tt, long, 1)
	tt.Key(Cmd, KeyA)
	s = scopeEnds(t, tt)
	if !s.startShows || s.endShows || s.end.X <= 120 {
		t.Errorf("clipped at its end: %+v", s)
	}
}

// TestTouchReadOnlyHandles: a word held in a read-only text area has
// handles, as in an editable one, which drag its ends; the text does not
// change, and input methods still see none of it.
func TestTouchReadOnlyHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	const text = "hello big world\nsecond line here"
	v := NewSignal(text)
	tt := NewTester(func() {
		TextArea(v).ReadOnly(true).Label("Area").Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 120)
	tt.Frame()
	r := box(t, tt, "Area")
	at := Point{r.X + 20, r.Y + 14}
	hold(tt, at)
	tt.FingerUp(at)
	f := tt.e.touch.(*fingers)
	_, _, end, sel, ok := f.handles()
	if !ok || sel.Start != 0 || sel.End != 5 {
		t.Fatalf("held on hello: handles %v, selected %v", ok, sel)
	}
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if f.tx.held != handleEnd {
		t.Fatalf("on the end's handle, the finger holds %d", f.tx.held)
	}
	to := Point{from.X + 250, from.Y + 40}
	tt.FingerMove(to)
	tt.FingerUp(to)
	if got := copied(tt); got != text {
		t.Errorf("the end dragged to the end: copied %q", got)
	}
	if v.Peek() != text {
		t.Errorf("the read-only text changed to %q", v.Peek())
	}
	if active, _ := tt.TextInputActive(); active {
		t.Error("a read-only text area is open to input methods")
	}
}

// TestTouchReadOnlyCaretNoHandle: a tap on a read-only text area leaves
// a caret without the handle an editable one's has on Android.
func TestTouchReadOnlyCaretNoHandle(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, readOnly := range []bool{false, true} {
		v := NewSignal("hello big world")
		tt := NewTester(func() {
			TextArea(v).ReadOnly(readOnly).Label("Area").Style(style.Width(style.Fill), style.Height(style.Fill))
		}, 300, 120)
		tt.Frame()
		r := box(t, tt, "Area")
		at := Point{r.X + 30, r.Y + 14}
		tt.FingerDown(at)
		tt.FingerUp(at)
		if s, ok := tt.e.touch.(*fingers).ends(); ok == readOnly || ok && !s.caret {
			t.Errorf("read-only %v: a tap leaves %+v, handles %v", readOnly, s, ok)
		}
		tt.Close()
	}
}
