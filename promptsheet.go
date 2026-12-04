package main

import (
	"errors"
	"log"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/config"
	"gorex/internal/rex"
	"gorex/locales"
)

// actionLimit is how long a config action may run, apart from the time its
// questions take.
const actionLimit = 5 * time.Second

// askUI asks the host's clients a question, from a config action, and
// waits for the first answer: this window shows it too, as every client
// that can (docs/MOD-009-client-prompts.md).
func (a *App) askUI(action string, opts config.UIOptions) (config.UIAnswer, error) {
	c := a.client
	if c == nil {
		return config.UIAnswer{}, errors.New("gorex.ui: no server connection")
	}
	spec := rex.PromptSpec{
		Kind:        opts.Kind,
		Title:       opts.Title,
		Placeholder: opts.Placeholder,
		Value:       opts.Value,
		Confirm:     opts.Confirm,
		Multiple:    opts.Multiple,
		AllowOther:  opts.AllowOther,
	}
	for _, it := range opts.Items {
		spec.Items = append(spec.Items, rex.PromptItem{
			ID: it.ID, Title: it.Title, Subtitle: it.Subtitle,
			Icon: it.Icon, Detail: it.Detail, Selected: it.Selected,
		})
	}
	ans, err := c.PromptOpen(action, spec, opts.Timeout)
	if err != nil {
		return config.UIAnswer{}, err
	}
	return config.UIAnswer{Text: ans.Text, IDs: ans.IDs, Cancelled: ans.Cancelled}, nil
}

// promptEvent takes a prompt event: a question to show, or the end of one
// that another device answered, or that timed out. Call it on the main
// thread.
func (a *App) promptEvent(p *rex.PromptEvent) {
	switch p.Op {
	case "requested":
		if p.Spec == nil {
			return
		}
		a.prompt = p
		a.promptText = p.Spec.Value
		a.promptOther = ""
		a.promptPicked = map[string]bool{}
		for _, it := range p.Spec.Items {
			// A question that takes one answer starts with at most one chosen.
			if it.Selected && (p.Spec.Multiple || len(a.promptPicked) == 0) {
				a.promptPicked[it.ID] = true
			}
		}
	case "ended":
		if a.prompt != nil && a.prompt.CallID == p.CallID {
			a.prompt = nil
		}
	}
	// The question comes between frames: draw it now.
	if a.win != nil {
		a.win.Update(func() {})
	}
}

// answerPrompt answers the question this window shows, and clears it.
func (a *App) answerPrompt(ans rex.PromptAnswer) {
	p := a.prompt
	a.prompt = nil
	if p == nil {
		return
	}
	c := a.client
	if c == nil {
		return
	}
	// The answer goes back on the connection that received the question.
	go func() {
		if err := c.PromptReply(p.CallID, ans); err != nil {
			log.Printf("gorex: answering a question: %v", err)
		}
	}()
}

// promptPanel shows the question this window was asked.
func (a *App) promptPanel(k *colors) {
	c := ui.Current()
	p := a.prompt
	if p == nil || p.Spec == nil {
		return
	}
	spec := p.Spec
	open := true
	defer func() {
		if !open && a.prompt == p {
			// The backdrop, or Escape, closed it: the action gets a cancel.
			a.answerPrompt(rex.PromptAnswer{Cancelled: true})
		}
	}()
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	ui.DialogBase(&open, func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Background(k.backdrop)
		// Opaque, of the window's theme: the system's glass takes the system's
		// appearance, which an app theme of the other one makes unreadable.
		dialogShadow(panel.Width(460).MaxHeight(560).Padding(20).Radius(k.radius(radiusXXL)).Background(k.panel).Border(k.borderW(), k.panelBorder), k).
			Role(ui.RoleDialog).Label(spec.Title)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if p2 := p.Action; p2 != "" {
			// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
			ui.Text(p2).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, Margin: s.Pad(0, 0, 4, 0)})
		}
		// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Text(spec.Title).Style(ui.Style{FontSize: fontTitle, FontWeight: 700, TextColor: k.text, Margin: s.Pad(0, 0, 12, 0)})
		// TODO(mygo 1.0): c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })
		if in := c.Shortcut(0, ui.KeyEscape); in {
			open = false
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if spec.Kind == "input" {
			// TODO(mygo 1.0): textField no longer takes a context: give the key to the element it makes with .Key
			in := textField(k, &a.promptText, fieldRegular).
				Placeholder(spec.Placeholder).AutoFocus()
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			submit := in.Submitted()
			ui.Row().Style(ui.Style{Gap: 8, Justify: s.End, Margin: s.Pad(14, 0, 0, 0)}).Children(func() {
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.PromptCancel()).OnClick(func() {
					open = false
				})
				// TODO(mygo 1.0): this handler changes submit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.PrimaryButton(confirmLabel(spec)).OnClick(func() {
					submit = true
				})
			})
			if submit {
				open = false
				a.answerPrompt(rex.PromptAnswer{Text: a.promptText})
			}
			return
		}
		// A pick: its items, and Other when the action allows text in their
		// place. One answer shows radio rows in one radio group, several show
		// check box rows, so that the marks say how many it takes. The arrows
		// move over the rows (they choose one in a radio group), Space chooses
		// or checks the row, and Enter answers once something is picked.
		other := strings.TrimSpace(a.promptOther)
		result, ready := a.promptResult(spec, other)
		submit := c.Shortcut(0, ui.KeyEnter)
		// TODO(mygo 1.0): .Shrink is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		ui.ScrollView().Key("prompt-items").Style(ui.Style{MinHeight: s.Px(0)}).Shrink(1).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if spec.Multiple {
				ui.Column().Style(ui.Style{Gap: 4}).Role(ui.RoleGroup).Label(spec.Title).FocusGroup(ui.Vertical).Children(func() {
					a.promptRows(k, spec)
				})
				return
			}
			ui.RadioGroup(func() {
				a.promptRows(k, spec)
			}).Style(ui.Style{Gap: 4}).Label(spec.Title)
		})
		if spec.AllowOther {
			// TODO(mygo 1.0): textField no longer takes a context: give the key to the element it makes with .Key
			textField(k, &a.promptOther, fieldRegular).
				Placeholder(locales.PromptOther()).Style(ui.Style{Margin: s.Pad(8, 0, 0, 0)})
		}
		ui.Row().Style(ui.Style{Gap: 8, Justify: s.End, Align: s.Center, Margin: s.Pad(14, 0, 0, 0)}).Children(func() {
			var why ui.Element
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !ready {
				// The disabled confirm says why.
				// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				why = ui.Text(locales.PromptPick()).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint, Grow: 1})
			}
			ui.Button(locales.PromptCancel()).OnClick(func() {
				open = false
			})
			send := ui.PrimaryButton(confirmLabel(spec)).Disabled(!ready)
			if !ready {
				send.DescribedBy(why)
			}
			send.OnClick(func() {
				submit = true
			})
		})
		if submit && ready {
			open = false
			a.answerPrompt(result)
		}
	}).Key("prompt")

}

// confirmLabel is the question's confirm button: the action's own, or Send.
func confirmLabel(spec *rex.PromptSpec) string {
	if spec.Confirm != "" {
		return spec.Confirm
	}
	return locales.PromptSend()
}

// promptResult is the answer of a pick, and whether it can be given: a typed
// Other text where the action allows one, else the rows chosen in their
// order. It can not while nothing is chosen, and the confirm is off.
func (a *App) promptResult(spec *rex.PromptSpec, other string) (rex.PromptAnswer, bool) {
	if spec.AllowOther && other != "" {
		return rex.PromptAnswer{Text: other}, true
	}
	var ids []string
	for _, it := range spec.Items {
		if a.promptPicked[it.ID] {
			ids = append(ids, it.ID)
		}
	}
	return rex.PromptAnswer{IDs: ids}, len(ids) > 0
}

// promptRows builds the rows of a pick, inside its radio group or its check
// box group: a radio button each when the question takes one answer, a check
// box each when it takes several. A radio group takes Tab to the row chosen,
// else the first, which also takes the focus as the sheet opens.
func (a *App) promptRows(k *colors, spec *rex.PromptSpec) {
	choice := ""
	for _, it := range spec.Items {
		if a.promptPicked[it.ID] {
			choice = it.ID
			break
		}
	}
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i, it := range spec.Items {
		item := it
		chosen := a.promptPicked[item.ID]
		var row ui.Element
		var on bool
		if spec.Multiple {
			on = chosen
			// TODO(mygo 1.0): ui.CheckboxBase takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			row = ui.CheckboxBase(&on).Key("prompt-" + item.ID)
		} else {
			// TODO(mygo 1.0): ui.RadioBase takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
			row = ui.RadioBase(&choice, item.ID).Key("prompt-"+item.ID).PositionInSet(i+1, len(spec.Items))
		}
		row = row.MinHeight(38).Padding(4, 10).Gap(10).Radius(concentric(k.radius(radiusXXL), 1)).
			AlignItems(s.Center).Cursor(s.CursorPointer).Label(item.Title)
		if desc := strings.TrimSpace(item.Subtitle + " " + item.Detail); desc != "" {
			row = row.Description(desc)
		}
		switch {
		case chosen:
			row = row.Background(k.panelSel)
		case row.Hovered():
			row = row.Background(k.hover)
		}
		if i == 0 && (spec.Multiple || choice == "") || item.ID == choice {
			row = row.AutoFocus()
		}
		row.Children(func() {
			choiceMark(k, spec.Multiple, chosen)
			ui.Column().Style(ui.Style{Grow: 1, Gap: 2}).Children(func() {
				// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(item.Title).Style(ui.Style{FontSize: fontBody, TextColor: k.text})
				if item.Subtitle != "" {
					// TODO(mygo 1.0): .TextColor(k.textMuted) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(item.Subtitle).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textMuted})
				}
				if item.Detail != "" {
					// TODO(mygo 1.0): .TextColor(k.textFaint) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(item.Detail).Style(ui.Style{FontSize: fontFootnote, TextColor: k.textFaint})
				}
			})
		})
		if row.Changed() {
			if spec.Multiple {
				a.promptPicked[item.ID] = on
			} else {
				a.promptPicked = map[string]bool{item.ID: true}
			}
		}
	}
}

// choiceMark is the mark of a pick's row, which tells how many answers the
// question takes: a circle for one (a dot in it when chosen), a rounded
// square for several (a check in it when checked).
func choiceMark(k *colors, multiple, chosen bool) {
	r := k.capsule(choiceSize)
	if multiple {
		r = k.radius(choiceRadius)
	}
	// TODO(mygo 1.0): .Radius(r) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
	m := ui.Row().Style(ui.Style{Width: s.Px(choiceSize), Height: s.Px(choiceSize), NoShrink: true, Radius: r, Align: s.Center, Justify: s.Center})
	if !chosen {
		// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
		m.Border(choiceBorder, k.iconMuted)
		return
	}
	// TODO(mygo 1.0): .Border is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
	// TODO(mygo 1.0): .Background is a field of ui.Style now: put it in the element's Style where it is made, or give Style a function of the state
	m.Background(k.accent).Border(choiceBorder, k.accent).Children(func() {
		if multiple {
			glyphIcon("check", choiceCheck, k.accentText)
			return
		}
		// TODO(mygo 1.0): .Radius(k.capsule(choiceDot)) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		// TODO(mygo 1.0): .Background(k.accentText) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
		ui.Row().Style(ui.Style{Width: s.Px(choiceDot), Height: s.Px(choiceDot), Radius: k.capsule(choiceDot), Background: k.accentText})
	})
}
