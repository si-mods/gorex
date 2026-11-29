import SwiftUI

// How programs show, without the app's views: shared with the widgets
// (GoRexWidgets).

extension Color {
    /// The desktop's dot of a program that waits for the user.
    static let attention = Color(UIColor { $0.userInterfaceStyle == .dark
        ? UIColor(red: 0xFB / 255, green: 0xBF / 255, blue: 0x24 / 255, alpha: 1)
        : UIColor(red: 0xF5 / 255, green: 0x9E / 255, blue: 0x0B / 255, alpha: 1) })
    /// Rex's dot of a program done that the user has not seen.
    static let done = Color(red: 0x7A / 255, green: 0xA0 / 255, blue: 0xC2 / 255)
}

/// Linear gradient fill for a program's tile, matching CSS/MyGo angle
/// degrees (clockwise from up).
struct TileGradient {
    var angleDegrees: Double
    var stops: [(rgb: UInt32, location: CGFloat)]

    var gradient: LinearGradient {
        let rad = angleDegrees * .pi / 180
        let dx = sin(rad), dy = -cos(rad)
        let half = (abs(dx) + abs(dy)) / 2
        return LinearGradient(
            stops: stops.map { .init(color: Color(rgb: $0.rgb), location: $0.location) },
            startPoint: UnitPoint(x: 0.5 - half * dx, y: 0.5 - half * dy),
            endPoint: UnitPoint(x: 0.5 + half * dx, y: 0.5 + half * dy)
        )
    }
}

/// How a program shows: its name and the tile of its windows, as GoRex's
/// programs.go has them.
struct Program {
    var name = ""
    /// glyph is the program's icon; tileGlyph the one on its tile, glyph
    /// when empty. "brand:x" is a mark of Brands.xcassets/Brands.
    var glyph: String
    var tileBg: UInt32
    var tileFg: UInt32
    var tileBgGradient: TileGradient?
    var tileGlyph = ""
    /// tileBorder outlines light tiles.
    var tileBorder = false
    /// shell is a shell at its prompt.
    var shell = false

    static let shellTile = Program(glyph: "square-terminal", tileBg: 0x1d2420, tileFg: 0x5fd38d, tileGlyph: "terminal", shell: true)

    static let programs: [String: Program] = {
        var p: [String: Program] = [
            "codex": .init(name: "Codex", glyph: "brand:openai", tileBg: 0xf7f7f7, tileFg: 0x1a1a1a, tileBorder: true),
            "claude": .init(name: "Claude Code", glyph: "brand:claude", tileBg: 0xd97757, tileFg: 0xffffff),
            "agy": .init(name: "Antigravity", glyph: "brand:antigravity", tileBg: 0x1a73e8, tileFg: 0xffffff),
            "devin": .init(name: "Devin", glyph: "brand:devin", tileBg: 0x111111, tileFg: 0xffffff),
            "node": .init(name: "Node", glyph: "node-hex", tileBg: 0x5fa04e, tileFg: 0xffffff, tileGlyph: "brand:nodedotjs"),
            "bun": .init(name: "Bun", glyph: "brand:bun", tileBg: 0xfbf0df, tileFg: 0x3b2a20, tileBorder: true),
            "deno": .init(name: "Deno", glyph: "brand:deno", tileBg: 0x1b1b1b, tileFg: 0xffffff),
            "python": .init(name: "Python", glyph: "brand:python", tileBg: 0x3776ab, tileFg: 0xffd43b),
            "lazygit": .init(name: "Git Changes", glyph: "plus-minus-circle", tileBg: 0x3f8f4f, tileFg: 0xffffff, tileGlyph: "diff"),
            "tig": .init(name: "Git Log", glyph: "git-branch", tileBg: 0xf05032, tileFg: 0xffffff),
            "git": .init(name: "Git", glyph: "brand:git", tileBg: 0xf05032, tileFg: 0xffffff),
            "vim": .init(name: "Vim", glyph: "brand:vim", tileBg: 0x019733, tileFg: 0xffffff),
            "nvim": .init(name: "Neovim", glyph: "brand:neovim", tileBg: 0x2b7a3d, tileFg: 0xffffff),
            "hx": .init(name: "Helix", glyph: "brand:helix", tileBg: 0x281733, tileFg: 0xc7a3f5),
            "emacs": .init(name: "Emacs", glyph: "brand:gnuemacs", tileBg: 0x7f5ab6, tileFg: 0xffffff),
            "htop": .init(name: "Activity", glyph: "activity", tileBg: 0x1f6f43, tileFg: 0xa7f3c4),
            "btop": .init(name: "Activity", glyph: "activity", tileBg: 0x1f6f43, tileFg: 0xa7f3c4),
            "top": .init(name: "Activity", glyph: "activity", tileBg: 0x1f6f43, tileFg: 0xa7f3c4),
            "ssh": .init(name: "SSH", glyph: "globe", tileBg: 0x5b4bd6, tileFg: 0xffffff),
            "mosh": .init(name: "Mosh", glyph: "globe", tileBg: 0x5b4bd6, tileFg: 0xffffff),
            "docker": .init(name: "Docker", glyph: "brand:docker", tileBg: 0x2496ed, tileFg: 0xffffff),
            "go": .init(name: "Go", glyph: "brand:go", tileBg: 0x00add8, tileFg: 0xffffff),
            "cargo": .init(name: "Cargo", glyph: "brand:rust", tileBg: 0x2b2b2b, tileFg: 0xf4a261),
            "rustc": .init(name: "Rust", glyph: "brand:rust", tileBg: 0x2b2b2b, tileFg: 0xf4a261),
            "npm": .init(name: "npm", glyph: "brand:npm", tileBg: 0xcb3837, tileFg: 0xffffff),
            "pnpm": .init(name: "pnpm", glyph: "brand:pnpm", tileBg: 0xf69220, tileFg: 0xffffff),
            "yarn": .init(name: "Yarn", glyph: "brand:yarn", tileBg: 0x2c8ebb, tileFg: 0xffffff),
            "ruby": .init(name: "Ruby", glyph: "brand:ruby", tileBg: 0xcc342d, tileFg: 0xffffff),
            "irb": .init(name: "Ruby", glyph: "brand:ruby", tileBg: 0xcc342d, tileFg: 0xffffff),
            "lua": .init(name: "Lua", glyph: "brand:lua", tileBg: 0x2c2d72, tileFg: 0xffffff),
            "php": .init(name: "PHP", glyph: "brand:php", tileBg: 0x777bb4, tileFg: 0xffffff),
            "psql": .init(name: "PostgreSQL", glyph: "brand:postgresql", tileBg: 0x336791, tileFg: 0xffffff),
            "mysql": .init(name: "MySQL", glyph: "brand:mysql", tileBg: 0x00758f, tileFg: 0xffffff),
            "redis-cli": .init(name: "Redis", glyph: "brand:redis", tileBg: 0xd82c20, tileFg: 0xffffff),
            "tmux": .init(name: "tmux", glyph: "brand:tmux", tileBg: 0x1bb91f, tileFg: 0xffffff),
            "make": .init(name: "Make", glyph: "cpu", tileBg: 0x6b7280, tileFg: 0xffffff),
            "swift": .init(name: "Swift", glyph: "brand:swift", tileBg: 0xf05138, tileFg: 0xffffff),
            "kotlin": .init(name: "Kotlin", glyph: "brand:kotlin", tileBg: 0x7f52ff, tileFg: 0xffffff),
            "omp": .init(
                name: "omp", glyph: "brand:omp", tileBg: 0xff35c4, tileFg: 0xffffff,
                tileBgGradient: .init(angleDegrees: 126, stops: [(0xff35c4, 0.10), (0xa747ff, 0.66), (0x7098f9, 1.00)])
            ),
            // Windows shells: at their prompt they show as shells, with their own tile.
            "pwsh": .init(name: "PowerShell", glyph: "brand:powershell", tileBg: 0x5391fe, tileFg: 0xffffff, shell: true),
            "powershell": .init(name: "PowerShell", glyph: "brand:powershell", tileBg: 0x5391fe, tileFg: 0xffffff, shell: true),
            "cmd": .init(name: "Command Prompt", glyph: "square-terminal", tileBg: 0x0c0c0c, tileFg: 0xcccccc, tileGlyph: "terminal", shell: true),
        ]
        p["python3"] = p["python"]
        p["ipython"] = p["python"]
        p["view"] = p["vim"]
        p["vi"] = p["vim"]
        p["less"] = .init(name: "Pager", glyph: "file-code", tileBg: 0x475569, tileFg: 0xffffff)
        p["man"] = p["less"]
        // Claude Code reports itself as claude-code in the status protocol.
        p["claude-code"] = p["claude"]
        p["antigravity"] = p["agy"]
        p["antigravity-cli"] = p["agy"]
        registerRexBrands(&p)
        return p
    }()

    static let shells: Set<String> = ["zsh", "bash", "fish", "sh", "dash", "nu", "pwsh", "elvish", "xonsh", "tcsh", "csh", "ksh", "cmd", "powershell"]

    /// The SF Symbols of the glyphs on tiles, as symbol.go maps them.
    static let symbols = [
        "activity": "waveform.path.ecg",
        "cpu": "cpu",
        "diff": "plus.forwardslash.minus",
        "file-code": "doc.text",
        "git-branch": "arrow.triangle.branch",
        "globe": "globe",
        "terminal": "terminal",
    ]

    private static func isVersionedPython(_ lower: String) -> Bool {
        guard lower.hasPrefix("python") else { return false }
        var rest = lower.dropFirst("python".count)
        if rest.last == "t" { rest = rest.dropLast() }
        guard let first = rest.first, first.isASCII && first.isNumber else { return false }
        return rest.allSatisfy { ($0.isASCII && $0.isNumber) || $0 == "." }
    }

    /// How a program shows, by the name of its process; none is the shell
    /// at its prompt.
    static func of(_ process: String?) -> Program {
        guard let process, !process.isEmpty else { return shellTile }
        var name = (process as NSString).lastPathComponent
        if name.hasPrefix("-") { name.removeFirst() }
        let lower = name.lowercased()
        if let p = programs[lower] { return p }
        if isVersionedPython(lower), let py = programs["python"] { return py }
        if shells.contains(name) {
            var p = shellTile
            p.name = name
            return p
        }
        // Any other program: its own name, on a tile of a color of its own.
        return Program(name: name, glyph: "square-terminal", tileBg: hashColor(name), tileFg: 0xffffff, tileGlyph: "terminal")
    }

    /// A color for a name, the same every time: FNV-1a over its bytes.
    static func hashColor(_ s: String) -> UInt32 {
        let palette: [UInt32] = [0x6d5bd0, 0x2f80ed, 0x0f9d8a, 0xd9822b, 0xc2417d, 0x3a7d44, 0x8a5a44, 0x4e5d94]
        var h: UInt32 = 2166136261
        for b in s.utf8 {
            h ^= UInt32(b)
            h = h &* 16777619
        }
        return palette[Int(h % UInt32(palette.count))]
    }
}

extension Color {
    init(rgb: UInt32) {
        self.init(red: Double(rgb >> 16 & 0xff) / 255, green: Double(rgb >> 8 & 0xff) / 255, blue: Double(rgb & 0xff) / 255)
    }
}

