package layout

import (
	"strings"
	"testing"
)

func TestProjectIcons(t *testing.T) {
	if !IsValidProjectIcon("") || !IsValidProjectIcon("folder") || !IsValidProjectIcon("terminal") {
		t.Fatal("expected empty, folder, and terminal to be valid project icons")
	}
	if IsValidProjectIcon("not-a-real-icon") {
		t.Fatal("expected unknown icon name to be rejected")
	}
	if got := NormalizeProjectIcon("folder"); got != "" {
		t.Fatalf("NormalizeProjectIcon(folder) = %q, want empty", got)
	}
	if got := NormalizeProjectIcon(" terminal "); got != "terminal" {
		t.Fatalf("NormalizeProjectIcon(terminal) = %q, want terminal", got)
	}
}

func TestValidatePromptSnippets(t *testing.T) {
	got, err := ValidatePromptSnippets([]PromptSnippet{
		{Title: "  Overnight Goal ", Prompt: "/goal finish tests\nwith details\tnow", Agent: "claude"},
		{ID: "custom-1", Title: "Loop", Prompt: "/loop check build"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2", len(got))
	}
	if got[0].ID == "" {
		t.Fatal("expected auto-assigned ID")
	}
	if got[0].Title != "Overnight Goal" || got[0].Agent != "claude" {
		t.Fatalf("unexpected normalized snippet: %+v", got[0])
	}
	if got[1].ID != "custom-1" {
		t.Fatalf("expected preserved ID custom-1, got %q", got[1].ID)
	}

	cases := []struct {
		name string
		in   []PromptSnippet
	}{
		{"duplicate id", []PromptSnippet{{ID: "a", Title: "One", Prompt: "x"}, {ID: "a", Title: "Two", Prompt: "y"}}},
		{"empty title", []PromptSnippet{{Title: "  ", Prompt: "x"}}},
		{"long title", []PromptSnippet{{Title: strings.Repeat("a", MaxPromptTitleRunes+1), Prompt: "x"}}},
		{"empty prompt", []PromptSnippet{{Title: "One", Prompt: "   "}}},
		{"long prompt", []PromptSnippet{{Title: "One", Prompt: strings.Repeat("x", MaxPromptBytes+1)}}},
		{"control char in prompt", []PromptSnippet{{Title: "One", Prompt: "hi\x00there"}}},
		{"newline in title", []PromptSnippet{{Title: "One\nTwo", Prompt: "x"}}},
	}
	for _, tc := range cases {
		if _, err := ValidatePromptSnippets(tc.in); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	tooMany := make([]PromptSnippet, MaxProjectPrompts+1)
	for i := range tooMany {
		tooMany[i] = PromptSnippet{Title: "Item", Prompt: "/goal"}
	}
	if _, err := ValidatePromptSnippets(tooMany); err == nil {
		t.Fatal("expected error when exceeding MaxProjectPrompts")
	}
}
