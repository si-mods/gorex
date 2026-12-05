package main

import (
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
	"gorex/locales"
)

// resumeHint is what a pane's session ran when the layout was saved, for a
// pane whose session is lost: the command, as the pane's shell reads it,
// which one click types again, and for a coding agent, the command that
// continues its last conversation there.
type resumeHint struct {
	// cmd is the command line, quoted for the shell.
	cmd string
	// cont continues the agent's last conversation, "" for a program that
	// is no agent GoRex knows: the agent finds the conversation itself, or
	// for Claude Code and omp, resumes the one the layout kept.
	cont string
	// failed is the last output line from a failed automatic resume, shown
	// as "did not resume: <line>" in resumeBar (docs/MOD-021-restore-agent-panes.md).
	failed string
}

// restoreAgentsEnabled reports whether restored coding-agent panes should
// automatically resume once after a server restart (default true).
func restoreAgentsEnabled() bool {
	return prefs.RestoreAgents == nil || *prefs.RestoreAgents
}

// resumeHintFor is the hint for the program the layout saved of pane s,
// nil when no shell can run it again as it was: an unknown shell, or
// arguments one cannot take unquoted. shell is the pane's shell, its path.
func resumeHintFor(shell string, s *savedNode) *resumeHint {
	if len(s.ResumeCommand) > 0 {
		cont, _, _, ok := rex.BuildResumeCommand(shell, *s)
		if ok {
			display, dok := resumeCommand(shell, "", s.ResumeCommand)
			if !dok {
				display = cont
			}
			return &resumeHint{
				cmd:  rex.SanitizeDisplayCommand(display),
				cont: cont,
			}
		}
		if s.ResumeCwdExplicit {
			return nil
		}
	}
	cmd, ok := resumeCommand(shell, s.Prog, s.Args)
	if !ok {
		return nil
	}
	cont, _, _, _ := rex.BuildResumeCommand(shell, *s)
	return &resumeHint{cmd: rex.SanitizeDisplayCommand(cmd), cont: cont}
}

// continueCommand is the continue command of the agent named name, "" for a
// program that is no agent here.
func continueCommand(name string) string {
	return rex.AgentContinue(name)
}

// resumeCommand is argv as the shell at path reads it, "" for a shell the
// quoting does not know. prog names the program when the layout kept no
// arguments, as an inspection that found none.
func resumeCommand(shell, prog string, args []string) (string, bool) {
	if len(args) == 0 {
		if prog == "" {
			return "", false
		}
		args = []string{prog}
	}
	q := rex.QuoterOf(shell)
	if q == nil {
		return "", false
	}
	words := make([]string, 0, len(args))
	for _, a := range args {
		w, ok := q(a)
		if !ok {
			return "", false
		}
		words = append(words, w)
	}
	// PowerShell reads a quoted first word as a string, not a command: the
	// call operator runs it.
	if name := rex.ShellName(shell); (name == "pwsh" || name == "powershell") && words[0] != args[0] {
		words[0] = "& " + words[0]
	}
	return strings.Join(words, " "), true
}

// autoResume invokes the server's restore.run engine once for a restored
// coding-agent pane when restoreAgents is enabled. Non-agent commands stay
// manual behind the Run button.
func (a *App) autoResume(p *Pane) {
	if p == nil || p.resume == nil || p.resume.cont == "" || p.autoResumed || !restoreAgentsEnabled() {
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

// runResume types the pane's command into its shell, as the user asked by
// the click: the strip goes, and the command runs where the pane's session
// started.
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

// resumeBar is the strip over a restored pane's terminal: what the pane ran
// before its session was lost, and the button that runs it again.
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
		if h.cont != "" {
			if ui.Button(c.Key("continue"), locales.ResumeContinue()).Tooltip(locales.ResumeContinueTip()).Clicked() {
				a.runResume(p, h.cont)
			}
		}
		if ui.Button(c.Key("run"), locales.ResumeRun()).Tooltip(locales.ResumeRunTip()).Clicked() {
			a.runResume(p, h.cmd)
		}
		if iconButton(c.Key("close"), k, "x", locales.ResumeDismiss(), 22, 13).Tooltip(locales.ResumeDismiss()).Clicked() {
			p.resume = nil
			a.changed()
		}
	})
	return row
}
