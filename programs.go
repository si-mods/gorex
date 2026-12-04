package main

import (
	"bytes"
	"embed"
	"image"
	"image/png"
	"log"
	"path"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gorex/internal/rex"
)

//go:generate go run ./tools/genbrands
//go:embed assets/icons/*.svg assets/brands/*.svg resources/icon.png
var assets embed.FS

var (
	svgsMu sync.RWMutex
	svgs   = map[string]*ui.SVG{}

	appIconOnce sync.Once
	appIconSrc  ui.ImageSource
)

// appIcon is the app's icon, for the server card of the settings window:
// the same prism the iOS app carries. It is the squircle alone, the
// canvas's margin and shadow cropped off, so that it fills the tile.
func appIcon() ui.ImageSource {
	appIconOnce.Do(func() {
		data, err := assets.ReadFile("resources/icon.png")
		if err != nil {
			log.Printf("gorex: reading resources/icon.png: %v", err)
			return
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			log.Printf("gorex: decoding resources/icon.png: %v", err)
			return
		}
		appIconSrc = ui.NewBitmap(opaqueCrop(img))
	})
	return appIconSrc
}

// opaqueCrop is img without the rows and columns nothing is opaque on.
func opaqueCrop(img image.Image) image.Image {
	s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return img
	}
	b := img.Bounds()
	r := image.Rectangle{Min: b.Max, Max: b.Min}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a >= 0xfa00 {
				r.Min.X, r.Min.Y = min(r.Min.X, x), min(r.Min.Y, y)
				r.Max.X, r.Max.Y = max(r.Max.X, x+1), max(r.Max.Y, y+1)
			}
		}
	}
	if r.Empty() {
		return img
	}
	return s.SubImage(r)
}

// icon returns an embedded SVG: "x" from the icons, "brand:git" from the
// brands. Non-embedded brand marks are loaded on demand from the local disk
// cache or brandBaseURL, returning the terminal glyph until available.
func icon(name string) *ui.SVG {
	svgsMu.RLock()
	if s, ok := svgs[name]; ok {
		svgsMu.RUnlock()
		return s
	}
	svgsMu.RUnlock()

	file := "assets/icons/" + name + ".svg"
	b, isBrand := strings.CutPrefix(name, "brand:")
	if isBrand {
		file = "assets/brands/" + b + ".svg"
	}
	data, err := assets.ReadFile(file)
	if err != nil {
		if isBrand {
			return onDemandBrandIcon(b)
		}
		log.Printf("gorex: missing icon %q: %v", file, err)
		var fb *ui.SVG
		if name != "terminal" {
			fb = icon("terminal")
		}
		svgsMu.Lock()
		if len(svgs) < 512 {
			svgs[name] = fb
		}
		svgsMu.Unlock()
		return fb
	}
	s, err := ui.ParseSVG(data)
	if err != nil {
		log.Printf("gorex: parsing icon %q: %v", file, err)
		var fb *ui.SVG
		if name != "terminal" {
			fb = icon("terminal")
		}
		svgsMu.Lock()
		if len(svgs) < 512 {
			svgs[name] = fb
		}
		svgsMu.Unlock()
		return fb
	}
	svgsMu.Lock()
	svgs[name] = s
	svgsMu.Unlock()
	return s
}

// program is how a program shows: its name, its glyph in headers, and the
// tile of tabs.
type program struct {
	Name string
	// Glyph is the icon of the pane's header, in the color of the text.
	Glyph string
	// TileBg and TileFg color the tile of the program in tabs; TileBgGradient,
	// when set, fills the tile in place of TileBg; TileGlyph is the glyph on
	// it, Glyph when empty.
	TileBg, TileFg style.Color
	TileBgGradient *ui.LinearGradient
	TileGlyph      string
	// TileBorder outlines light tiles.
	TileBorder bool
	// Shell is a shell at its prompt.
	Shell bool
	// Icon is a custom icon reported by the program (OSC 7502).
	Icon *rex.ProgramIcon
}

var (
	shellTile = program{Glyph: "square-terminal", TileGlyph: "terminal", TileBg: style.Hex("#1d2420"), TileFg: style.Hex("#5fd38d"), Shell: true}

	ompTileGradient = ui.LinearGradient{
		Angle: 126,
		Stops: []ui.GradientStop{
			{Color: style.Hex("#ff35c4"), At: 0.10},
			{Color: style.Hex("#a747ff"), At: 0.66},
			{Color: style.Hex("#7098f9"), At: 1.00},
		},
	}

	programs = func() map[string]program {
		m := map[string]program{
			"codex":     {Name: "Codex", Glyph: "brand:openai", TileBg: style.Hex("#f7f7f7"), TileFg: style.Hex("#1a1a1a"), TileBorder: true},
			"claude":    {Name: "Claude Code", Glyph: "brand:claude", TileBg: style.Hex("#d97757"), TileFg: style.Hex("#ffffff")},
			"agy":       {Name: "Antigravity", Glyph: "brand:antigravity", TileBg: style.Hex("#1a73e8"), TileFg: style.Hex("#ffffff")},
			"devin":     {Name: "Devin", Glyph: "brand:devin", TileBg: style.Hex("#111111"), TileFg: style.Hex("#ffffff")},
			"node":      {Name: "Node", Glyph: "node-hex", TileBg: style.Hex("#5fa04e"), TileFg: style.Hex("#ffffff"), TileGlyph: "brand:nodedotjs"},
			"bun":       {Name: "Bun", Glyph: "brand:bun", TileBg: style.Hex("#fbf0df"), TileFg: style.Hex("#3b2a20"), TileBorder: true},
			"deno":      {Name: "Deno", Glyph: "brand:deno", TileBg: style.Hex("#1b1b1b"), TileFg: style.Hex("#ffffff")},
			"python":    {Name: "Python", Glyph: "brand:python", TileBg: style.Hex("#3776ab"), TileFg: style.Hex("#ffd43b")},
			"lazygit":   {Name: "Git Changes", Glyph: "plus-minus-circle", TileBg: style.Hex("#3f8f4f"), TileFg: style.Hex("#ffffff"), TileGlyph: "diff"},
			"tig":       {Name: "Git Log", Glyph: "git-branch", TileBg: style.Hex("#f05032"), TileFg: style.Hex("#ffffff")},
			"git":       {Name: "Git", Glyph: "brand:git", TileBg: style.Hex("#f05032"), TileFg: style.Hex("#ffffff")},
			"vim":       {Name: "Vim", Glyph: "brand:vim", TileBg: style.Hex("#019733"), TileFg: style.Hex("#ffffff")},
			"nvim":      {Name: "Neovim", Glyph: "brand:neovim", TileBg: style.Hex("#2b7a3d"), TileFg: style.Hex("#ffffff")},
			"hx":        {Name: "Helix", Glyph: "brand:helix", TileBg: style.Hex("#281733"), TileFg: style.Hex("#c7a3f5")},
			"emacs":     {Name: "Emacs", Glyph: "brand:gnuemacs", TileBg: style.Hex("#7f5ab6"), TileFg: style.Hex("#ffffff")},
			"htop":      {Name: "Activity", Glyph: "activity", TileBg: style.Hex("#1f6f43"), TileFg: style.Hex("#a7f3c4")},
			"btop":      {Name: "Activity", Glyph: "activity", TileBg: style.Hex("#1f6f43"), TileFg: style.Hex("#a7f3c4")},
			"top":       {Name: "Activity", Glyph: "activity", TileBg: style.Hex("#1f6f43"), TileFg: style.Hex("#a7f3c4")},
			"ssh":       {Name: "SSH", Glyph: "globe", TileBg: style.Hex("#5b4bd6"), TileFg: style.Hex("#ffffff")},
			"mosh":      {Name: "Mosh", Glyph: "globe", TileBg: style.Hex("#5b4bd6"), TileFg: style.Hex("#ffffff")},
			"docker":    {Name: "Docker", Glyph: "brand:docker", TileBg: style.Hex("#2496ed"), TileFg: style.Hex("#ffffff")},
			"go":        {Name: "Go", Glyph: "brand:go", TileBg: style.Hex("#00add8"), TileFg: style.Hex("#ffffff")},
			"cargo":     {Name: "Cargo", Glyph: "brand:rust", TileBg: style.Hex("#2b2b2b"), TileFg: style.Hex("#f4a261")},
			"rustc":     {Name: "Rust", Glyph: "brand:rust", TileBg: style.Hex("#2b2b2b"), TileFg: style.Hex("#f4a261")},
			"npm":       {Name: "npm", Glyph: "brand:npm", TileBg: style.Hex("#cb3837"), TileFg: style.Hex("#ffffff")},
			"pnpm":      {Name: "pnpm", Glyph: "brand:pnpm", TileBg: style.Hex("#f69220"), TileFg: style.Hex("#ffffff")},
			"yarn":      {Name: "Yarn", Glyph: "brand:yarn", TileBg: style.Hex("#2c8ebb"), TileFg: style.Hex("#ffffff")},
			"ruby":      {Name: "Ruby", Glyph: "brand:ruby", TileBg: style.Hex("#cc342d"), TileFg: style.Hex("#ffffff")},
			"irb":       {Name: "Ruby", Glyph: "brand:ruby", TileBg: style.Hex("#cc342d"), TileFg: style.Hex("#ffffff")},
			"lua":       {Name: "Lua", Glyph: "brand:lua", TileBg: style.Hex("#2c2d72"), TileFg: style.Hex("#ffffff")},
			"php":       {Name: "PHP", Glyph: "brand:php", TileBg: style.Hex("#777bb4"), TileFg: style.Hex("#ffffff")},
			"psql":      {Name: "PostgreSQL", Glyph: "brand:postgresql", TileBg: style.Hex("#336791"), TileFg: style.Hex("#ffffff")},
			"mysql":     {Name: "MySQL", Glyph: "brand:mysql", TileBg: style.Hex("#00758f"), TileFg: style.Hex("#ffffff")},
			"redis-cli": {Name: "Redis", Glyph: "brand:redis", TileBg: style.Hex("#d82c20"), TileFg: style.Hex("#ffffff")},
			"tmux":      {Name: "tmux", Glyph: "brand:tmux", TileBg: style.Hex("#1bb91f"), TileFg: style.Hex("#ffffff")},
			"make":      {Name: "Make", Glyph: "cpu", TileBg: style.Hex("#6b7280"), TileFg: style.Hex("#ffffff")},
			"swift":     {Name: "Swift", Glyph: "brand:swift", TileBg: style.Hex("#f05138"), TileFg: style.Hex("#ffffff")},
			"kotlin":    {Name: "Kotlin", Glyph: "brand:kotlin", TileBg: style.Hex("#7f52ff"), TileFg: style.Hex("#ffffff")},
			// omp's glyph is that of its site's favicon (omp.sh/favicon.svg), as one path;
			// its tile gradient matches Rex's block-glyph-omp tile.
			"omp": {Name: "omp", Glyph: "brand:omp", TileBg: style.Hex("#ff35c4"), TileFg: style.Hex("#ffffff"), TileBgGradient: &ompTileGradient},
			// Windows shells: at their prompt they show as shells (Shell), with their own tile.
			"pwsh":       {Name: "PowerShell", Glyph: "brand:powershell", TileBg: style.Hex("#5391fe"), TileFg: style.Hex("#ffffff"), Shell: true},
			"powershell": {Name: "PowerShell", Glyph: "brand:powershell", TileBg: style.Hex("#5391fe"), TileFg: style.Hex("#ffffff"), Shell: true},
			"cmd":        {Name: "Command Prompt", Glyph: "square-terminal", TileGlyph: "terminal", TileBg: style.Hex("#0c0c0c"), TileFg: style.Hex("#cccccc"), Shell: true},
		}
		m["python3"] = m["python"]
		m["ipython"] = m["python"]
		m["view"] = m["vim"]
		m["vi"] = m["vim"]
		m["less"] = program{Name: "Pager", Glyph: "file-code", TileBg: style.Hex("#475569"), TileFg: style.Hex("#ffffff")}
		m["man"] = m["less"]
		// Claude Code reports itself as claude-code in the status protocol.
		m["claude-code"] = m["claude"]
		m["antigravity"] = m["agy"]
		m["antigravity-cli"] = m["agy"]
		registerRexBrands(m)
		return m
	}()

	shells = map[string]bool{"zsh": true, "bash": true, "fish": true, "sh": true, "dash": true, "nu": true, "pwsh": true, "elvish": true, "xonsh": true, "tcsh": true, "csh": true, "ksh": true,
		"cmd": true, "powershell": true}
)

// programOf returns how a program shows, by the name of its process.
func programOf(name string) program {
	name = strings.TrimPrefix(path.Base(name), "-")
	lower := strings.ToLower(name)
	if p, ok := programs[lower]; ok {
		return p
	}
	if rex.IsVersionedPython(lower) {
		return programs["python"]
	}
	if shells[name] {
		p := shellTile
		p.Name = name
		return p
	}
	// Any other program: its own name, on a tile of a color of its own.
	p := program{Name: name, Glyph: "square-terminal", TileGlyph: "terminal", TileFg: style.Hex("#ffffff")}
	p.TileBg = hashColor(name)
	return p
}

// hashColor picks a color for a name, the same every time.
func hashColor(s string) style.Color {
	palette := []string{"#6d5bd0", "#2f80ed", "#0f9d8a", "#d9822b", "#c2417d", "#3a7d44", "#8a5a44", "#4e5d94"}
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return style.Hex(palette[h%uint32(len(palette))])
}
