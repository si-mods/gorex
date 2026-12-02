package layout

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PromptSnippet is a reusable prompt saved on a project (docs/MOD-022-project-home.md).
type PromptSnippet struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	Agent  string `json:"agent,omitempty"`
	Mode   string `json:"mode,omitempty"`
}

const (
	// MaxProjectPrompts caps the number of saved prompt snippets per project.
	MaxProjectPrompts = 50
	// MaxPromptTitleRunes caps the display title length of a prompt snippet.
	MaxPromptTitleRunes = 80
	// MaxPromptBytes caps the UTF-8 byte length of a prompt snippet body.
	MaxPromptBytes = 8192
)

// ProjectIcons lists the built-in glyph names allowed for Workspace.Icon.
// An empty Icon renders as "folder".
var ProjectIcons = []string{
	"folder",
	"file-code",
	"terminal",
	"globe",
	"server",
	"database",
	"cloud",
	"cpu",
	"layers",
	"bot",
	"sparkles",
	"git-branch",
	"app-window",
	"sticky-note",
	"shield-check",
	"activity",
	"hard-drive",
	"laptop",
	"layout-grid",
	"house",
}

// IsValidProjectIcon reports whether name is empty (default folder) or one of
// the built-in ProjectIcons.
func IsValidProjectIcon(name string) bool {
	return name == "" || slices.Contains(ProjectIcons, name)
}

// NormalizeProjectIcon canonicalizes a valid icon name, mapping "folder" to ""
// so default projects omit the field in JSON.
func NormalizeProjectIcon(name string) string {
	name = strings.TrimSpace(name)
	if name == "folder" {
		return ""
	}
	return name
}

// NewPromptID returns a short random identifier for a PromptSnippet.
func NewPromptID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "p-" + hex.EncodeToString(b[:])
}

// ValidatePromptSnippets validates and clones a project's prompt snippets,
// assigning IDs to entries that omit one.
func ValidatePromptSnippets(in []PromptSnippet) ([]PromptSnippet, error) {
	if len(in) > MaxProjectPrompts {
		return nil, fmt.Errorf("at most %d prompt snippets are allowed per project", MaxProjectPrompts)
	}
	if len(in) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]PromptSnippet, 0, len(in))
	for i, s := range in {
		id := strings.TrimSpace(s.ID)
		if id == "" {
			id = NewPromptID()
		}
		if len(id) > 64 || !isPrintableSingleLine(id) {
			return nil, fmt.Errorf("prompt snippet %d has an invalid id", i+1)
		}
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("duplicate prompt snippet id %q", id)
		}
		seen[id] = struct{}{}

		title := strings.TrimSpace(s.Title)
		if title == "" {
			return nil, fmt.Errorf("prompt snippet %d requires a title", i+1)
		}
		if utf8.RuneCountInString(title) > MaxPromptTitleRunes {
			return nil, fmt.Errorf("prompt snippet %d title exceeds %d characters", i+1, MaxPromptTitleRunes)
		}
		if !isPrintableSingleLine(title) {
			return nil, fmt.Errorf("prompt snippet %d title must be printable single-line text", i+1)
		}

		if strings.TrimSpace(s.Prompt) == "" {
			return nil, fmt.Errorf("prompt snippet %d requires prompt text", i+1)
		}
		if len(s.Prompt) > MaxPromptBytes {
			return nil, fmt.Errorf("prompt snippet %d prompt exceeds %d bytes", i+1, MaxPromptBytes)
		}
		if !isPrintableMultiline(s.Prompt) {
			return nil, errors.New("prompt text must be valid printable UTF-8")
		}

		agent := strings.TrimSpace(s.Agent)
		if len(agent) > 32 || !isPrintableSingleLine(agent) {
			return nil, fmt.Errorf("prompt snippet %d has an invalid agent", i+1)
		}
		mode := strings.TrimSpace(s.Mode)
		if len(mode) > 32 || !isPrintableSingleLine(mode) {
			return nil, fmt.Errorf("prompt snippet %d has an invalid mode", i+1)
		}

		out = append(out, PromptSnippet{
			ID:     id,
			Title:  title,
			Prompt: s.Prompt,
			Agent:  agent,
			Mode:   mode,
		})
	}
	return out, nil
}

func isPrintableSingleLine(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r == '\n' || r == '\r' || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func isPrintableMultiline(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
