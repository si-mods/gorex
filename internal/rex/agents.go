//go:build darwin || linux || windows

package rex

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"gorex/internal/homedir"
)

// knownAgent is an agent CLI GoRex has a brand tile for (programs.go,
// ios/Shared/Program.swift, web/src/programs.ts).
type knownAgent struct {
	ID   string
	Name string
}

// knownAgents are the agent CLIs GoRex detects on a host, in display order
// (docs/MOD-010-agent-launchers.md).
var knownAgents = []knownAgent{
	{ID: "claude", Name: "Claude Code"},
	{ID: "codex", Name: "Codex"},
	{ID: "agy", Name: "Antigravity"},
	{ID: "omp", Name: "omp"},
	{ID: "devin", Name: "Devin"},
	{ID: "hermes", Name: "Hermes"},
}

// agentsCacheTTL is how long a server reuses its detected agent list
// before probing PATH again.
var agentsCacheTTL = newDuration(60 * time.Second)

type agentsCache struct {
	mu      sync.Mutex
	agents  []AgentInfo
	checked time.Time
}

var serverAgentsCache agentsCache

// ResetAgentsCacheForTest clears the cached agent list: for tests.
func ResetAgentsCacheForTest() {
	serverAgentsCache.mu.Lock()
	serverAgentsCache.agents = nil
	serverAgentsCache.checked = time.Time{}
	serverAgentsCache.mu.Unlock()
}

// doAgentsList returns the known agent CLIs installed on this machine
// (CapabilityAgents, docs/MOD-010-agent-launchers.md).
func (s *Server) doAgentsList(_ Request, _ string, _ *keptConn) (any, error) {
	home, _ := s.homeDir()
	return AgentsResult{Agents: cachedAgents(home, s.spawner().shell())}, nil
}

func cachedAgents(home, shell string) []AgentInfo {
	ttl := agentsCacheTTL.get()
	serverAgentsCache.mu.Lock()
	if ttl > 0 && !serverAgentsCache.checked.IsZero() && time.Since(serverAgentsCache.checked) < ttl {
		out := append([]AgentInfo(nil), serverAgentsCache.agents...)
		serverAgentsCache.mu.Unlock()
		return out
	}
	serverAgentsCache.mu.Unlock()

	found := detectAgents(home, shell)
	if found == nil {
		found = []AgentInfo{}
	}

	serverAgentsCache.mu.Lock()
	serverAgentsCache.agents = append([]AgentInfo(nil), found...)
	serverAgentsCache.checked = time.Now()
	serverAgentsCache.mu.Unlock()
	return found
}

// Local-only credential presence heuristic values for AgentInfo.Auth.
const (
	AgentAuthPresent = "present"
	AgentAuthMissing = "missing"
	AgentAuthUnknown = "unknown"
)

// detectAgentAuthFunc is overridable in tests so auth preference does not
// depend on the host's real home directory or environment.
var detectAgentAuthFunc = detectAgentAuth

// detectAgentAuth checks local environment variables and standard config paths
// to estimate whether an agent CLI has credentials configured. It never spawns
// subprocesses or makes network requests.
func detectAgentAuth(agentID, home string) string {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	hasEnv := func(keys ...string) bool {
		for _, k := range keys {
			if os.Getenv(k) != "" {
				return true
			}
		}
		return false
	}
	hasNonEmptyFile := func(path string) bool {
		if path == "" {
			return false
		}
		st, err := os.Stat(path)
		return err == nil && !st.IsDir() && st.Size() > 0
	}
	hasDir := func(path string) bool {
		if path == "" {
			return false
		}
		st, err := os.Stat(path)
		return err == nil && st.IsDir()
	}

	switch canonicalAgentID(agentID) {
	case "claude":
		if hasEnv("ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_AUTH_TOKEN") {
			return AgentAuthPresent
		}
		if cfg, err := homedir.ClaudeConfigDir(home); err == nil && cfg != "" {
			if hasNonEmptyFile(filepath.Join(cfg, ".credentials.json")) ||
				hasNonEmptyFile(filepath.Join(cfg, "credentials.json")) {
				return AgentAuthPresent
			}
			if !hasDir(cfg) && !hasNonEmptyFile(filepath.Join(home, ".claude.json")) {
				return AgentAuthMissing
			}
		}
		return AgentAuthUnknown
	case "codex":
		if hasEnv("OPENAI_API_KEY", "CODEX_API_KEY") {
			return AgentAuthPresent
		}
		if cfg, err := homedir.CodexHome(home); err == nil && cfg != "" {
			if hasNonEmptyFile(filepath.Join(cfg, "auth.json")) {
				return AgentAuthPresent
			}
		}
		return AgentAuthMissing
	case "agy":
		if hasEnv("GEMINI_API_KEY", "GOOGLE_API_KEY") {
			return AgentAuthPresent
		}
		if home != "" {
			agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
			if hasNonEmptyFile(filepath.Join(agyDir, "auth.json")) ||
				hasNonEmptyFile(filepath.Join(agyDir, "credentials.json")) ||
				hasNonEmptyFile(filepath.Join(agyDir, "oauth_creds.json")) ||
				hasNonEmptyFile(filepath.Join(home, ".gemini", "oauth_creds.json")) {
				return AgentAuthPresent
			}
			if !hasDir(agyDir) {
				return AgentAuthMissing
			}
		}
		return AgentAuthUnknown
	case "omp":
		if hasEnv("ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "OPENROUTER_API_KEY") {
			return AgentAuthPresent
		}
		if home != "" {
			if hasNonEmptyFile(filepath.Join(home, ".omp", "agent", "auth.json")) ||
				hasNonEmptyFile(filepath.Join(home, ".pi", "agent", "auth.json")) {
				return AgentAuthPresent
			}
		}
		return AgentAuthUnknown
	default:
		return AgentAuthUnknown
	}
}
