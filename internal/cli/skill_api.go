package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// AgentIntegration describes the installation state of one coding agent
// harness at user scope.
type AgentIntegration struct {
	ID         string
	Detected   bool
	SkillState string
	HookState  string
	PaneNaming bool
	Reason     string
}

// IntegrationStatus summarizes GoRex's user-scope coding agent integration
// across all known harnesses.
type IntegrationStatus struct {
	Agents     []AgentIntegration
	Integrated bool
	PaneNaming bool
	Conflicts  []string
}

// IntegrationStep reports one file change performed by setup or remove.
type IntegrationStep struct {
	Harnesses []string
	Kind      string
	Path      string
	Change    string
	Reason    string
}

// IntegrationResult is the outcome of installing or removing user-scope
// coding agent integrations.
type IntegrationResult struct {
	Steps     []IntegrationStep
	Conflicts []string
	Status    IntegrationStatus
}

// AgentIntegrationStatus reads the current user-scope skill and hook state
// for all known coding agents directly from disk.
func AgentIntegrationStatus() (IntegrationStatus, error) {
	var out, errOut bytes.Buffer
	code, _ := skillRun("status", []string{"--json"}, &out, &errOut)
	if out.Len() == 0 {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = fmt.Sprintf("skill status failed (exit %d)", code)
		}
		return IntegrationStatus{}, fmt.Errorf("%s", msg)
	}
	var raw statusResult
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		return IntegrationStatus{}, fmt.Errorf("parse skill status: %w", err)
	}
	var st IntegrationStatus
	anyDetected := false
	for _, h := range raw.Harnesses {
		if h.Detected {
			anyDetected = true
			break
		}
	}
	for _, h := range raw.Harnesses {
		ai := AgentIntegration{
			ID:         h.ID,
			Detected:   h.Detected,
			PaneNaming: h.PaneNaming,
		}
		for _, it := range h.Items {
			switch it.Kind {
			case "skill":
				ai.SkillState = it.State
			case "hook":
				ai.HookState = it.State
			}
			if it.Reason != "" && it.State != "unsupported" {
				if ai.Reason == "" {
					ai.Reason = it.Reason
				}
				st.Conflicts = append(st.Conflicts, fmt.Sprintf("%s (%s): %s", h.ID, it.Kind, it.Reason))
			}
		}
		if h.PaneNaming {
			st.PaneNaming = true
		}
		// Count integration as active when any detected harness has an
		// installed skill or hook, or when no harness is detected yet and
		// the shared skill is installed.
		if h.Detected || !anyDetected {
			if isInstalledState(ai.SkillState) || isInstalledState(ai.HookState) {
				st.Integrated = true
			}
		}
		st.Agents = append(st.Agents, ai)
	}
	return st, nil
}

// SetupAgentIntegrations installs or updates GoRex skills and SessionStart
// hooks for all detected coding agents at user scope.
func SetupAgentIntegrations(paneNaming bool) (IntegrationResult, error) {
	flag := "--pane-naming=false"
	if paneNaming {
		flag = "--pane-naming=true"
	}
	return runIntegrationMutation("setup", []string{flag, "--json"})
}

// RemoveAgentIntegrations removes GoRex skills and SessionStart hooks at
// user scope, leaving other agent settings untouched.
func RemoveAgentIntegrations() (IntegrationResult, error) {
	return runIntegrationMutation("remove", []string{"--json"})
}

func runIntegrationMutation(action string, args []string) (IntegrationResult, error) {
	var out, errOut bytes.Buffer
	code, _ := skillRun(action, args, &out, &errOut)
	if out.Len() == 0 {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = fmt.Sprintf("skill %s failed (exit %d)", action, code)
		}
		return IntegrationResult{}, fmt.Errorf("%s", msg)
	}
	var raw changeResult
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		return IntegrationResult{}, fmt.Errorf("parse skill %s: %w", action, err)
	}
	var res IntegrationResult
	for _, s := range raw.Steps {
		res.Steps = append(res.Steps, IntegrationStep(s))
		if s.Change == "conflict" || s.Change == "failed" {
			detail := s.Reason
			if detail == "" {
				detail = s.Change
			}
			res.Conflicts = append(res.Conflicts, fmt.Sprintf("%s (%s): %s", strings.Join(s.Harnesses, ","), s.Kind, detail))
		}
	}
	st, err := AgentIntegrationStatus()
	if err == nil {
		res.Status = st
	}
	if code != ExitOK && len(res.Conflicts) == 0 {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = fmt.Sprintf("skill %s failed (exit %d)", action, code)
		}
		return res, fmt.Errorf("%s", msg)
	}
	return res, nil
}

func isInstalledState(state string) bool {
	return state == "current" || state == "installed" || state == "outdated"
}
