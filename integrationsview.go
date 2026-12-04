package main

import (
	"strings"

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

func (a *App) integrationsSettings(c *ui.Context, k *colors) {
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

	settingsGroup(c, k, locales.SettingsCodingAgents(), "", locales.SettingsIntegrateAgentsFoot(), func() {
		// Row 1: Agent brand glyph row + primary Integrate toggle, matching Rex's
		// Coding Agents card.
		groupRow(c, k, "integrate-agents").Gap(8).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				for _, ag := range integrationAgents {
					tint := k.textMuted
					if anyDetected && !detected[ag.id] {
						tint = k.textFaint
					}
					glyphIcon(c.Key(ag.id), programOf(ag.id).Glyph, 18, tint).Tooltip(ag.name)
				}
			})
			integrated := st.Integrated
			ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, locales.SettingsIntegrateAgents()).FontSize(fontBody).FontWeight(500).TextColor(k.text)
					rowHint(c, k, locales.SettingsIntegrateAgentsHint())
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
					if ui.Switch(c, &integrated).Label(locales.SettingsIntegrateAgents()).Changed() {
						a.setAgentIntegration(integrated)
					}
				})
			})
			if integrationsUI.err != "" {
				ui.Text(c, integrationsUI.err).FontSize(fontFootnote).TextColor(k.danger).LineHeight(1.4).MaxWidth(settingsHintW)
			}
		})

		// Row 2: Auto-name panes toggle for SessionStart hooks.
		paneNaming := st.PaneNaming
		row := groupRow(c, k, "auto-name-panes")
		if !st.Integrated {
			dimmed(row, 0.55)
		}
		row.Children(func() {
			rowLine(c, k, locales.SettingsAutoNamePanes(), func() {
				sw := ui.Switch(c, &paneNaming).Label(locales.SettingsAutoNamePanes()).Disabled(!st.Integrated)
				if sw.Changed() {
					a.setAgentPaneNaming(paneNaming)
				}
			})
			rowHint(c, k, locales.SettingsAutoNamePanesHint())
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
