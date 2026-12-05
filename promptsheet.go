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
	p := a.prompt
	if p == nil || p.Spec == nil {
		return
	}
	spec := p.Spec
	openSig := ui.NewSignal(true)
	ui.Effect(func() {
		if !openSig.Get() && a.prompt == p {
			// The backdrop, or Escape, closed it: the action gets a cancel.
			a.answerPrompt(rex.PromptAnswer{Cancelled: true})
			a.invalidate()
		}
	})
	fieldStyle := s.Of(
		s.Height(28),
		s.FontSize(fontBody),
		s.Padding(0, 8),
		s.Radius(k.radius(radiusS)),
		s.TextColor(k.text),
		s.SelectionColor(k.accent.Alpha(0.3)),
		s.CaretColor(k.accent),
		s.CaretWidth(1.5),
		s.PlaceholderColor(k.textMuted.Alpha(0.72)),
		s.Background(k.field),
		s.BorderWidth(k.borderW()),
		s.BorderColor(k.fieldBorder),
		s.Focused(s.BorderColor(k.accent)),
	)
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		dialogEnter(backdrop, panel)
		backdrop.Style(s.Align(s.Center), s.Justify(s.Center), s.Background(k.backdrop))
		// Opaque, of the window's theme: the system's glass takes the system's
		// appearance, which an app theme of the other one makes unreadable.
		dialogShadow(panel.Key("prompt").Style(
			s.Width(460),
			s.MaxHeight(560),
			s.Padding(20),
			s.Radius(k.radius(radiusXXL)),
			s.Background(k.panel),
			s.BorderWidth(k.borderW()),
			s.BorderColor(k.panelBorder),
		), k).Role(ui.RoleDialog).Label(spec.Title)
		if p2 := p.Action; p2 != "" {
			ui.Text(p2).Style(s.FontSize(fontFootnote), s.TextColor(k.textFaint), s.Margin(0, 0, 4, 0))
		}
		ui.Text(spec.Title).Style(s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(k.text), s.Margin(0, 0, 12, 0))
		ui.Shortcut(0, ui.KeyEscape, func() {
			openSig.Set(false)
		})
		if spec.Kind == "input" {
			submitInput := func() {
				openSig.Set(false)
				a.answerPrompt(rex.PromptAnswer{Text: a.promptText})
				a.invalidate()
			}
			ui.TextInputBase(stringSig(&a.promptText)).
				Placeholder(spec.Placeholder).
				OnSubmit(submitInput).
				Style(fieldStyle).
				AutoFocus()
			ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Margin(14, 0, 0, 0)).Children(func() {
				ui.Button(locales.PromptCancel()).OnClick(func() {
					openSig.Set(false)
				})
				ui.PrimaryButton(confirmLabel(spec)).OnClick(submitInput)
			})
			return
		}
		// A pick: its items, and Other when the action allows text in their
		// place. One answer shows radio rows in one radio group, several show
		// check box rows, so that the marks say how many it takes. The arrows
		// move over the rows (they choose one in a radio group), Space chooses
		// or checks the row, and Enter answers once something is picked.
		other := strings.TrimSpace(a.promptOther)
		result, ready := a.promptResult(spec, other)
		submitPick := func() {
			curOther := strings.TrimSpace(a.promptOther)
			if res, ok := a.promptResult(spec, curOther); ok {
				openSig.Set(false)
				a.answerPrompt(res)
				a.invalidate()
			}
		}
		ui.Shortcut(0, ui.KeyEnter, submitPick)
		ui.ScrollView().Key("prompt-items").Style(s.MinHeight(0)).Children(func() {
			if spec.Multiple {
				ui.Column().Style(s.Gap(4)).Role(ui.RoleGroup).Label(spec.Title).FocusGroup(ui.Vertical).Children(func() {
					a.promptRows(k, spec)
				})
				return
			}
			ui.RadioGroup(func() {
				a.promptRows(k, spec)
			}).Style(s.Gap(4)).Label(spec.Title)
		})
		if spec.AllowOther {
			otherStyle := fieldStyle
			otherStyle = s.Of(otherStyle, s.Margin(8, 0, 0, 0))
			ui.TextInputBase(stringSig(&a.promptOther, a.invalidate)).
				Placeholder(locales.PromptOther()).
				OnSubmit(submitPick).
				Style(otherStyle)
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Align(s.Center), s.Margin(14, 0, 0, 0)).Children(func() {
			var why ui.Element
			if !ready {
				// The disabled confirm says why.
				why = ui.Text(locales.PromptPick()).Style(s.FontSize(fontFootnote), s.TextColor(k.textFaint), s.Grow(1))
			}
			ui.Button(locales.PromptCancel()).OnClick(func() {
				openSig.Set(false)
			})
			send := ui.PrimaryButton(confirmLabel(spec)).Disabled(!ready)
			if !ready {
				send.DescribedBy(why)
			}
			send.OnClick(func() {
				if ready {
					openSig.Set(false)
					a.answerPrompt(result)
					a.invalidate()
				}
			})
		})
	})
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
	var choiceSig *ui.Signal[string]
	if !spec.Multiple {
		choiceSig = stringSig(&choice, func() {
			if choice != "" {
				a.promptPicked = map[string]bool{choice: true}
				a.invalidate()
			}
		})
	}
	for i, it := range spec.Items {
		item := it
		chosen := a.promptPicked[item.ID]
		var row ui.Element
		if spec.Multiple {
			on := chosen
			onSig := boolSig(&on, func() {
				if a.promptPicked == nil {
					a.promptPicked = map[string]bool{}
				}
				a.promptPicked[item.ID] = on
				a.invalidate()
			})
			row = ui.CheckboxBase(onSig).Key("prompt-" + item.ID)
		} else {
			row = ui.RadioBase(choiceSig, item.ID).Key("prompt-"+item.ID).PositionInSet(i+1, len(spec.Items))
		}
		rowStyle := s.Of(
			s.Direction(s.Horizontal),
			s.MinHeight(38),
			s.Padding(4, 10),
			s.Gap(10),
			s.Radius(concentric(k.radius(radiusXXL), 1)),
			s.Align(s.Center),
			s.Cursor(s.CursorPointer),
		)
		if chosen {
			rowStyle = s.Of(rowStyle, s.Background(k.panelSel))
		} else {
			rowStyle = s.Of(rowStyle, s.Hover(s.Background(k.hover)))
		}
		row = row.Style(rowStyle).Label(item.Title)
		if desc := strings.TrimSpace(item.Subtitle + " " + item.Detail); desc != "" {
			row = row.Description(desc)
		}
		if i == 0 && (spec.Multiple || choice == "") || item.ID == choice {
			row = row.AutoFocus()
		}
		row.Children(func() {
			choiceMark(k, spec.Multiple, chosen)
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(item.Title).Style(s.FontSize(fontBody), s.TextColor(k.text))
				if item.Subtitle != "" {
					ui.Text(item.Subtitle).Style(s.FontSize(fontFootnote), s.TextColor(k.textMuted))
				}
				if item.Detail != "" {
					ui.Text(item.Detail).Style(s.FontSize(fontFootnote), s.TextColor(k.textFaint))
				}
			})
		})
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
	m := ui.Row().Style(s.Width(choiceSize), s.Height(choiceSize), s.NoShrink(true), s.Radius(r), s.Align(s.Center), s.Justify(s.Center))
	if !chosen {
		m.Style(s.BorderWidth(choiceBorder), s.BorderColor(k.iconMuted))
		return
	}
	m.Style(s.Background(k.accent), s.BorderWidth(choiceBorder), s.BorderColor(k.accent)).Children(func() {
		if multiple {
			glyphIcon("check", choiceCheck, k.accentText)
			return
		}
		ui.Row().Style(s.Width(choiceDot), s.Height(choiceDot), s.Radius(k.capsule(choiceDot)), s.Background(k.accentText))
	})
}
