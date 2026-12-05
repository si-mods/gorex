package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestNoNewRootInit forbids package-level init() functions in package main so
// initialization stays explicit and cycle-free.
func TestNoNewRootInit(t *testing.T) {
	allowed := map[string]bool{}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if allowed[name] {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && fn.Name.Name == "init" {
				t.Errorf("%s: new package-level init() is forbidden in package main", name)
			}
		}
	}
}

// TestNoInternalInit forbids new package-level init() functions in internal/*
// production code beyond the existing baseline so initialization stays explicit.
func TestNoInternalInit(t *testing.T) {
	allowed := map[string]bool{
		"internal/rex/ownrelay.go": true,
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir("internal", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(path)
		if d.IsDir() || !strings.HasSuffix(slash, ".go") || strings.HasSuffix(slash, "_test.go") || allowed[slash] {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && fn.Name.Name == "init" {
				t.Errorf("%s: package-level init() is forbidden in internal/", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestNoNewRootPanic forbids panic() calls in package main production files so
// runtime paths log and recover gracefully instead of crashing the app.
func TestNoNewRootPanic(t *testing.T) {
	allowed := map[string]bool{}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || allowed[name] {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "panic" {
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d: new panic() is forbidden in package main; return or log errors instead", name, pos.Line)
			}
			return true
		})
	}
}

// TestWorkflowsTargetFork enforces CLAUDE.md: CI/release workflows must not
// reference upstream egoist/gorex.
func TestWorkflowsTargetFork(t *testing.T) {
	files, err := filepath.Glob(".github/workflows/*.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "egoist/gorex") {
			t.Errorf("%s: must not reference upstream egoist/gorex", path)
		}
	}
}

var excuseCommentRe = regexp.MustCompile(`(?i)(//\s*nolint\b|@ts-(?:ignore|expect-error|nocheck)\b|eslint-disable\b|\b(?:TODO|FIXME|XXX)\b|\b(?:workaround|hack)\b)`)

// TestNoExcuseComments forbids inline lint/type suppressions and shortcut
// excuse comments (TODO/FIXME/XXX/workaround/hack) across Go, TypeScript, and
// Swift sources so shortcuts are fixed rather than normalized.
func TestNoExcuseComments(t *testing.T) {
	skipDirs := map[string]bool{
		".git": true, ".claude": true, ".mygo": true,
		"build": true, "node_modules": true,
	}
	skipFiles := map[string]bool{
		"rules_test.go":          true,
		"locales/catalog_gen.go": true,
		"web/src/locales.gen.ts": true,
	}
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(path)
		if d.IsDir() {
			if skipDirs[d.Name()] || slash == "web/dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if skipFiles[slash] {
			return nil
		}
		switch filepath.Ext(slash) {
		case ".go":
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				return err
			}
			for _, cg := range f.Comments {
				for _, c := range cg.List {
					if m := excuseCommentRe.FindString(c.Text); m != "" {
						pos := fset.Position(c.Pos())
						t.Errorf("%s:%d: forbidden excuse/suppression comment %q", slash, pos.Line, m)
					}
				}
			}
		case ".ts", ".swift":
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(data), "\n") {
				trimmed := strings.TrimSpace(line)
				if !strings.HasPrefix(trimmed, "//") && !strings.HasPrefix(trimmed, "/*") && !strings.HasPrefix(trimmed, "*") {
					continue
				}
				if m := excuseCommentRe.FindString(trimmed); m != "" {
					t.Errorf("%s:%d: forbidden excuse/suppression comment %q", slash, i+1, m)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func validateIOSCatalog(path string, data []byte) ([]string, error) {
	var cat struct {
		SourceLanguage string `json:"sourceLanguage"`
		Strings        map[string]struct {
			ExtractionState string                     `json:"extractionState"`
			ShouldTranslate *bool                      `json:"shouldTranslate"`
			Localizations   map[string]json.RawMessage `json:"localizations"`
		} `json:"strings"`
	}
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", path, err)
	}
	var errs []string
	if cat.SourceLanguage != "en" {
		errs = append(errs, fmt.Sprintf("%s: sourceLanguage = %q, want \"en\"", path, cat.SourceLanguage))
	}
	if len(cat.Strings) == 0 {
		errs = append(errs, fmt.Sprintf("%s: empty strings catalog", path))
	}
	for key, entry := range cat.Strings {
		if entry.ExtractionState == "stale" {
			errs = append(errs, fmt.Sprintf("%s: key %q has stale extractionState", path, key))
		}
		if strings.Contains(key, "...") {
			errs = append(errs, fmt.Sprintf("%s: key %q uses ASCII '...' instead of '…'", path, key))
		}
		if key != "" && (entry.ShouldTranslate == nil || *entry.ShouldTranslate) {
			rawZh, ok := entry.Localizations["zh-Hans"]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: key %q missing zh-Hans localization", path, key))
			} else {
				var loc struct {
					StringUnit *struct {
						State string `json:"state"`
						Value string `json:"value"`
					} `json:"stringUnit"`
				}
				if json.Unmarshal(rawZh, &loc) == nil && loc.StringUnit != nil {
					if loc.StringUnit.State != "translated" {
						errs = append(errs, fmt.Sprintf("%s: key %q (zh-Hans) state = %q, want \"translated\"", path, key, loc.StringUnit.State))
					}
					if strings.TrimSpace(loc.StringUnit.Value) == "" {
						errs = append(errs, fmt.Sprintf("%s: key %q (zh-Hans) has empty translation value", path, key))
					}
				}
			}
		}
		for lang, raw := range entry.Localizations {
			if strings.Contains(string(raw), "...") {
				errs = append(errs, fmt.Sprintf("%s: key %q (%s) uses ASCII '...' instead of '…'", path, key, lang))
			}
		}
	}
	slices.Sort(errs)
	return errs, nil
}

// TestIOSCatalogIntegrity validates iOS string catalogs without requiring
// xcodebuild: valid JSON, English source language, zh-Hans parity for
// translatable entries, and typographical ellipsis ('…' instead of '...').
func TestIOSCatalogIntegrity(t *testing.T) {
	for _, path := range []string{
		"ios/GoRex/Localizable.xcstrings",
		"ios/GoRex/InfoPlist.xcstrings",
		"ios/GoRexWidgets/Localizable.xcstrings",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		errs, err := validateIOSCatalog(path, data)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range errs {
			t.Error(e)
		}
	}
}

func TestValidateIOSCatalogViolations(t *testing.T) {
	if _, err := validateIOSCatalog("bad.xcstrings", []byte("{not json")); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	bad := []byte(`{
		"sourceLanguage": "fr",
		"strings": {
			"Copy...": {
				"localizations": {
					"zh-Hans": {"stringUnit": {"state": "translated", "value": "复制"}}
				}
			},
			"Untranslated": {},
			"BadZh": {
				"localizations": {
					"zh-Hans": {"stringUnit": {"state": "translated", "value": "等待中..."}}
				}
			},
			"StaleKey": {
				"extractionState": "stale",
				"localizations": {
					"zh-Hans": {"stringUnit": {"state": "translated", "value": "旧"}}
				}
			},
			"NeedsReview": {
				"localizations": {
					"zh-Hans": {"stringUnit": {"state": "needs_review", "value": "   "}}
				}
			},
			"BrandLiteral": {
				"shouldTranslate": false
			}
		}
	}`)
	errs, err := validateIOSCatalog("test.xcstrings", bad)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(errs, "\n")
	for _, want := range []string{
		`sourceLanguage = "fr", want "en"`,
		`key "Copy..." uses ASCII '...'`,
		`key "Untranslated" missing zh-Hans localization`,
		`key "BadZh" (zh-Hans) uses ASCII '...'`,
		`key "StaleKey" has stale extractionState`,
		`key "NeedsReview" (zh-Hans) state = "needs_review", want "translated"`,
		`key "NeedsReview" (zh-Hans) has empty translation value`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing expected violation %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "BrandLiteral") {
		t.Errorf("shouldTranslate=false entry must not require zh-Hans:\n%s", got)
	}
}

// TestComponentizedControls enforces that text inputs and buttons in package
// main go through GoRex's canonical UI components rather than ad-hoc raw
// widgets or hand-rolled RoleButton elements:
//  1. ui.TextInput / ui.TextInputBase are only called in fields.go.
//  2. ui.Button / ui.PrimaryButton never use a Unicode glyph as an icon label.
//  3. ui.RoleButton is only used in canonical button components and an
//     explicit allowlist of non-button rows/pickers/swatches.
//  4. view.go applies widgetTheme (not menuTheme) so main-window widgets take
//     GoRex's theme.
func TestComponentizedControls(t *testing.T) {
	roleButtonAllowed := map[string]bool{
		// Canonical button components and platform window controls.
		"view.go:drawIconButtonBox":     true,
		"view.go:linkButton":            true,
		"view.go:chipButton":            true,
		"view.go:windowControls":        true,
		"workspaceview.go:dangerButton": true,
		// Intentional non-button interactive rows, header pickers, and swatches.
		"projectpicker.go:projectPicker":       true,
		"projects_sidebar.go:projectRow":       true,
		"projects_sidebar.go:projectNewTabRow": true,
		"spaces.go:spacePicker":                true,
		"spaces.go:spaceEditRow":               true,
		"sidebar.go:spaceTabWithAgent":         true,
		"inbox.go:inboxRow":                    true,
		"settingsview.go:themeSettings":        true,
	}
	unicodeButtonGlyphs := map[string]bool{
		"×": true, "✕": true, "↑": true, "↓": true, "←": true, "→": true,
		"✓": true, "⌄": true, "+": true, "−": true, "-": true,
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	viewUsesWidgetTheme := false
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		var enclosing string
		ast.Inspect(f, func(n ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
				return true
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			pos := fset.Position(call.Pos())
			// Check view.go theme call.
			if name == "view.go" {
				if id, ok := call.Fun.(*ast.Ident); ok {
					switch id.Name {
					case "widgetTheme":
						viewUsesWidgetTheme = true
					case "menuTheme":
						t.Errorf("%s:%d: main window must use widgetTheme, not menuTheme", name, pos.Line)
					}
				}
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			// 1. Raw ui.TextInput / ui.TextInputBase outside fields.go.
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "ui" {
				if (sel.Sel.Name == "TextInput" || sel.Sel.Name == "TextInputBase") && name != "fields.go" {
					t.Errorf("%s:%d: use textField/borderlessField from fields.go instead of raw ui.%s", name, pos.Line, sel.Sel.Name)
				}
				// 2. Unicode icon glyphs passed to ui.Button / ui.PrimaryButton.
				if (sel.Sel.Name == "Button" || sel.Sel.Name == "PrimaryButton") && len(call.Args) >= 2 {
					if lit, ok := call.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						s := strings.Trim(lit.Value, "\"`")
						if unicodeButtonGlyphs[s] {
							t.Errorf("%s:%d: use iconButton with an SVG from assets/icons instead of ui.%s with Unicode %q", name, pos.Line, sel.Sel.Name, s)
						}
					}
				}
			}
			// 3. Raw .Role(ui.RoleButton) outside canonical button components.
			if sel.Sel.Name == "Role" && len(call.Args) == 1 {
				if arg, ok := call.Args[0].(*ast.SelectorExpr); ok {
					if pkg, ok := arg.X.(*ast.Ident); ok && pkg.Name == "ui" && arg.Sel.Name == "RoleButton" {
						key := name + ":" + enclosing
						if !roleButtonAllowed[key] {
							t.Errorf("%s:%d: raw Role(ui.RoleButton) in %s; use ui.Button, iconButton, linkButton, or chipButton", name, pos.Line, key)
						}
					}
				}
			}
			return true
		})
	}
	if !viewUsesWidgetTheme {
		t.Error("view.go does not call widgetTheme")
	}
}

var (
	userHomePathRe = regexp.MustCompile(`(?:/Users/|C:\\\\Users\\\\|C:\\Users\\|C:/Users/)([A-Za-z0-9._-]+)(?:[/\\]|$)`)
	commentMdRefRe = regexp.MustCompile(`(?:docs/|\.agents/|\.claude/|ios/|web/)[A-Za-z0-9_./-]+\.md\b|\b(?:AGENTS|CLAUDE|DESIGN|REVIEW)\.md\b`)
)

// TestNoRealUserPaths enforces the public-repo hygiene rule: home directory
// paths in tracked source, docs, skills and workflows must use neutral
// placeholder usernames rather than real local account names.
func TestNoRealUserPaths(t *testing.T) {
	allowedUsers := map[string]bool{
		"alice": true, "bob": true, "demo": true, "me": true,
		"user": true, "test": true, "example": true, "runner": true,
		"admin": true, "name": true, "you": true,
	}
	skipDirs := map[string]bool{
		".git": true, ".claude": true, ".mygo": true,
		"build": true, "node_modules": true,
	}
	skipFiles := map[string]bool{
		"CHANGELOG.md":               true,
		"ios/THIRD_PARTY_NOTICES.md": true,
		"rules_test.go":              true,
	}
	exts := map[string]bool{
		".go": true, ".swift": true, ".ts": true, ".tsx": true, ".js": true,
		".md": true, ".yml": true, ".yaml": true, ".sh": true, ".py": true, ".json": true,
	}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(path)
		if d.IsDir() {
			if skipDirs[d.Name()] || slash == "web/dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if skipFiles[slash] || !exts[strings.ToLower(filepath.Ext(slash))] {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, m := range userHomePathRe.FindAllStringSubmatch(line, -1) {
				u := m[1]
				if len(u) <= 1 || allowedUsers[strings.ToLower(u)] {
					continue
				}
				t.Errorf("%s:%d: non-placeholder user path %q; use a placeholder such as alice", slash, i+1, m[0])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestStateGoLineCap enforces that state.go stays under 4000 lines; new
// concerns belong in their own files.
func TestStateGoLineCap(t *testing.T) {
	data, err := os.ReadFile("state.go")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Count(string(data), "\n")
	if lines > 4000 {
		t.Errorf("state.go has %d lines (cap 4000); extract new behavior into its own file", lines)
	}
}

// TestCommentMarkdownLinksExist ensures every repo-relative *.md file named
// in a Go, Swift or TypeScript comment exists in the checkout.
func TestCommentMarkdownLinksExist(t *testing.T) {
	skipDirs := map[string]bool{
		".git": true, ".claude": true, ".mygo": true,
		"build": true, "node_modules": true,
	}
	skipFiles := map[string]bool{
		"rules_test.go":          true,
		"locales/catalog_gen.go": true,
		"web/src/locales.gen.ts": true,
	}
	fset := token.NewFileSet()
	checkComment := func(slash string, line int, text string) {
		for _, ref := range commentMdRefRe.FindAllString(text, -1) {
			if _, err := os.Stat(ref); err != nil {
				t.Errorf("%s:%d: comment references missing file %q", slash, line, ref)
			}
		}
	}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(path)
		if d.IsDir() {
			if skipDirs[d.Name()] || slash == "web/dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if skipFiles[slash] {
			return nil
		}
		switch filepath.Ext(slash) {
		case ".go":
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				return err
			}
			for _, cg := range f.Comments {
				for _, c := range cg.List {
					checkComment(slash, fset.Position(c.Pos()).Line, c.Text)
				}
			}
		case ".ts", ".swift":
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(data), "\n") {
				trimmed := strings.TrimSpace(line)
				if !strings.HasPrefix(trimmed, "//") && !strings.HasPrefix(trimmed, "/*") && !strings.HasPrefix(trimmed, "*") {
					continue
				}
				checkComment(slash, i+1, trimmed)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
