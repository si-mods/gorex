package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestDesignTokens checks DESIGN.md's layers in the root package's source:
// a type size, a radius or a shadow is a token from tokens.go, and spacing
// is a literal on the 2px grid (0, 2, 4, 6, 8, 10, 12, 14, 16, 20, 24, 32).
// Terminal-relative sizes and row heights keep their own rules.
func TestDesignTokens(t *testing.T) {
	grid := map[float64]bool{
		0: true, 2: true, 4: true, 6: true, 8: true, 10: true,
		12: true, 14: true, 16: true, 20: true, 24: true, 32: true,
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		// The pane's own shadows and insets, part of its drawing, are not
		// tokens: DESIGN.md, Spacing and Shadows, "Not on panes". The
		// insets size the terminal's grid.
		exempt := map[string]bool{"paneCard": true, "floatCell": true}
		// Color-system definitions and brand/program data files hold color
		// literals by design (DESIGN.md, Colors).
		colorLiteralFiles := map[string]bool{
			"style.go":           true,
			"tokens.go":          true,
			"space.go":           true,
			"programs.go":        true,
			"programs_brands.go": true,
			"program_icon.go":    true,
		}
		// Existing non-token chrome/shader/QR color literals that predate the
		// color-literal check. New UI code must use k.* tokens or inkOnFill.
		colorLiteralExempt := map[string]bool{
			"agenthighlight.go:drawAgentTileMark": true,
			"dim.go:PaintEffect":                  true,
			"extpane.go:packProgram":              true,
			"floatview.go:floatCell":              true,
			"hostqr.go:pairQRCode":                true,
			"notify.go:drawTileImage":             true,
			"panekind.go:":                        true,
			"settingsview.go:":                    true,
			"spaces.go:colorDot":                  true,
			"tabs.go:drawDoneDotOffset":           true,
			"tabs.go:drawTile":                    true,
			"view.go:":                            true,
			"view.go:windowControls":              true,
			"workspaceview.go:dangerButton":       true,
		}
		var enclosing string
		var fnDepth int
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				if fnDepth > 0 {
					fnDepth--
					if fnDepth == 0 {
						enclosing = ""
					}
				}
				return true
			}
			if fn, ok := n.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
				fnDepth = 1
				return true
			}
			if fnDepth > 0 {
				fnDepth++
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pos := fset.Position(call.Pos())
			at := func() string { return pos.String() }
			var num func(ast.Expr) (float64, bool)
			num = func(e ast.Expr) (float64, bool) {
				switch v := e.(type) {
				case *ast.BasicLit:
					if v.Kind == token.INT || v.Kind == token.FLOAT {
						x, err := strconv.ParseFloat(v.Value, 64)
						return x, err == nil
					}
				case *ast.UnaryExpr:
					if v.Op == token.SUB {
						if x, ok := num(v.X); ok {
							return -x, true
						}
					}
				case *ast.ParenExpr:
					return num(v.X)
				case *ast.BinaryExpr:
					// A literal worked out, as 30 / 2.6, is a literal too.
					x, okx := num(v.X)
					y, oky := num(v.Y)
					if !okx || !oky {
						break
					}
					switch v.Op {
					case token.ADD:
						return x + y, true
					case token.SUB:
						return x - y, true
					case token.MUL:
						return x * y, true
					case token.QUO:
						if y != 0 {
							return x / y, true
						}
					}
				}
				return 0, false
			}
			switch name := sel.Sel.Name; {
			case name == "Hex" || name == "RGB" || name == "RGBA":
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != "ui" {
					break
				}
				if colorLiteralFiles[path] || colorLiteralExempt[path+":"+enclosing] {
					break
				}
				if name == "Hex" && len(call.Args) == 1 {
					if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						t.Errorf("%s: ui.Hex(%s) is a color literal, not a token from colors (style.go) or inkOnFill", at(), lit.Value)
					}
				}
				if (name == "RGB" && len(call.Args) == 3) || (name == "RGBA" && len(call.Args) == 4) {
					allLit := true
					for _, a := range call.Args[:3] {
						if _, ok := num(a); !ok {
							allLit = false
						}
					}
					if allLit {
						t.Errorf("%s: ui.%s(...) is a color literal, not a token from colors (style.go) or inkOnFill", at(), name)
					}
				}
			case name == "FontSize":
				if x, ok := num(call.Args[0]); ok && x != 0 {
					t.Errorf("%s: FontSize(%v) is a literal, not a token from tokens.go", at(), x)
				}
			case name == "Radius":
				if x, ok := num(call.Args[0]); ok {
					t.Errorf("%s: Radius(%v) is a literal, not a token from tokens.go", at(), x)
				}
			case name == "radius":
				if path != "tokens.go" && path != "style.go" && len(call.Args) == 1 {
					if x, ok := num(call.Args[0]); ok {
						t.Errorf("%s: radius(%v) is a literal, not a token from tokens.go", at(), x)
					}
				}
			case name == "Gap" || strings.HasPrefix(name, "Padding") || strings.HasPrefix(name, "Margin"):
				for _, a := range call.Args {
					if x, ok := num(a); ok && !grid[math.Abs(x)] && !exempt[enclosing] {
						t.Errorf("%s: %s(%v) is off the spacing grid", at(), name, x)
					}
				}
			case name == "Shadow":
				if path == "tokens.go" || path == "glass.go" || exempt[enclosing] {
					break
				}
				if len(call.Args) >= 4 {
					lits := true
					for _, a := range call.Args[:4] {
						if _, ok := num(a); !ok {
							lits = false
						}
					}
					if lits {
						t.Errorf("%s: Shadow's geometry is literal, not a token from tokens.go", at())
					}
				}
			}
			return true
		})
		if path != "tokens.go" {
			bareRadii(t, fset, f)
		}
	}
}

// radiusTokens are tokens.go's radius tokens, which UI code takes through
// k.radius so that a theme's metrics.radius scales them
// (docs/DSK-012-theme-shaders.md, Metrics).
var radiusTokens = map[string]bool{
	"radiusXS": true, "radiusS": true, "radiusM": true, "radiusL": true, "radiusXL": true, "radiusXXL": true, "radiusTile": true,
}

// bareRadii fails on a radius token in f that is not the argument of a
// .radius call, a constant that names one aside, and on a call of capsule
// that is not k.capsule.
func bareRadii(t *testing.T, fset *token.FileSet, f *ast.File) {
	t.Helper()
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		parent := ast.Node(nil)
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		stack = append(stack, n)
		switch v := n.(type) {
		case *ast.ValueSpec:
			if d, ok := parent.(*ast.GenDecl); ok && d.Tok == token.CONST {
				stack = stack[:len(stack)-1] // f(nil) does not follow a false
				return false                 // a constant that names a token, as paletteR
			}
		case *ast.Ident:
			if !radiusTokens[v.Name] {
				return true
			}
			if call, ok := parent.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "radius" {
					return true
				}
			}
			t.Errorf("%s: bare %s, not k.radius(%s)", fset.Position(v.Pos()), v.Name, v.Name)
		case *ast.CallExpr:
			if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "capsule" {
				t.Errorf("%s: capsule(...), not k.capsule(...)", fset.Position(v.Pos()))
			}
		}
		return true
	})
}
