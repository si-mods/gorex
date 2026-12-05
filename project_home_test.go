package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

func TestProjectHomeFlow(t *testing.T) {
	a, tt := newTestApp(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{TabPlacement: "left"}

	dir := appTempDir(t, a)
	setProjectHome(t, a, tt, "", dir)
	a.st.agents = []rex.AgentInfo{
		{ID: "claude", Name: "Claude Code", Command: []string{"claude"}},
		{ID: "codex", Name: "Codex", Command: []string{"codex"}},
	}

	var gotOpt rex.DelegateOptions
	delegateCalls := 0
	a.delegateFn = func(_ *hostConn, opt rex.DelegateOptions) (rex.DelegateResult, error) {
		delegateCalls++
		gotOpt = opt
		return rex.DelegateResult{Session: "sid-new", Agent: opt.Agent, Status: "running"}, nil
	}

	tt.Frame()

	// Open Project Home from the sidebar's explicit Home button.
	tt.Click(locales.ProjectHome())
	tt.Frame()
	if a.homeProject != a.ws {
		t.Fatalf("expected homeProject to be active workspace, got %v", a.homeProject)
	}
	if _, ok := tt.Find(locales.ProjectPromptsEmpty()); !ok {
		t.Fatalf("expected empty prompt state on Project Home; texts %q", tt.Texts())
	}

	// Change project icon via the Project Home icon picker.
	tt.Click(locales.ProjectIcon())
	tt.Frame()
	if !a.homeIconPicker {
		t.Fatal("expected icon picker to open")
	}
	tt.Click(projectIconLabel("terminal"))
	tt.Frame()
	if a.ws.Icon != "terminal" {
		t.Fatalf("w.Icon = %q, want terminal", a.ws.Icon)
	}
	if a.homeIconPicker {
		t.Fatal("expected icon picker to close after choosing an icon")
	}

	// Create a new prompt snippet via the inline editor.
	tt.Click(locales.ProjectPromptAdd())
	tt.Frame()
	if !a.promptEdit.open {
		t.Fatal("expected prompt editor to open")
	}
	a.promptEdit.title = "Overnight Goal"
	a.promptEdit.body = "/goal ship project home"
	tt.Frame()
	tt.Click(locales.ProjectPromptAgentLabel() + ": Codex")
	tt.Frame()
	tt.Click(locales.ProjectPromptSave())
	tt.Frame()

	if len(a.ws.Prompts) != 1 {
		t.Fatalf("len(w.Prompts) = %d, want 1", len(a.ws.Prompts))
	}
	if a.ws.Prompts[0].Title != "Overnight Goal" || a.ws.Prompts[0].Agent != "codex" {
		t.Fatalf("unexpected saved snippet: %+v", a.ws.Prompts[0])
	}

	// Edit the snippet.
	tt.Click(locales.ProjectPromptEdit())
	tt.Frame()
	a.promptEdit.title = "Loop Check"
	a.promptEdit.body = "/loop check ci"
	tt.Frame()
	tt.Click(locales.ProjectPromptSave())
	tt.Frame()
	if a.ws.Prompts[0].Title != "Loop Check" || a.ws.Prompts[0].Prompt != "/loop check ci" {
		t.Fatalf("unexpected edited snippet: %+v", a.ws.Prompts[0])
	}

	// Dispatch the snippet in one click.
	tt.Click(locales.ProjectPromptDispatch())
	tt.Frame()
	if delegateCalls != 1 {
		t.Fatalf("delegateCalls = %d, want 1", delegateCalls)
	}
	if gotOpt.Agent != "codex" || gotOpt.Dir != dir || gotOpt.Prompt != "/loop check ci" || !gotOpt.Async || !gotOpt.Keep {
		t.Fatalf("unexpected DelegateOptions: %+v", gotOpt)
	}
	if a.homeProject != nil {
		t.Fatal("expected Project Home to close after dispatch")
	}

	// Re-open Project Home and delete the snippet.
	a.openProjectHome(a.ws)
	tt.Frame()
	tt.Click(locales.ProjectPromptDelete())
	tt.Frame()
	if len(a.ws.Prompts) != 0 {
		t.Fatalf("expected snippet to be deleted, remaining %+v", a.ws.Prompts)
	}
}

func TestProjectHomeNoAgentToast(t *testing.T) {
	a, tt := newTestApp(t)
	dir := appTempDir(t, a)
	setProjectHome(t, a, tt, "", dir)
	a.st.agents = nil
	a.ws.Prompts = []layout.PromptSnippet{{ID: "p1", Title: "Goal", Prompt: "/goal test"}}
	a.openProjectHome(a.ws)
	tt.Frame()

	tt.Click(locales.ProjectPromptDispatch())
	tt.Frame()
	if a.toast.text() != locales.ProjectPromptNoAgent() {
		t.Fatalf("toast = %q, want %q", a.toast.text(), locales.ProjectPromptNoAgent())
	}
	if a.homeProject == nil {
		t.Fatal("expected Project Home to stay open when no agent is installed")
	}
}

func TestProjectHomeOfflinePreservesDraftAndToasts(t *testing.T) {
	a, tt := newTestApp(t)
	offlineHost := &hostConn{savedHost: savedHost{ID: "remote-1", Alias: "alice-laptop"}}
	w := &Workspace{
		ID:      "ws-remote",
		Name:    "remote-proj",
		Dir:     "/work/remote-proj",
		host:    offlineHost,
		Prompts: []layout.PromptSnippet{{ID: "p1", Title: "Goal", Prompt: "/goal test"}},
	}
	a.homeProject = w
	a.promptEdit = promptEditor{open: true, title: "Draft", body: "/loop keep me"}
	tt.Frame()

	a.savePromptEdit(w)
	if !a.promptEdit.open || a.promptEdit.title != "Draft" || a.promptEdit.body != "/loop keep me" {
		t.Fatalf("expected offline save to preserve unsaved draft, got %+v", a.promptEdit)
	}
	if a.promptEdit.errText == "" || a.toast.text() == "" {
		t.Fatalf("expected offline error text and toast, got err=%q toast=%q", a.promptEdit.errText, a.toast.text())
	}

	a.toast = toastSlot{}
	a.dispatchProjectPrompt(w, w.Prompts[0])
	if a.toast.text() != locales.ProjectsOffline("alice-laptop") {
		t.Fatalf("offline dispatch toast = %q, want %q", a.toast.text(), locales.ProjectsOffline("alice-laptop"))
	}
}

func TestProjectHomeClosesOnNewProjectTab(t *testing.T) {
	a, tt := newTestApp(t)
	dir := appTempDir(t, a)
	setProjectHome(t, a, tt, "", dir)
	a.openProjectHome(a.ws)
	tt.Frame()
	if a.homeProject != a.ws {
		t.Fatal("expected Project Home to be open")
	}
	a.newProjectTab()
	tt.Frame()
	if a.homeProject != nil {
		t.Fatal("expected newProjectTab to close Project Home")
	}
}

func TestProjectHomePromptFieldIsMultilineTextArea(t *testing.T) {
	a, tt := newTestApp(t)
	dir := appTempDir(t, a)
	setProjectHome(t, a, tt, "", dir)
	a.openProjectHome(a.ws)
	a.startNewPrompt()
	tt.Frame()

	ed, ok := tt.AccessByRole(ui.RoleTextField, locales.ProjectPromptBodyLabel())
	if !ok || !ed.Multiline {
		t.Fatalf("expected multiline RoleTextField %q, got ok=%v %+v", locales.ProjectPromptBodyLabel(), ok, ed)
	}
	tt.ClickAt(ui.Point{X: ed.Bounds.X + 10, Y: ed.Bounds.Y + 10})
	tt.Type("line1")
	tt.Key(0, ui.KeyEnter)
	tt.Type("line2")
	tt.Frame()

	if a.promptEdit.body != "line1\nline2" {
		t.Fatalf("prompt body = %q, want %q (multiline TextArea)", a.promptEdit.body, "line1\nline2")
	}
}
