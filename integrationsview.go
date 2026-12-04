package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/cli"
	"gorex/locales"
)

// integrationsUI holds the cached user-scope coding agent integration state
// shown on the Settings > Integrations page (docs/DSK-021-integrations-settings.md).
var integrationsUI struct {
	loaded bool
	status cli.IntegrationStatus
	err    string
}

// resetIntegrationsUI clears cached state so opening Settings re-reads disk.
func resetIntegrationsUI() {
	integrationsUI.loaded = false
	integrationsUI.status = cli.IntegrationStatus{}
	integrationsUI.err = ""
}

// refreshIntegrationsStatus reads the current user-scope skill and hook state
// from disk.
func refreshIntegrationsStatus() {
	st, err := cli.AgentIntegrationStatus()
	integrationsUI.loaded = true
	if err != nil {
		integrationsUI.err = err.Error()
		return
	}
	integrationsUI.status = st
	if len(st.Conflicts) > 0 {
		integrationsUI.err = strings.Join(st.Conflicts, "\n")
	} else {
		integrationsUI.err = ""
	}
}

type integrationAgentDisplay struct {
	id   string
	name string
}

var integrationAgents = []integrationAgentDisplay{
	{id: "claude", name: "Claude Code"},
	{id: "codex", name: "Codex"},
	{id: "agy", name: "Antigravity CLI"},
	{id: "opencode", name: "OpenCode"},
	{id: "pi", name: "Pi"},
	{id: "devin", name: "Devin"},
}

func (a *App) integrationsSettings(k *colors) {
	if !integrationsUI.loaded {
		refreshIntegrationsStatus()
	}
	st := integrationsUI.status
	detected := make(map[string]bool, len(st.Agents))
	anyDetected := false
	for _, ag := range st.Agents {
		if ag.Detected {
			detected[ag.ID] = true
			anyDetected = true
		}
	}

	settingsGroup(k, locales.SettingsCodingAgents(), "", locales.SettingsIntegrateAgentsFoot(), func() {
		// Row 1: Agent brand glyph row + primary Integrate toggle, matching Rex's
		// Coding Agents card.
		groupRow(k, "integrate-agents").Style(ui.Style{Gap: 8}).Children(func() {
			ui.Row().Style(ui.Style{Gap: 10, Align: s.Center}).Children(func() {
				for _, ag := range integrationAgents {
					tint := k.textMuted
					if anyDetected && !detected[ag.id] {
						tint = k.textFaint
					}
					// TODO(mygo 1.0): glyphIcon no longer takes a context: give the key to the element it makes with .Key
					glyphIcon(programOf(ag.id).Glyph, 18, tint).Tooltip(ag.name)
				}
			})
			integrated := st.Integrated
			ui.Row().Style(ui.Style{Gap: 16, Align: s.Center}).Children(func() {
				ui.Column().Style(ui.Style{Grow: 1, MinWidth: s.Px(0), Gap: 4}).Children(func() {
					// TODO(mygo 1.0): .TextColor(k.text) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
					ui.Text(locales.SettingsIntegrateAgents()).Style(ui.Style{FontSize: fontBody, FontWeight: 500, TextColor: k.text})
					rowHint(k, locales.SettingsIntegrateAgentsHint())
				})
				ui.Row().Style(ui.Style{Gap: 8, Align: s.Center, NoShrink: true}).Children(func() {
					// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep integrated in a *ui.Signal and pass it
					// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
					// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if ui.Switch(&integrated).Label(locales.SettingsIntegrateAgents()).Changed() {
						a.setAgentIntegration(integrated)
					}
				})
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if integrationsUI.err != "" {
				// TODO(mygo 1.0): .TextColor(k.danger) became a field of a ui.Style made once, as the view runs once: if it changes, give Style a function, .Style(func() ui.Style { return ui.Style{…} }), reading signals
				ui.Text(integrationsUI.err).Style(ui.Style{FontSize: fontFootnote, TextColor: k.danger, LineHeight: 1.4, MaxWidth: s.Px(settingsHintW)})
			}
		})

		// Row 2: Auto-name panes toggle for SessionStart hooks.
		paneNaming := st.PaneNaming
		row := groupRow(k, "auto-name-panes")
		if !st.Integrated {
			dimmed(row, 0.55)
		}
		row.Children(func() {
			rowLine(k, locales.SettingsAutoNamePanes(), func() {
				// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep paneNaming in a *ui.Signal and pass it
				// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
				sw := ui.Switch(&paneNaming).Label(locales.SettingsAutoNamePanes()).Disabled(!st.Integrated)
				// TODO(mygo 1.0): Changed() is gone: the widget writes its signal; follow it with ui.Effect, ui.Watch or a binding
				if sw.Changed() {
					a.setAgentPaneNaming(paneNaming)
				}
			})
			rowHint(k, locales.SettingsAutoNamePanesHint())
		})
	})
}

func (a *App) setAgentIntegration(enable bool) {
	var (
		res cli.IntegrationResult
		err error
	)
	if enable {
		// Default pane naming to true when enabling integration from off,
		// so agents immediately receive auto-rename instructions.
		paneNaming := true
		if integrationsUI.status.Integrated {
			paneNaming = integrationsUI.status.PaneNaming
		}
		res, err = cli.SetupAgentIntegrations(paneNaming)
	} else {
		res, err = cli.RemoveAgentIntegrations()
	}
	a.applyIntegrationResult(res, err, enable, false)
}

func (a *App) setAgentPaneNaming(enable bool) {
	res, err := cli.SetupAgentIntegrations(enable)
	a.applyIntegrationResult(res, err, true, true)
}

func (a *App) applyIntegrationResult(res cli.IntegrationResult, err error, enabled, updated bool) {
	if err != nil {
		refreshIntegrationsStatus()
		integrationsUI.err = err.Error()
		settingsToastError(err.Error())
		return
	}
	integrationsUI.loaded = true
	integrationsUI.status = res.Status
	if len(res.Conflicts) > 0 {
		msg := strings.Join(res.Conflicts, "\n")
		integrationsUI.err = msg
		settingsToastError(res.Conflicts[0])
		return
	}
	integrationsUI.err = ""
	var toast string
	switch {
	case updated:
		toast = locales.SettingsIntegrationsUpdated()
	case enabled:
		toast = locales.SettingsIntegrationsEnabled()
	default:
		toast = locales.SettingsIntegrationsDisabled()
	}
	settingsUI.toast.show(&toastMsg{kind: toastStatus, text: toast})
}
