package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// empty.go is the empty states of DESIGN.md and docs/DSK-006-empty-states.md:
// one component in three sizes — page, row and menu — that says what a
// surface has none of, what the place is for, and the step that makes the
// first, where there is one.

// emptyAction is an empty state's button: the step the state offers.
type emptyAction struct {
	label string
	run   func()
}

// emptyPage is the empty state of a whole area: a wireframe of the place,
// a title, a note and up to two buttons, the group about 40% down the area.
// draw paints the picture with canvas operations, so it takes the window's
// colors; it is decorative and carries no label.
func emptyPage(k *colors, draw func(p *ui.Painter, r ui.Rect, k *colors), title, note string, primary, ghost emptyAction) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
		ui.Spacer().Style(s.Grow(2))
		ui.Column().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if draw != nil {
				ui.Box().Style(s.Width(emptySceneW), s.Height(emptySceneH), s.Margin(0, 0, 10, 0)).Draw(func(p *ui.Painter, r ui.Rect) { draw(p, r, k) })
			}
			// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(title).Style(s.FontSize(fontTitle), s.FontWeight(600), s.TextColor(k.text), s.TextAlign(s.Center)).Label(title)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if note != "" {
				// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(note).Style(s.FontSize(fontBody), s.TextColor(k.textMuted), s.TextAlign(s.Center), s.MaxWidth(400)).Label(note)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if primary.label != "" || ghost.label != "" {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Margin(8, 0, 0, 0)).Children(func() {
					if ghost.label != "" {
						linkButton(k, ghost.label).OnClick(ghost.run)
					}
					if primary.label != "" {
						ui.PrimaryButton(primary.label).OnClick(primary.run)
					}
				})
			}
		})
		ui.Spacer().Style(s.Grow(3))
	})
}

// emptyRow is the empty state of a list: one muted line, with a ghost
// button at its end where a next step exists.
func emptyRow(k *colors, key, title string, ghost emptyAction) ui.Element {
	row := ui.Row().Key(key).Style(s.Height(28), s.Padding(0, 10), s.Gap(8), s.Align(s.Center))
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(title).Style(s.FontSize(fontBody), s.TextColor(k.textMuted), s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.Ellipsis("…")).Label(title)
		if ghost.label != "" {
			linkButton(k, ghost.label).OnClick(ghost.run)
		}
	})
	return row
}

// emptyMenu is the empty state of a menu or a status line: one muted line
// at a drawn menu row's metrics, no picture and no button.
func emptyMenu(k *colors, key, text string) ui.Element {
	return ui.Row().Key(key).Style(s.Height(24), s.Padding(0, 10), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(text).Style(s.FontSize(fontBody), s.TextColor(k.textMuted), s.MaxLines(1), s.Ellipsis("…")).Label(text)
	})
}

// The size of a page empty state's picture.
const (
	emptySceneW = 220
	emptySceneH = 148
)

// drawEmptyScene draws the picture of a page empty state into r: a mini
// window — a tab strip of bars and one card with placeholder bars — and,
// when the state has a next step, a round + button at the card's corner.
// It is canvas operations, not an SVG, so it takes the window's colors.
func drawEmptyScene(p *ui.Painter, r ui.Rect, k *colors, next bool) {
	// The window's card: a surface shape with a soft shadow.
	p.Shadow(r, k.radius(radiusM), 0, 4, 16, 0, k.shadow)
	p.Fill(r, k.surface, k.radius(radiusM))
	p.Border(r, k.cardBorder, 1, k.radius(radiusM))
	// The tab strip: one chosen tab, one empty slot.
	p.Fill(ui.Rect{X: r.X + 12, Y: r.Y + 11, W: 46, H: 9}, k.emptyMark.Alpha(0.52), k.capsule(9))
	p.Fill(ui.Rect{X: r.X + 64, Y: r.Y + 11, W: 34, H: 9}, k.emptyMark.Alpha(0.14), k.capsule(9))
	// The card inside: a pane's, with a prompt line and body bars.
	card := ui.Rect{X: r.X + 12, Y: r.Y + 34, W: r.W - 24, H: r.H - 46}
	p.Fill(card, k.surface, concentric(k.radius(radiusM), 2))
	p.Border(card, k.cardBorder, 1, concentric(k.radius(radiusM), 2))
	p.Fill(ui.Rect{X: card.X + 12, Y: card.Y + 14, W: 52, H: 6}, k.emptyMark.Alpha(0.52), k.capsule(6))
	p.Fill(ui.Rect{X: card.X + 12, Y: card.Y + 28, W: card.W - 52, H: 5}, k.emptyMark.Alpha(0.28), k.capsule(5))
	p.Fill(ui.Rect{X: card.X + 12, Y: card.Y + 40, W: card.W - 90, H: 5}, k.emptyMark.Alpha(0.28), k.capsule(5))
	p.Fill(ui.Rect{X: card.X + 12, Y: card.Y + 58, W: card.W - 72, H: 5}, k.emptyMark.Alpha(0.14), k.capsule(5))
	if !next {
		return
	}
	// The one accent: a round + on the card's corner.
	d := float32(20)
	plus := ui.Rect{X: card.X + card.W - d - 4, Y: card.Y + card.H - d - 4, W: d, H: d}
	p.Fill(plus, k.emptyMark, k.capsule(d))
	// The plus is on emptyMark, not on the accent: derive ink from emptyMark.
	ink := inkOnFill(k.emptyMark)
	cx, cy := plus.X+d/2, plus.Y+d/2
	p.Line(cx-4, cy, cx+4, cy, 1.6, ink)
	p.Line(cx, cy-4, cx, cy+4, 1.6, ink)
}
