package ui

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// A finger edits text as phones have it: a word chosen by holding it, handles
// at the selection's ends that drag them, with the system's magnifier, and the
// system's menu of what to do with it. The handles draw over everything, and
// take the fingers near them before what is under them.

// handleReach is how far from a handle, in DIPs, a finger takes it, and
// caretHandleFor how long Android's caret handle shows after the caret moved.
const (
	handleReach    = 22
	caretHandleFor = 4 * time.Second
)

// Which handle a finger holds.
const (
	handleNone = iota
	handleStart
	handleEnd
	handleCaret
)

// touchText is the handles of the focused text input.
type touchText struct {
	// id is the input that fingers last placed the selection or caret of, 0
	// for none: keys hide its handles.
	id uint64
	// caretAt is when the caret handle started showing.
	caretAt time.Time
	// held is the handle a finger holds.
	held int
	// menu is whether the system's edit menu shows, which menuFocus had
	// the focus as it came: it goes as a finger lands, keys type, or the
	// focus leaves what it was for, as Android's TextView has it.
	menu      bool
	menuFocus uint64
}

// handles returns the input whose handles show and the places of its selection
// or caret, in the window: where it starts and ends.
func (rt *engine) handles() (a *textInputAdapter, start, end platform.RectF, sel platform.TextRange, ok bool) {
	t := &rt.touchText
	if t.id == 0 || t.id != rt.focused {
		return nil, start, end, sel, false
	}
	s := rt.states[t.id]
	if s == nil || s.textAdapter == nil || s.textClient == nil || s.editor != nil && s.editor.password {
		return nil, start, end, sel, false
	}
	a = s.textAdapter
	// A read-only input's selection has handles too, but its caret has
	// none: there is nothing to type where it is.
	sel = a.selection(true).Range
	if sel.Start == sel.End && s.editor != nil && s.editor.readOnly {
		return nil, start, end, sel, false
	}
	var got bool
	if start, _, got = a.bounds(platform.TextRange{Start: sel.Start, End: sel.Start}, true); !got {
		return nil, start, end, sel, false
	}
	if end, _, got = a.bounds(platform.TextRange{Start: sel.End, End: sel.End}, true); !got {
		return nil, start, end, sel, false
	}
	// Hidden as what holds the text scrolled it away.
	r := transformRect(s.world, Rect{s.x, s.y, s.w, s.h})
	w := rt.toWindow(platform.RectF{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)})
	if end.Y+end.H < w.Y-1 || start.Y > w.Y+w.H+1 {
		return nil, start, end, sel, false
	}
	return a, start, end, sel, true
}

// containerHandles returns the places, in the window, of the ends of a
// Selectable container's selection that a finger made (a long press on its
// text), while the focus is still in it: where it starts and ends, and
// which of them show, an end scrolled out of what holds it hiding.
func (rt *engine) containerHandles() (start, end platform.RectF, showStart, showEnd, ok bool) {
	sel := &rt.selection
	held := rt.states[rt.touchText.id]
	f := rt.states[rt.focused]
	if sel.scope == 0 || held == nil || held.textScope != sel.scope && held.id != sel.scope || f == nil || f.textScope != sel.scope {
		return start, end, false, false, false
	}
	a, b, selected := rt.textSelectionBounds()
	if !selected {
		return start, end, false, false, false
	}
	place := func(p textPoint) (platform.RectF, bool) {
		s := rt.states[p.id]
		if s == nil || s.editor == nil || !s.editor.laidOut() {
			return platform.RectF{}, false
		}
		ed := s.editor
		x, y, h := ed.layout.Caret(min(p.at, ed.buf.n))
		r := transformRect(s.world, Rect{s.x + ed.originX + x, s.y + ed.originY + y, 0, h})
		w := rt.toWindow(platform.RectF{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)})
		return w, rt.endShows(s, w)
	}
	start, showStart = place(a)
	end, showEnd = place(b)
	return start, end, showStart, showEnd, showStart || showEnd
}

// endShows reports whether the end of a selection at r, in the window,
// shows in s, the element whose text it is in: an end scrolled or clipped
// out of what holds it, up, down or to a side, has no handle.
func (rt *engine) endShows(s *state, r platform.RectF) bool {
	if s.vw <= 0 || s.vh <= 0 {
		return false
	}
	v := rt.toWindow(platform.RectF{X: float64(s.vx), Y: float64(s.vy), W: float64(s.vw), H: float64(s.vh)})
	mid := r.Y + r.H/2
	return r.X >= v.X-1 && r.X <= v.X+v.W+1 && mid >= v.Y-1 && mid <= v.Y+v.H+1
}

// selectionHandles returns the handles that show: the focused input's, or
// else a Selectable container's (containerHandles), whose selection is never
// a caret alone. caret says the input's selection is a caret.
func (rt *engine) selectionHandles() (start, end platform.RectF, caret, showStart, showEnd, ok bool) {
	if _, start, end, sel, got := rt.handles(); got {
		s := rt.states[rt.touchText.id]
		return start, end, sel.Start == sel.End, rt.endShows(s, start), rt.endShows(s, end), true
	}
	start, end, showStart, showEnd, ok = rt.containerHandles()
	return start, end, false, showStart, showEnd, ok
}

// caretHandles reports whether a caret, with nothing selected, has a handle:
// Android's do, for a while after it moved; iOS has none.
func (rt *engine) caretHandle(now time.Time) bool {
	t := &rt.touchText
	return overscrollKind == overscrollStretch && !t.caretAt.IsZero() && now.Sub(t.caretAt) < caretHandleFor
}

// paintHandles draws the selection's handles over what the window shows.
func (rt *engine) paintHandles(p *Painter) {
	a, b, caret, showA, showB, ok := rt.selectionHandles()
	if !ok {
		return
	}
	color := p.Theme().Accent
	cupertino := runtime.GOOS == "ios" || overscrollKind == overscrollBounce
	if caret {
		if showB && (rt.caretHandle(p.Now()) || rt.touchText.held == handleCaret) {
			drawTeardrop(p, float32(b.X), float32(b.Y+b.H), color, 0)
			p.After(time.Second)
		}
		return
	}
	if cupertino {
		// A bar along the line, with a knob at its outer end.
		bar := func(r platform.RectF, top bool) {
			x, y0, y1 := float32(r.X), float32(r.Y), float32(r.Y+r.H)
			p.Fill(Rect{x - 1, y0, 2, y1 - y0}, color, 1)
			cy := y1 + 4
			if top {
				cy = y0 - 4
			}
			p.Fill(Rect{x - 5, cy - 5, 10, 10}, color, 5)
		}
		if showA {
			bar(a, true)
		}
		if showB {
			bar(b, false)
		}
		return
	}
	// Android's teardrops under the line, leaning out of the selection.
	if showA {
		drawTeardrop(p, float32(a.X), float32(a.Y+a.H), color, -1)
	}
	if showB {
		drawTeardrop(p, float32(b.X), float32(b.Y+b.H), color, 1)
	}
}

// drawTeardrop draws Android's text handle with its point at x, y: straight
// down from the point (lean 0), or leaning to a side.
func drawTeardrop(p *Painter, x, y float32, c Color, lean float32) {
	const r = 9
	cx, cy := x+lean*r, y+r
	p.Fill(Rect{cx - r, cy - r + 2, 2 * r, 2 * r}, c, r)
	var path Path
	if lean == 0 {
		path.MoveTo(x, y).LineTo(x+r*0.8, y+r*0.6).LineTo(x-r*0.8, y+r*0.6).Close()
	} else {
		path.MoveTo(x, y).LineTo(x+lean*r*1.6, y+2).LineTo(x, y+r*1.4).Close()
	}
	p.FillPath(&path, c)
}

// handleAt returns the handle a finger going down at x, y takes.
func (rt *engine) handleAt(x, y float32) int {
	a, b, caret, showA, showB, ok := rt.selectionHandles()
	if !ok {
		return handleNone
	}
	near := func(px, py float64) bool {
		dx, dy := float64(x)-px, float64(y)-py
		return dx*dx+dy*dy < handleReach*handleReach
	}
	if caret {
		if showB && rt.caretHandle(rt.now()) && near(b.X, b.Y+b.H+9) {
			return handleCaret
		}
		return handleNone
	}
	// The nearer one, as they may touch.
	if showB && near(b.X, b.Y+b.H) {
		return handleEnd
	}
	if showA && (near(a.X, a.Y) || near(a.X, a.Y+a.H)) {
		return handleStart
	}
	return handleNone
}

// dragHandle moves the selection's end a finger holds to under it.
func (rt *engine) dragHandle(x, y float32) {
	a, _, _, sel, ok := rt.handles()
	if !ok {
		rt.dragContainerHandle(x, y)
		return
	}
	t := &rt.touchText
	// The line above the finger, which hides what is under it.
	wx, wy := rt.windowPoint(x, y)
	i, found := a.index(wx, wy-12, true)
	if !found {
		return
	}
	to := platform.TextRange{Start: sel.Start, End: sel.End}
	switch t.held {
	case handleCaret:
		to = platform.TextRange{Start: i, End: i}
	case handleStart:
		if i >= sel.End {
			i = sel.End - 1
		}
		to.Start = i
	case handleEnd:
		if i <= sel.Start {
			i = sel.Start + 1
		}
		to.End = i
	}
	if to != sel {
		a.setSelection(to, true)
		rt.haptic("selection")
	}
	rt.touchSurface(func(s platform.TouchSurface) { s.ShowMagnifier(wx, wy) })
	t.caretAt = rt.now()
	rt.requestFrame()
}

// dragContainerHandle moves the end of a Selectable container's selection
// that a finger holds to under it, the other end staying.
func (rt *engine) dragContainerHandle(x, y float32) {
	t := &rt.touchText
	if _, _, _, _, ok := rt.containerHandles(); !ok || t.held != handleStart && t.held != handleEnd {
		return
	}
	a, b, _ := rt.textSelectionBounds()
	// The line above the finger, which hides what is under it.
	p := rt.textSelectionAt(rt.selection.scope, x, y-12)
	if p.id == 0 {
		return
	}
	// Short of the other end by a rune, as dragHandle stops, so that
	// something stays chosen.
	fixed := a
	if t.held == handleStart {
		fixed = b
		if rt.compareTextPoints(p, b) >= 0 {
			p = textPoint{b.id, b.at - 1}
			if b.at == 0 {
				// The end of the paragraph before.
				p = textPoint{}
				if s := rt.neighboringText(b, -1); s != nil {
					p = textPoint{s.id, s.editor.buf.n}
				}
			}
		}
	} else if rt.compareTextPoints(p, a) <= 0 {
		p = textPoint{a.id, a.at + 1}
		if s := rt.states[a.id]; s == nil || a.at >= s.editor.buf.n {
			// The start of the paragraph after.
			p = textPoint{}
			if s := rt.neighboringText(a, 1); s != nil {
				p = textPoint{s.id, 0}
			}
		}
	}
	if p.id == 0 {
		return
	}
	sel := &rt.selection
	if sel.anchor != fixed || sel.caret != p {
		sel.anchor, sel.caret, sel.unit, sel.hasDesired = fixed, p, 1, false
		rt.haptic("selection")
	}
	wx, wy := rt.windowPoint(x, y)
	rt.touchSurface(func(s platform.TouchSurface) { s.ShowMagnifier(wx, wy) })
	rt.requestFrame()
}

// windowPoint returns the content's x, y in the window.
func (rt *engine) windowPoint(x, y float32) (float64, float64) {
	r := rt.toWindow(platform.RectF{X: float64(x), Y: float64(y)})
	return r.X, r.Y
}

// touchSurface calls fn with the window's touch surface, where it has one.
func (rt *engine) touchSurface(fn func(platform.TouchSurface)) {
	if h, ok := rt.host.(interface{ touchSurface() platform.TouchSurface }); ok {
		if s := h.touchSurface(); s != nil {
			fn(s)
		}
	}
}

// touchSurfaceOf returns the window's touch surface, nil without one.
func (rt *engine) touchSurfaceOf() platform.TouchSurface {
	if h, ok := rt.host.(interface{ touchSurface() platform.TouchSurface }); ok {
		return h.touchSurface()
	}
	return nil
}

// showEditMenu shows the system's menu of editing commands over the
// selection of the input with the focus.
func (rt *engine) showEditMenu(s *state) {
	var actions []string
	for _, name := range [...]string{"cut", "copy", "paste", "selectAll"} {
		if rt.commandEnabled(name) {
			actions = append(actions, name)
		}
	}
	if len(actions) == 0 {
		return
	}
	var x, y float64
	a, b, _, showA, showB, ok := rt.selectionHandles()
	switch {
	case ok && showA && showB:
		x, y = (a.X+b.X)/2, a.Y
	case ok && showA:
		x, y = a.X, a.Y
	case ok && showB:
		// The start scrolled away: over the end's line.
		x, y = b.X, b.Y
	default:
		r := transformRect(s.world, Rect{s.x, s.y, s.w, s.h})
		w := rt.toWindow(platform.RectF{X: float64(r.X + r.W/2), Y: float64(r.Y)})
		x, y = w.X, w.Y
	}
	// In the window, which the system's menu points into.
	if ww, wh, _ := rt.host.size(); ww > 0 && wh > 0 {
		x, y = min(max(x, 0), float64(ww)), min(max(y, 0), float64(wh))
	}
	rt.touchSurface(func(ts platform.TouchSurface) {
		ts.ShowEditMenu(x, y, actions)
		rt.touchText.menu, rt.touchText.menuFocus = true, rt.focused
	})
}

// hideEditMenu takes the system's edit menu away, where it shows.
func (rt *engine) hideEditMenu() {
	if !rt.touchText.menu {
		return
	}
	rt.touchText.menu = false
	rt.touchSurface(func(ts platform.TouchSurface) { ts.HideEditMenu() })
}

// editMenuLeft hides the system's edit menu once what it was for has the
// focus no more, or the frame built it no more, as a dialog holding it
// closed (#2249).
func (rt *engine) editMenuLeft() {
	t := &rt.touchText
	if !t.menu {
		return
	}
	if s := rt.states[t.id]; s == nil || s.seen != rt.frame || s.pass != rt.pass || rt.focused != t.menuFocus {
		rt.hideEditMenu()
	}
}

// textTapped notes a finger's tap on the text input s, which it placed the
// caret of: tapped again on the caret, the menu shows what can be done there,
// unless it showed as the finger landed, which the tap hides, as on phones.
func (rt *engine) textTapped(s *state, focused, menu bool, sel platform.TextRange) {
	t := &rt.touchText
	t.id = s.id
	t.caretAt = rt.now()
	if focused && !menu && s.textAdapter != nil && s.textAdapter.Selection().Range == sel && sel.Start == sel.End {
		rt.showEditMenu(s)
	}
}

// textKeyed hides the handles and the edit menu as keys type: what they
// point at moved.
func (rt *engine) textKeyed() {
	rt.touchText.caretAt = time.Time{}
	rt.hideEditMenu()
}

// revealFocus scrolls the input with the focus into view, as the keyboard
// covers part of the window.
func (rt *engine) revealFocus() {
	if s := rt.states[rt.focused]; s != nil && s.textClient != nil {
		rt.reveal(rt.focused)
	}
}
