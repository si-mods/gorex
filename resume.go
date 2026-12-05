package main

import (
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// resumeHint is the OSC 7577 resume command a pane's program reported before
// its session was lost: cmd is the sanitized human-readable command shown in
// resumeBar, and exec is the shell-quoted command typed when resuming.
type resumeHint struct {
	cmd    string
	exec   string
	failed string
}

// restoreAgentsEnabled reports whether restored panes with an OSC 7577 resume
// command should automatically resume once after a server restart (default true).
func restoreAgentsEnabled() bool {
	return prefs.RestoreAgents == nil || *prefs.RestoreAgents
}

// resumeHintFor returns the OSC 7577 resume hint for a saved pane node, or nil
// when the pane has no valid persisted OSC 7577 command.
func resumeHintFor(shell string, s *savedNode) *resumeHint {
	if len(s.ResumeCommand) == 0 {
		return nil
	}
	execCmd, _, ok := rex.BuildResumeCommand(shell, *s)
	if !ok {
		return nil
	}
	display, dok := formatDisplayArgv(shell, s.ResumeCommand)
	if !dok {
		display = execCmd
	}
	return &resumeHint{
		cmd:  rex.SanitizeDisplayCommand(display),
		exec: execCmd,
	}
}

func formatDisplayArgv(shell string, argv []string) (string, bool) {
	if len(argv) == 0 {
		return "", false
	}
	q := rex.QuoterOf(shell)
	if q == nil {
		return "", false
	}
	words := make([]string, 0, len(argv))
	for _, a := range argv {
		w, ok := q(a)
		if !ok {
			return "", false
		}
		words = append(words, w)
	}
	return strings.Join(words, " "), true
}

// autoResume invokes the server's restore.run engine once for a restored pane
// with a persisted OSC 7577 resume command when restoreAgents is enabled.
func (a *App) autoResume(p *Pane) {
	if p == nil || p.resume == nil || p.resume.exec == "" || p.autoResumed || !restoreAgentsEnabled() {
		return
	}
	if p.host != nil || p.SID == "" {
		return
	}
	c := a.clientOf(p.host)
	if c == nil {
		return
	}
	p.autoResumed = true
	hint := *p.resume
	p.resume = nil
	a.changed()
	sid := p.SID
	applyOnUI := func(fn func()) {
		if a.win != nil {
			go mygo.RunOnMain(fn)
			return
		}
		fn()
	}
	go func() {
		res, err := c.RestoreRun(rex.RestoreRequest{Pane: sid, Wait: true})
		if err != nil {
			log.Printf("auto-resume %s: %v", sid, err)
			applyOnUI(func() {
				if !p.closed && p.SID == sid {
					h := hint
					p.resume = &h
					if a.st != nil {
						a.st.redraw()
					}
				}
			})
			return
		}
		if len(res.Panes) > 0 && res.Panes[0].Status == "failed" {
			detail := res.Panes[0].Detail
			if detail == "" {
				detail = "exited"
			}
			applyOnUI(func() {
				if !p.closed && p.SID == sid {
					h := hint
					h.failed = detail
					p.resume = &h
					if a.st != nil {
						a.st.redraw()
					}
				}
			})
		}
	}()
}

// runResume types the pane's OSC 7577 resume command into its shell.
func (a *App) runResume(p *Pane, cmd string) {
	if p.resume == nil || p.SID == "" || cmd == "" {
		return
	}
	p.resume = nil
	if c := a.clientOf(p.host); c != nil {
		if err := c.InputHuman(p.SID, []byte(cmd+"\r")); err != nil {
			log.Printf("running %q again: %v", cmd, err)
		}
	}
	a.focusReq = p
	a.changed()
}

// resumeBar is the strip over a restored pane's terminal showing its OSC 7577
// resume command (or failure reason) and the Run button.
func (a *App) resumeBar(c *ui.Context, k *colors, p *Pane) ui.Element {
	h := p.resume
	row := ui.Row(c.Key("resume")).Height(30).Shrink(0).Padding(0, 8).Gap(8).AlignItems(ui.Center).
		Background(k.hover).Radius(k.radius(radiusS))
	row.Children(func() {
		if h.failed != "" {
			msg := "did not resume: " + h.failed
			ui.Text(c.Key("failed"), msg).FontSize(fontFootnote).TextColor(k.danger).
				Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(msg)
		} else {
			ui.Text(c.Key("what"), locales.ResumeLastRun()).FontSize(fontSubhead).TextColor(k.textMuted).
				Shrink(0).SingleLine()
			ui.Text(c.Key("cmd"), h.cmd).Font(monoFamily()).FontSize(fontFootnote).TextColor(k.text.Alpha(0.8)).
				Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(h.cmd)
		}
		if ui.Button(c.Key("run"), locales.ResumeRun()).Tooltip(locales.ResumeRunTip()).Clicked() {
			a.runResume(p, h.exec)
		}
		if iconButton(c.Key("close"), k, "x", locales.ResumeDismiss(), 22, 13).Tooltip(locales.ResumeDismiss()).Clicked() {
			p.resume = nil
			a.changed()
		}
	})
	return row
}
