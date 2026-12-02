//go:build windows

package rex

import (
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

type registryVar struct {
	name  string
	value string
}

// registrySnapshot holds the raw (unexpanded) persistent environment from
// HKLM and HKCU. PATH is kept separate because Windows concatenates machine
// and user PATH rather than letting user override machine.
type registrySnapshot struct {
	vars        []registryVar
	machinePath string
	userPath    string
}

func (s registrySnapshot) empty() bool {
	return len(s.vars) == 0 && s.machinePath == "" && s.userPath == ""
}

// readRegistrySnapshotFunc reads the persistent environment from the Windows
// registry. Tests override it.
var readRegistrySnapshotFunc = readRegistrySnapshot

// startupRegistry captures the registry environment when this process started
// so mergeRegistryEnv can distinguish transient directories/overrides set by
// the server's parent shell (or tests) from stale values inherited from the
// registry at startup.
var startupRegistry = readRegistrySnapshot()

func readRegistrySnapshot() registrySnapshot {
	merged := map[string]registryVar{}
	var snap registrySnapshot
	for _, k := range []struct {
		root    registry.Key
		path    string
		machine bool
	}{
		{registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, true},
		{registry.CURRENT_USER, `Environment`, false},
	} {
		key, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if names, err := key.ReadValueNames(0); err == nil {
			for _, n := range names {
				v, _, err := key.GetStringValue(n)
				if err != nil {
					continue
				}
				uk := strings.ToUpper(n)
				if uk == "" {
					continue
				}
				if uk == "PATH" {
					if k.machine {
						snap.machinePath = v
					} else {
						snap.userPath = v
					}
					continue
				}
				merged[uk] = registryVar{name: n, value: v}
			}
		}
		key.Close()
	}
	names := make([]string, 0, len(merged))
	for n := range merged {
		names = append(names, n)
	}
	sort.Strings(names)
	snap.vars = make([]registryVar, 0, len(names))
	for _, n := range names {
		snap.vars = append(snap.vars, merged[n])
	}
	return snap
}

// expandWindowsEnvWith expands %VAR% references by calling lookup on the
// upper-cased variable name, matching Win32 ExpandEnvironmentStrings behavior
// for unmatched names and empty %%.
func expandWindowsEnvWith(s string, lookup func(uk string) (string, bool)) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	pos := 0
	for pos < len(s) {
		rel := strings.IndexByte(s[pos:], '%')
		if rel < 0 {
			b.WriteString(s[pos:])
			break
		}
		i := pos + rel
		b.WriteString(s[pos:i])
		nextRel := strings.IndexByte(s[i+1:], '%')
		if nextRel < 0 {
			b.WriteString(s[i:])
			break
		}
		j := i + 1 + nextRel
		name := s[i+1 : j]
		if name != "" {
			if val, ok := lookup(strings.ToUpper(name)); ok {
				b.WriteString(val)
				pos = j + 1
				continue
			}
		}
		b.WriteString(s[i:j])
		pos = j
	}
	return b.String()
}

// expandRegistrySnapshot expands all %VAR% references in snap using base
// (which supplies Windows logon-session variables like LOCALAPPDATA and
// USERPROFILE) overlaid with snap's own latest variables so newly added
// persistent variables expand immediately without living in this process.
//
// Expansion uses deterministic cycle-detecting DFS so self-referencing or
// mutually cyclic variables (e.g. PATHEXT=%PATHEXT%;.PY or A=%B%, B=%A%)
// never explode or depend on map iteration order.
func expandRegistrySnapshot(snap registrySnapshot, base []string) (map[string]registryVar, []string, []string) {
	rawLookup := make(map[string]string, len(base)+len(snap.vars))
	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		uk := strings.ToUpper(k)
		if uk == "" || uk == "PATH" {
			continue
		}
		rawLookup[uk] = v
	}
	for _, rv := range snap.vars {
		uk := strings.ToUpper(rv.name)
		if uk == "" || uk == "PATH" {
			continue
		}
		rawLookup[uk] = rv.value
	}

	resolved := make(map[string]string, len(rawLookup))
	var resolveString func(s string, visiting map[string]bool) (string, bool)
	resolveKey := func(uk string, visiting map[string]bool) (string, bool, bool) {
		if v, ok := resolved[uk]; ok {
			return v, true, false
		}
		raw, ok := rawLookup[uk]
		if !ok {
			return "", false, false
		}
		if visiting[uk] {
			return "", false, true
		}
		visiting[uk] = true
		val, hitCycle := resolveString(raw, visiting)
		delete(visiting, uk)
		if !hitCycle {
			resolved[uk] = val
		}
		return val, true, hitCycle
	}
	resolveString = func(s string, visiting map[string]bool) (string, bool) {
		hitCycle := false
		out := expandWindowsEnvWith(s, func(uk string) (string, bool) {
			val, ok, cyc := resolveKey(uk, visiting)
			if cyc {
				hitCycle = true
			}
			return val, ok
		})
		return out, hitCycle
	}

	vars := make(map[string]registryVar, len(snap.vars))
	order := make([]string, 0, len(snap.vars))
	for _, rv := range snap.vars {
		uk := strings.ToUpper(rv.name)
		if uk == "" || uk == "PATH" {
			continue
		}
		val, _, _ := resolveKey(uk, make(map[string]bool))
		vars[uk] = registryVar{name: rv.name, value: val}
		order = append(order, uk)
	}
	expandPath := func(raw string) []string {
		if raw == "" {
			return nil
		}
		v, _ := resolveString(raw, make(map[string]bool))
		return splitWindowsPath(v)
	}
	var pathDirs []string
	pathDirs = append(pathDirs, expandPath(snap.machinePath)...)
	pathDirs = append(pathDirs, expandPath(snap.userPath)...)
	return vars, order, pathDirs
}

func splitWindowsPath(p string) []string {
	if p == "" {
		return nil
	}
	parts := strings.Split(p, ";")
	out := make([]string, 0, len(parts))
	for _, d := range parts {
		if d = strings.TrimSpace(d); d != "" {
			out = append(out, d)
		}
	}
	return out
}

func normWindowsPathDir(d string) string {
	k := strings.TrimSpace(d)
	k = strings.Trim(k, `"`)
	k = strings.ReplaceAll(k, "/", `\`)
	for len(k) > 3 && strings.HasSuffix(k, `\`) {
		k = k[:len(k)-1]
	}
	return strings.ToLower(k)
}

func dedupeWindowsPathDirs(lists ...[]string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, list := range lists {
		for _, d := range list {
			k := normWindowsPathDir(d)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, d)
		}
	}
	return out
}

// windowsRegistryPathDirs returns the expanded machine + user PATH directories
// from the Windows registry, using the current process environment for logon
// variables and the registry's own latest variables for expansion.
func windowsRegistryPathDirs(base []string) []string {
	snap := readRegistrySnapshotFunc()
	if snap.empty() {
		return nil
	}
	_, _, dirs := expandRegistrySnapshot(snap, base)
	return dirs
}

// mergeRegistryEnv refreshes env against the Windows registry so a new session
// sees persistent variables and PATH entries added, updated, reordered, or
// removed after the server started, without requiring a server restart.
//
// Directories and variable overrides that were not in the startup registry
// snapshot (such as those from a developer's custom shell or test t.Setenv)
// are preserved unless the registry itself changed after startup. GoRex's own
// variables (GOREX_*, MYGO_*) stay untouched. A session of another user
// (runAs) gets none: the hive read is the server's own.
func mergeRegistryEnv(env []string, otherUser bool) []string {
	if otherUser {
		return env
	}
	curSnap := readRegistrySnapshotFunc()
	if curSnap.empty() {
		return env
	}

	curVars, curOrder, curPathDirs := expandRegistrySnapshot(curSnap, env)
	startVars, _, startPathDirs := expandRegistrySnapshot(startupRegistry, env)

	startPathSet := make(map[string]bool, len(startPathDirs))
	for _, d := range startPathDirs {
		if k := normWindowsPathDir(d); k != "" {
			startPathSet[k] = true
		}
	}

	out := make([]string, 0, len(env)+len(curVars))
	seen := make(map[string]bool, len(env))
	hasPath := false

	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			out = append(out, kv)
			continue
		}
		uk := strings.ToUpper(k)
		if uk == "" || strings.HasPrefix(uk, "GOREX_") || strings.HasPrefix(uk, "MYGO_") {
			out = append(out, kv)
			continue
		}
		if uk == "PATH" {
			hasPath = true
			if len(curPathDirs) == 0 {
				out = append(out, kv)
				continue
			}
			var extraDirs []string
			for _, d := range splitWindowsPath(v) {
				if !startPathSet[normWindowsPathDir(d)] {
					extraDirs = append(extraDirs, d)
				}
			}
			merged := dedupeWindowsPathDirs(extraDirs, curPathDirs)
			out = append(out, k+"="+strings.Join(merged, ";"))
			continue
		}

		seen[uk] = true
		curRV, inCur := curVars[uk]
		startRV, inStart := startVars[uk]

		switch {
		case inStart && !inCur:
			// Removed from registry after startup. Drop it if the process
			// still holds the startup registry value; keep manual overrides.
			if v == startRV.value {
				continue
			}
			out = append(out, kv)
		case inStart && inCur:
			// Update when the process inherited the startup value, or when
			// the registry value itself changed after startup.
			if v == startRV.value || curRV.value != startRV.value {
				out = append(out, curRV.name+"="+curRV.value)
			} else {
				out = append(out, kv)
			}
		case !inStart && inCur:
			// Added to registry after startup.
			out = append(out, curRV.name+"="+curRV.value)
		default:
			out = append(out, kv)
		}
	}

	for _, uk := range curOrder {
		if seen[uk] || strings.HasPrefix(uk, "GOREX_") || strings.HasPrefix(uk, "MYGO_") {
			continue
		}
		rv := curVars[uk]
		out = append(out, rv.name+"="+rv.value)
	}
	if !hasPath && len(curPathDirs) > 0 {
		out = append(out, "PATH="+strings.Join(dedupeWindowsPathDirs(curPathDirs), ";"))
	}
	return out
}
