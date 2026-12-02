// GoRex Landing & Download Page (gorex.uk)

const REPO = "si-mods/gorex";
const FALLBACK_VERSION = "0.74.0";

const I18N = {
  en: {
    "nav.demo": "Demo",
    "nav.download": "Download",
    "nav.cli": "CLI",
    "nav.features": "Features",
    "nav.faq": "FAQ",
    "nav.changelog": "Changelog",
    "nav.web": "Web",
    "nav.webFull": "Web Client (web.gorex.uk)",
    "nav.downloadBtn": "Download",
    "hero.kicker": "macOS, Windows & Linux",
    "hero.title": "Shells that<br>never quit.",
    "hero.subtitle":
      "A native ~15 MB terminal powered by Go, MyGo, and Ghostty’s libghostty-vt. Close the app, reboot your flow — every tab, split, vim buffer, and remote host stays alive.",
    "hero.ctaDefault": "Download GoRex",
    "hero.ctaMac": "Download for macOS",
    "hero.ctaWin": "Download for Windows",
    "hero.ctaLinux": "Install on Linux",
    "hero.tryDemo": "Try interactive demo",
    "hero.noteDefault":
      "Signed installer & self-updating. No Electron, no account wall, no cloud lock-in.",
    "hero.noteMac":
      "Apple Silicon (macOS 13.0+). Signed & notarized .dmg — updates itself in place.",
    "hero.noteWin":
      "Windows 10 1809+ (x64 & ARM64). Self-updating installer — sessions keep running.",
    "hero.noteLinux":
      "Desktop & headless server (amd64 & arm64). One-line script, .deb, .rpm, or tarball.",
    "demo.eyebrow": "INTERACTIVE WORKSPACE",
    "demo.title": "Not a screenshot.",
    "demo.lead":
      "Go on — switch spaces, click a tab, toggle the floating note, or pop open the command palette.",
    "demo.noteBtn": "Note",
    "demo.hostsLabel": "REMOTE HOSTS",
    "demo.caption":
      "Click any tab in the sidebar to see live pane cards, status dots, and remote host splits.",
    "dl.eyebrow": "GET GOREX",
    "dl.title": "Download & install.",
    "dl.lead": "Signed binaries for desktop and headless servers.",
    "dl.macosBadge": "Desktop & Server",
    "dl.winBadge": "Desktop & Server",
    "dl.linuxBadge": "Desktop & Headless Server",
    "dl.allAssets": "All release files",
    "dl.macosCardTitle": "GoRex for macOS",
    "dl.winCardTitle": "GoRex for Windows",
    "dl.signed": "Signed & notarized",
    "dl.downloadBtn": "Download",
    "dl.orScript": "Or install via shell",
    "dl.orPowerShell": "Or install via PowerShell",
    "dl.winArm": "Download ARM64 (.exe)",
    "dl.installDocs": "Installation Docs",
    "dl.copy": "Copy",
    "dl.copied": "Copied",
    "dl.webDesc":
      "Connect to any paired GoRex host straight from your browser over WebTransport or WireGuard. Full Ghostty WASM rendering.",
    "dl.iosTitle": "Mobile companion",
    "dl.iosDesc":
      "Scan the QR code in GoRex Desktop to pair iOS apps over your LAN, Tailscale, or tailcat — no account needed.",
    "cli.eyebrow": "BRING YOUR OWN AGENT",
    "cli.title": "Built for coding agents.",
    "cli.lead":
      "One binary drives both the desktop app and the CLI. Give Claude Code, Codex, Antigravity CLI, OpenCode, Devin, or Pi real terminal panes they can open, split, watch, and hand back to you.",
    "cli.p1Title": "Live agent highlights",
    "cli.p1Desc":
      "Panes driven by an agent glow softly with a dual-layer border, and clear the instant you type to take over.",
    "cli.p2Title": "Teleport across machines",
    "cli.p2Desc":
      "gorex teleport PANE HOST moves a pane’s working state — agent conversation included — to another machine.",
    "cli.p3Title": "Zero-drop server upgrades",
    "cli.p3Desc":
      "gorex update and gorex server upgrade hand live PTYs to the new binary without killing your shells.",
    "cli.refLink": "Read the full CLI reference →",
    "feat.eyebrow": "WHY GOREX",
    "feat.title": "Native craft, zero bloat.",
    "feat.f1Title": "Persistent session server",
    "feat.f1Desc":
      "Shells run in a headless background server. Quit the window or restart your UI — vim, lazygit, htop, and Kitty graphics return pixel-for-pixel.",
    "feat.f2Title": "One ~15 MB native binary",
    "feat.f2Desc":
      "Written in Go with MyGo’s GPU-accelerated native UI and Ghostty’s libghostty-vt. No Electron, no cgo, instant cold start.",
    "feat.f3Title": "WireGuard remote hosts",
    "feat.f3Desc":
      "Pair machines directly over tailcat (end-to-end WireGuard, no account server) or discover them on Tailscale. Remote tabs sit beside local ones.",
    "feat.f4Title": "Projects & spaces",
    "feat.f4Desc":
      "Group folders into projects and spaces (Work, Life). Layouts live on the host so desktop, web, and mobile clients stay in sync.",
    "feat.f5Title": "Terminals, notes & browser panes",
    "feat.f5Desc":
      "Drag to split or float panes. Keep sticky Markdown notes and native system web-view previews right beside your dev server.",
    "feat.f6Title": "Ghostty themes & Liquid Glass",
    "feat.f6Desc":
      "Load any Ghostty theme or custom shader theme pack, with native Liquid Glass / Acrylic vibrancy, light & dark modes, and English / 简体中文.",
    "closing.eyebrow": "SAME SHELLS, EVERY MACHINE",
    "closing.title": "Better<br>home.",
    "closing.lead":
      "Make GoRex your daily terminal. Installs in seconds, updates itself, and never drops a running session.",
    "closing.whatsNew": "What’s new in",
    "faq.title": "Fair questions.",
    "faq.q1": "What does GoRex cost?",
    "faq.a1":
      "Nothing. GoRex is free and open source on GitHub, with no subscription, no account wall, and no telemetry.",
    "faq.q2": "How is GoRex different from tmux or a standard terminal?",
    "faq.a2":
      "GoRex combines a native GPU-accelerated desktop UI (tabs, splits, floating panes, sticky notes, browser panes) with a built-in headless session server. You get tmux-style persistence and remote attach without prefix keys or broken copy/paste, scrolling, or Kitty graphics.",
    "faq.q3": "Does remote host access require an account or central server?",
    "faq.a3":
      "No. Hosts pair directly with public keys over tailcat (end-to-end WireGuard) or discover each other on your Tailscale network. A stateless relay only helps traverse strict NATs and never sees plaintext traffic.",
    "faq.q4": "Will updating GoRex kill my running shells?",
    "faq.a4":
      "No. On macOS and Windows, in-app updates preserve your background sessions. On Linux and macOS CLI, gorex update and gorex server upgrade hand active PTYs directly to the new server process in place.",
    "faq.q5": "Which platforms and architectures are supported?",
    "faq.a5":
      "macOS 13.0+ (Apple Silicon), Windows 10 1809+ (x64 and ARM64), Linux desktop and headless servers (amd64 and arm64 via install script, .deb, .rpm, and .tar.gz), plus the browser client at web.gorex.uk and Rex API mobile clients.",
    "foot.signoff": "Keep your <span>shells.</span>",
    "foot.project": "PROJECT",
    "foot.source": "Source on GitHub",
    "foot.releases": "Releases",
    "foot.cliDocs": "CLI reference",
    "foot.issues": "Report a bug",
    "foot.platforms": "PLATFORMS",
    "foot.builtOn": "BUILT ON",
    "foot.builtDesc":
      "Written in Go with MyGo native UI and Ghostty’s libghostty-vt. Inspired by Superlogical’s Rex. Icons by Lucide & Simple Icons; terminal font JetBrains Mono.",
  },
  zh: {
    "nav.demo": "交互演示",
    "nav.download": "下载",
    "nav.cli": "命令行",
    "nav.features": "特性",
    "nav.faq": "常见问题",
    "nav.changelog": "更新日志",
    "nav.web": "网页端",
    "nav.webFull": "网页客户端 (web.gorex.uk)",
    "nav.downloadBtn": "下载",
    "hero.kicker": "支持 macOS、Windows 与 Linux",
    "hero.title": "永不断线的<br>终端工作台。",
    "hero.subtitle":
      "用 Go、MyGo 原生界面与 Ghostty libghostty-vt 打造的 ~15 MB 原生终端。关闭窗口或重启界面，所有标签页、分屏、vim 与远程主机依旧保持运行。",
    "hero.ctaDefault": "下载 GoRex",
    "hero.ctaMac": "下载 macOS 版",
    "hero.ctaWin": "下载 Windows 版",
    "hero.ctaLinux": "安装 Linux 版",
    "hero.tryDemo": "体验交互演示",
    "hero.noteDefault":
      "签名安装包，支持原地自更新。无 Electron，无账号门槛，无云端锁定。",
    "hero.noteMac":
      "Apple Silicon（macOS 13.0+）。已签名公证 .dmg，支持原地无缝更新。",
    "hero.noteWin":
      "Windows 10 1809+（x64 与 ARM64）。自带更新器，更新不中断后台会话。",
    "hero.noteLinux":
      "支持桌面端与无头服务器（amd64 / arm64），提供一键脚本、.deb、.rpm 与压缩包。",
    "demo.eyebrow": "交互式工作区",
    "demo.title": "不是静态截图。",
    "demo.lead":
      "试试切换工作空间、点击侧边栏标签页、打开悬浮便签，或呼出命令面板。",
    "demo.noteBtn": "便签",
    "demo.hostsLabel": "远程主机",
    "demo.caption":
      "点击侧边栏任意标签页，查看分屏卡片、程序状态点与远程主机视图。",
    "dl.eyebrow": "获取 GOREX",
    "dl.title": "下载与安装。",
    "dl.lead": "面向桌面端与无头服务器的签名安装包。",
    "dl.macosBadge": "桌面端与服务端",
    "dl.winBadge": "桌面端与服务端",
    "dl.linuxBadge": "桌面端与无头服务端",
    "dl.allAssets": "全部发布文件",
    "dl.macosCardTitle": "GoRex for macOS",
    "dl.winCardTitle": "GoRex for Windows",
    "dl.signed": "已签名与公证",
    "dl.downloadBtn": "下载",
    "dl.orScript": "或使用终端脚本安装",
    "dl.orPowerShell": "或使用 PowerShell 安装",
    "dl.winArm": "下载 ARM64 (.exe)",
    "dl.installDocs": "安装文档",
    "dl.copy": "复制",
    "dl.copied": "已复制",
    "dl.webDesc":
      "直接在浏览器通过 WebTransport 或 WireGuard 连接任意已配对的 GoRex 主机，完整 Ghostty WASM 渲染。",
    "dl.iosTitle": "移动端伴侣",
    "dl.iosDesc":
      "在 GoRex 桌面端扫码配对，通过局域网、Tailscale 或 tailcat 从 iPhone 直连主机，无需账号。",
    "cli.eyebrow": "面向 AI 编程代理",
    "cli.title": "天生适合 Agent 协作。",
    "cli.lead":
      "单个可执行文件同时驱动桌面端与 CLI。让 Claude Code、Codex、Antigravity CLI、OpenCode、Devin 与 Pi 直接创建、分屏、监听并移交真实终端窗格。",
    "cli.p1Title": "Agent 实时边框高亮",
    "cli.p1Desc":
      "由 Agent 操作的窗格会显示柔和双层光边；你一敲键盘接管，高亮立刻淡出。",
    "cli.p2Title": "跨机传送窗格",
    "cli.p2Desc":
      "执行 gorex teleport PANE HOST，将当前窗格与 Agent 会话上下文直接传送到另一台机器。",
    "cli.p3Title": "零中断原地升级",
    "cli.p3Desc":
      "gorex update 与 gorex server upgrade 原地移交活跃 PTY，升级版本不杀任何运行中的 shell。",
    "cli.refLink": "阅读完整 CLI 参考文档 →",
    "feat.eyebrow": "为什么选择 GOREX",
    "feat.title": "原生质感，零冗余。",
    "feat.f1Title": "持久后台会话服务",
    "feat.f1Desc":
      "所有终端运行在无头后台服务中。关闭窗口后重新打开，vim、lazygit、htop 与 Kitty 图像原样恢复。",
    "feat.f2Title": "仅 ~15 MB 原生体积",
    "feat.f2Desc":
      "Go + MyGo GPU 加速原生 UI + Ghostty libghostty-vt。无 Electron、无 cgo，冷启动瞬开。",
    "feat.f3Title": "WireGuard 远程主机",
    "feat.f3Desc":
      "通过 tailcat 端到端 WireGuard 直接配对，或经 Tailscale 自动发现；远程标签页与本地并排打开。",
    "feat.f4Title": "项目与工作空间",
    "feat.f4Desc":
      "按目录组织项目，用工作空间（Work、Life）分组。布局存于主机端，桌面、网页与手机多端同步。",
    "feat.f5Title": "终端、便签与浏览器窗格",
    "feat.f5Desc":
      "拖拽分屏或浮窗。把 Markdown 便利贴和系统原生 WebView 预览直接摆在开发服务器旁边。",
    "feat.f6Title": "Ghostty 主题与液态玻璃",
    "feat.f6Desc":
      "支持全部 Ghostty 主题与自定义着色器主题包，原生 Liquid Glass / Acrylic 材质，内置深浅色与中英文。",
    "closing.eyebrow": "同一套终端，跨越每台设备",
    "closing.title": "更好的<br>终端归宿。",
    "closing.lead":
      "把 GoRex 设为你的主力终端。秒级安装、自动更新、永不丢失运行中的会话。",
    "closing.whatsNew": "查看更新内容",
    "faq.title": "常见问题。",
    "faq.q1": "GoRex 如何收费？",
    "faq.a1":
      "完全免费。GoRex 在 GitHub 开源发布，没有订阅制、没有账号墙，也不收集遥测数据。",
    "faq.q2": "GoRex 和 tmux 或普通终端有什么区别？",
    "faq.a2":
      "GoRex 把 GPU 加速原生桌面界面（标签、分屏、浮窗、便签、浏览器窗格）和内置无头会话服务合二为一。既有 tmux 级的持久会话与远程挂载，又无需前缀快捷键，也不会破坏复制粘贴、滚动或 Kitty 图像。",
    "faq.q3": "远程连接主机需要注册账号或中心服务器吗？",
    "faq.a3":
      "不需要。主机之间通过 tailcat（端到端 WireGuard）公钥直接配对，或在 Tailscale 网络中自动发现。无状态中继仅在严格 NAT 下转发密文，不接触明文流量。",
    "faq.q4": "升级 GoRex 会中断正在运行的 shell 吗？",
    "faq.a4":
      "不会。macOS 与 Windows 应用内更新保留后台会话；Linux 与 macOS 命令行执行 gorex update 或 gorex server upgrade 可原地交接全部活跃 PTY。",
    "faq.q5": "支持哪些平台与架构？",
    "faq.a5":
      "macOS 13.0+（Apple Silicon）、Windows 10 1809+（x64 与 ARM64）、Linux 桌面与无头服务器（amd64 / arm64，含脚本、.deb、.rpm 与 .tar.gz），以及 web.gorex.uk 网页端与 Rex API 移动端。",
    "foot.signoff": "守住你的 <span>每一条终端。</span>",
    "foot.project": "项目",
    "foot.source": "GitHub 源码",
    "foot.releases": "所有版本",
    "foot.cliDocs": "CLI 参考",
    "foot.issues": "反馈问题",
    "foot.platforms": "下载平台",
    "foot.builtOn": "技术栈",
    "foot.builtDesc":
      "基于 Go、MyGo 原生 UI 与 Ghostty libghostty-vt 构建，致敬 Superlogical Rex。图标来自 Lucide 与 Simple Icons，终端字体 JetBrains Mono。",
  },
};

const SPACES = {
  work: {
    projects: [
      {
        name: "gorex",
        tabs: [
          {
            id: "dev",
            title: "dev server + agent",
            status: "run",
            panes: [
              {
                prog: "claude",
                dir: "~/src/gorex",
                agent: true,
                badge: "agent · active",
                body: `● Running go test ./internal/rexapi -run TestGateway\n\n=== RUN   TestGatewayWebTransport\n--- PASS: TestGatewayWebTransport (0.14s)\n=== RUN   TestGatewayPairingApproval\n--- PASS: TestGatewayPairingApproval (0.09s)\nPASS\nok  \tgithub.com/si-mods/gorex/internal/rexapi\t0.41s\n\n✓ Ready for verify. Handing pane back to you.`,
              },
              {
                prog: "nvim",
                dir: "~/src/gorex/site",
                agent: false,
                badge: "saved",
                body: ` 1  // gorex-site · Cloudflare Workers\n 2  {\n 3    "name": "gorex-site",\n 4    "assets": { "directory": "./public" },\n 5    "routes": [{ "pattern": "gorex.uk", "custom_domain": true }]\n 6  }\n\n-- NORMAL --  wrangler.jsonc  6L, 214B`,
              },
            ],
          },
          {
            id: "verify",
            title: "tools/verify",
            status: "done",
            panes: [
              {
                prog: "go",
                dir: "~/src/gorex",
                agent: false,
                badge: "exit 0",
                body: `$ go run ./tools/verify\n✓ gofmt (0 files)\n✓ go vet (linux, windows, darwin)\n✓ cross-build (linux/amd64, linux/arm64, windows/amd64, darwin/arm64)\n✓ golangci-lint\n✓ actionlint\n\nVerified: gofmt, vet, cross-builds, lint, actionlint.`,
              },
            ],
          },
        ],
      },
      {
        name: "studio-mac (remote)",
        tabs: [
          {
            id: "ios-build",
            title: "xcodebuild · iOS",
            status: "bell",
            panes: [
              {
                prog: "xcodebuild",
                dir: "studio-mac:~/gorex/ios",
                agent: false,
                badge: "tailcat · 14ms",
                body: `$ ./ios/scripts/upload\n▸ Archiving Rex Go (0.74.0)\n▸ Signing with Distribution Certificate\n▸ Uploading to App Store Connect...\n✓ Uploaded Rex Go 0.74 (412)\n\n[bell] Build finished in background — notification sent.`,
              },
            ],
          },
        ],
      },
    ],
  },
  infra: {
    projects: [
      {
        name: "build-linux (remote)",
        tabs: [
          {
            id: "tailcat",
            title: "tailcat + upgrade",
            status: "done",
            panes: [
              {
                prog: "gorex",
                dir: "build-linux:/opt/gorex",
                agent: false,
                badge: "WireGuard",
                body: `$ gorex remote status\nHost:      build-linux\nTailcat:   connected (direct UDP, 9ms)\nRelay:     derp.gorex.uk (standby)\nSessions:  6 running (uptime 19d 4h)\n\n$ gorex server upgrade\nupgraded in place; terminal sessions kept`,
              },
              {
                prog: "htop",
                dir: "build-linux:~",
                agent: false,
                badge: "15.2 MB RSS",
                body: `  CPU[|||||                   14.2%]\n  Mem[||||||||                1.4G/16G]\n\n  PID USER    RES  CPU%  COMMAND\n 1402 deploy  15M   0.4  gorex -server\n 1409 deploy  42M   1.1  go tool mygo build\n 1891 deploy  18M   0.0  zsh (session s_8a2f)`,
              },
            ],
          },
        ],
      },
    ],
  },
};

const PALETTE_COMMANDS = [
  { label: "Switch to Work space", key: "⌘1", run: () => selectSpace("work") },
  { label: "Switch to Infra space (remote)", key: "⌘2", run: () => selectSpace("infra") },
  { label: "Toggle floating Markdown note", key: "⌥N", run: () => toggleFloatNote() },
  { label: "Toggle Light / Dark appearance", key: "⌘T", run: () => toggleDemoTheme() },
  { label: "Jump to Download & Install", key: "⌘D", run: () => document.getElementById("download")?.scrollIntoView({ behavior: "smooth" }) },
];

let currentLang = "en";
let currentSpace = "work";
let currentTabId = "dev";
let latestVersion = FALLBACK_VERSION;
let detectedOS = detectOS();

function detectOS() {
  const ua = navigator.userAgent || "";
  const plat = (navigator.userAgentData?.platform || navigator.platform || "").toLowerCase();
  if (/mac|darwin/.test(plat) || /Mac OS X/.test(ua)) return "macos";
  if (/win/.test(plat) || /Windows/.test(ua)) return "windows";
  if (/linux/.test(plat) || /Linux/.test(ua)) return "linux";
  return "other";
}

function assetUrl(ver, name) {
  return `https://github.com/${REPO}/releases/download/v${ver}/${name}`;
}

function t(key) {
  return (I18N[currentLang] && I18N[currentLang][key]) || I18N.en[key] || key;
}

function applyI18n() {
  document.documentElement.lang = currentLang === "zh" ? "zh-CN" : "en";
  document.documentElement.dataset.lang = currentLang;

  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (key) el.textContent = t(key);
  });
  document.querySelectorAll("[data-i18n-html]").forEach((el) => {
    const key = el.getAttribute("data-i18n-html");
    if (key) el.innerHTML = t(key);
  });

  const langBtn = document.getElementById("lang-toggle");
  if (langBtn) langBtn.textContent = currentLang === "en" ? "中文" : "EN";

  updateHeroCTA();
}

function updateHeroCTA() {
  const heroBtn = document.getElementById("hero-download-btn");
  const heroLabel = document.getElementById("hero-download-label");
  const heroTag = document.getElementById("hero-download-tag");
  const heroNote = document.getElementById("hero-os-note");
  const closeBtn = document.getElementById("closing-download-btn");
  const closeLabel = document.getElementById("closing-download-label");

  if (!heroBtn || !heroLabel) return;

  if (detectedOS === "macos") {
    const url = assetUrl(latestVersion, `gorex-${latestVersion}-arm64.dmg`);
    heroBtn.href = url;
    if (closeBtn) closeBtn.href = url;
    heroLabel.textContent = t("hero.ctaMac");
    if (closeLabel) closeLabel.textContent = t("hero.ctaMac");
    if (heroTag) heroTag.textContent = `Apple Silicon · v${latestVersion}`;
    if (heroNote) heroNote.textContent = t("hero.noteMac");
  } else if (detectedOS === "windows") {
    const url = assetUrl(latestVersion, `gorex-setup-${latestVersion}-amd64.exe`);
    heroBtn.href = url;
    if (closeBtn) closeBtn.href = url;
    heroLabel.textContent = t("hero.ctaWin");
    if (closeLabel) closeLabel.textContent = t("hero.ctaWin");
    if (heroTag) heroTag.textContent = `x64 · v${latestVersion}`;
    if (heroNote) heroNote.textContent = t("hero.noteWin");
  } else if (detectedOS === "linux") {
    heroBtn.href = "#download";
    if (closeBtn) closeBtn.href = "#download";
    heroLabel.textContent = t("hero.ctaLinux");
    if (closeLabel) closeLabel.textContent = t("hero.ctaLinux");
    if (heroTag) heroTag.textContent = `v${latestVersion}`;
    if (heroNote) heroNote.textContent = t("hero.noteLinux");
  } else {
    heroBtn.href = "#download";
    if (closeBtn) closeBtn.href = "#download";
    heroLabel.textContent = t("hero.ctaDefault");
    if (closeLabel) closeLabel.textContent = t("hero.ctaDefault");
    if (heroTag) heroTag.textContent = `v${latestVersion}`;
    if (heroNote) heroNote.textContent = t("hero.noteDefault");
  }
}

function updateReleaseLinks(ver) {
  latestVersion = ver;
  const vTag = `v${ver}`;

  const badge = document.getElementById("version-badge");
  if (badge) badge.textContent = vTag;
  const pill = document.getElementById("dl-release-pill");
  if (pill) pill.textContent = `${currentLang === "zh" ? "最新版本：" : "Latest: "}${vTag}`;
  document.querySelectorAll(".js-ver").forEach((el) => {
    el.textContent = vTag;
  });

  const linkMap = {
    "dl-macos-dmg": `gorex-${ver}-arm64.dmg`,
    "dl-win-amd64": `gorex-setup-${ver}-amd64.exe`,
    "dl-win-arm64-link": `gorex-setup-${ver}-arm64.exe`,
    "dl-deb-amd64": `gorex_${ver}_amd64.deb`,
    "dl-deb-arm64": `gorex_${ver}_arm64.deb`,
    "dl-rpm-amd64": `gorex-${ver}-1.x86_64.rpm`,
    "dl-rpm-arm64": `gorex-${ver}-1.aarch64.rpm`,
    "dl-tar-amd64": `gorex-${ver}-linux-amd64.tar.gz`,
    "dl-tar-arm64": `gorex-${ver}-linux-arm64.tar.gz`,
    "dl-sha256": "SHA256SUMS",
  };
  Object.entries(linkMap).forEach(([id, file]) => {
    const el = document.getElementById(id);
    if (el) {
      el.href = assetUrl(ver, file);
      if (id.startsWith("dl-deb-") || id.startsWith("dl-rpm-")) {
        el.textContent = file;
      }
    }
  });

  const debCmd = document.getElementById("cmd-linux-deb");
  if (debCmd) {
    debCmd.textContent = `curl -fsSLO ${assetUrl(ver, `gorex_${ver}_amd64.deb`)} && sudo apt install ./gorex_${ver}_amd64.deb`;
  }
  const rpmCmd = document.getElementById("cmd-linux-rpm");
  if (rpmCmd) {
    rpmCmd.textContent = `sudo dnf install ${assetUrl(ver, `gorex-${ver}-1.x86_64.rpm`)}`;
  }
  const tarCmd = document.getElementById("cmd-linux-tar");
  if (tarCmd) {
    tarCmd.textContent = `curl -fsSL ${assetUrl(ver, `gorex-${ver}-linux-amd64.tar.gz`)} | tar -xz`;
  }

  updateHeroCTA();
}

async function hydrateGitHub() {
  try {
    const [relRes, repoRes] = await Promise.allSettled([
      fetch(`https://api.github.com/repos/${REPO}/releases/latest`, {
        headers: { Accept: "application/vnd.github+json" },
      }),
      fetch(`https://api.github.com/repos/${REPO}`, {
        headers: { Accept: "application/vnd.github+json" },
      }),
    ]);

    if (relRes.status === "fulfilled" && relRes.value.ok) {
      const rel = await relRes.value.json();
      if (rel && typeof rel.tag_name === "string") {
        const clean = rel.tag_name.replace(/^v/, "");
        if (/^\d+\.\d+\.\d+/.test(clean)) {
          updateReleaseLinks(clean);
        }
      }
    }

    if (repoRes.status === "fulfilled" && repoRes.value.ok) {
      const repo = await repoRes.value.json();
      const stars = document.getElementById("gh-stars");
      if (stars && typeof repo.stargazers_count === "number" && repo.stargazers_count > 0) {
        stars.textContent =
          repo.stargazers_count >= 1000
            ? `${(repo.stargazers_count / 1000).toFixed(1)}k`
            : String(repo.stargazers_count);
      }
    }
  } catch {
    // Fallback static release version remains active.
  }
}

/* ---------- Interactive Demo ---------- */
function renderDemo() {
  const space = SPACES[currentSpace];
  if (!space) return;

  const sidebar = document.getElementById("demo-sidebar-list");
  const stage = document.getElementById("demo-stage");
  if (!sidebar || !stage) return;

  let activeTab = null;
  sidebar.innerHTML = "";

  space.projects.forEach((proj) => {
    const label = document.createElement("div");
    label.className = "demo-proj-name";
    label.textContent = proj.name;
    sidebar.appendChild(label);

    proj.tabs.forEach((tab) => {
      if (tab.id === currentTabId) activeTab = tab;
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `demo-tab-btn${tab.id === currentTabId ? " is-active" : ""}`;
      btn.innerHTML = `
        <span class="tab-left">
          <span class="status-dot ${tab.status}"></span>
          <span class="tab-title">${escapeHtml(tab.title)}</span>
        </span>
      `;
      btn.addEventListener("click", () => {
        currentTabId = tab.id;
        renderDemo();
      });
      sidebar.appendChild(btn);
    });
  });

  if (!activeTab) {
    activeTab = space.projects[0].tabs[0];
    currentTabId = activeTab.id;
  }

  stage.innerHTML = "";
  activeTab.panes.forEach((pane) => {
    const card = document.createElement("div");
    card.className = `pane-card${pane.agent ? " is-agent" : ""}`;
    card.innerHTML = `
      <div class="pane-head">
        <span class="pane-prog">${escapeHtml(pane.prog)} <span class="pane-dir">${escapeHtml(pane.dir)}</span></span>
        <span class="pane-badge">${escapeHtml(pane.badge)}</span>
      </div>
      <pre class="pane-pre">${escapeHtml(pane.body)}</pre>
    `;
    stage.appendChild(card);
  });

  document.querySelectorAll(".space-chip").forEach((chip) => {
    const isSel = chip.getAttribute("data-space") === currentSpace;
    chip.classList.toggle("is-active", isSel);
    chip.setAttribute("aria-selected", String(isSel));
  });
}

function selectSpace(spaceId) {
  if (!SPACES[spaceId]) return;
  currentSpace = spaceId;
  currentTabId = SPACES[spaceId].projects[0].tabs[0].id;
  renderDemo();
}

function toggleFloatNote(force) {
  const note = document.getElementById("demo-float-note");
  if (!note) return;
  note.hidden = typeof force === "boolean" ? !force : !note.hidden;
}

function toggleDemoTheme() {
  const frame = document.getElementById("demo-app");
  const label = document.getElementById("demo-theme-label");
  if (!frame || !label) return;
  const next = frame.getAttribute("data-theme") === "dark" ? "light" : "dark";
  frame.setAttribute("data-theme", next);
  label.textContent = next === "dark" ? "Light" : "Dark";
}

function openPalette(open) {
  const el = document.getElementById("demo-palette");
  const input = document.getElementById("demo-palette-input");
  if (!el) return;
  el.hidden = !open;
  if (open && input) {
    input.value = "";
    renderPaletteList("");
    input.focus();
  }
}

function renderPaletteList(query) {
  const list = document.getElementById("demo-palette-list");
  if (!list) return;
  const q = query.trim().toLowerCase();
  list.innerHTML = "";
  PALETTE_COMMANDS.filter((c) => !q || c.label.toLowerCase().includes(q)).forEach((cmd) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "palette-item";
    btn.innerHTML = `<span>${escapeHtml(cmd.label)}</span><kbd>${escapeHtml(cmd.key)}</kbd>`;
    btn.addEventListener("click", () => {
      openPalette(false);
      cmd.run();
    });
    list.appendChild(btn);
  });
}

function escapeHtml(str) {
  return String(str)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
}

/* ---------- Event Wiring ---------- */
function init() {
  const saved = localStorage.getItem("gorex-site-lang");
  if (saved === "zh" || saved === "en") {
    currentLang = saved;
  } else if ((navigator.language || "").toLowerCase().startsWith("zh")) {
    currentLang = "zh";
  }
  applyI18n();
  renderDemo();
  hydrateGitHub();

  document.getElementById("lang-toggle")?.addEventListener("click", () => {
    currentLang = currentLang === "en" ? "zh" : "en";
    localStorage.setItem("gorex-site-lang", currentLang);
    applyI18n();
    updateReleaseLinks(latestVersion);
  });

  // Mobile menu
  const menuBtn = document.getElementById("menu-toggle");
  const mobileMenu = document.getElementById("mobile-menu");
  menuBtn?.addEventListener("click", () => {
    if (!mobileMenu) return;
    const expanded = menuBtn.getAttribute("aria-expanded") === "true";
    menuBtn.setAttribute("aria-expanded", String(!expanded));
    mobileMenu.hidden = expanded;
  });
  mobileMenu?.querySelectorAll("a").forEach((a) => {
    a.addEventListener("click", () => {
      mobileMenu.hidden = true;
      menuBtn?.setAttribute("aria-expanded", "false");
    });
  });

  // Demo controls
  document.querySelectorAll(".space-chip").forEach((chip) => {
    chip.addEventListener("click", () => {
      const s = chip.getAttribute("data-space");
      if (s) selectSpace(s);
    });
  });
  document.getElementById("demo-float-btn")?.addEventListener("click", () => toggleFloatNote());
  document.getElementById("demo-float-close")?.addEventListener("click", () => toggleFloatNote(false));
  document.getElementById("demo-theme-btn")?.addEventListener("click", () => toggleDemoTheme());
  document.getElementById("demo-palette-btn")?.addEventListener("click", () => openPalette(true));
  document.getElementById("demo-palette-close")?.addEventListener("click", () => openPalette(false));
  document.getElementById("demo-palette")?.addEventListener("click", (e) => {
    if (e.target === e.currentTarget) openPalette(false);
  });
  document.getElementById("demo-palette-input")?.addEventListener("input", (e) => {
    renderPaletteList(e.target.value);
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") openPalette(false);
  });

  // Linux install tabs
  document.querySelectorAll(".linux-tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      const target = tab.getAttribute("data-linux-tab");
      document.querySelectorAll(".linux-tab").forEach((b) => {
        const active = b === tab;
        b.classList.toggle("is-active", active);
        b.setAttribute("aria-selected", String(active));
      });
      document.querySelectorAll(".linux-panel").forEach((panel) => {
        panel.hidden = panel.getAttribute("data-linux-panel") !== target;
      });
    });
  });

  // Copy buttons
  document.querySelectorAll(".copy-btn").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const targetId = btn.getAttribute("data-copy");
      const code = targetId ? document.getElementById(targetId)?.textContent : "";
      if (!code) return;
      try {
        await navigator.clipboard.writeText(code.trim());
        const textEl = btn.querySelector(".copy-text");
        btn.classList.add("is-copied");
        if (textEl) textEl.textContent = t("dl.copied");
        setTimeout(() => {
          btn.classList.remove("is-copied");
          if (textEl) textEl.textContent = t("dl.copy");
        }, 1600);
      } catch {
        // Clipboard permission unavailable.
      }
    });
  });

  // Platform jump links highlight the target group briefly
  document.querySelectorAll("[data-platform-jump]").forEach((link) => {
    link.addEventListener("click", (e) => {
      const plat = link.getAttribute("data-platform-jump");
      const group = document.querySelector(`.dl-group[data-platform="${plat}"]`);
      if (group) {
        e.preventDefault();
        group.scrollIntoView({ behavior: "smooth", block: "center" });
      }
    });
  });

  // Painterly interactive mouse effects for Hero & Twilight sections
  initSceneFX({
    sectionId: "top",
    canvasId: "hero-fx",
    backdropSel: ".hero-backdrop img",
    mode: "morning",
  });
  initSceneFX({
    sectionId: "ready",
    canvasId: "closing-fx",
    backdropSel: ".closing-backdrop img",
    mode: "twilight",
  });
}

function initSceneFX({ sectionId, canvasId, backdropSel, mode }) {
  if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const section = document.getElementById(sectionId);
  const canvas = document.getElementById(canvasId);
  const img = section?.querySelector(backdropSel);
  if (!section || !canvas) return;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;

  const isMorning = mode === "morning";
  const PETAL_COLORS = isMorning
    ? ["#f4b942", "#e87e52", "#7f96d6", "#f7e3b5", "#d98276"]
    : ["#ffd56b", "#f4976c", "#9eb8ff", "#efe8dc"];

  let width = 1;
  let height = 1;
  let dpr = Math.min(window.devicePixelRatio || 1, 2);
  let visible = false;
  let rafId = 0;
  let lastTs = 0;

  const pointer = { x: 0, y: 0, vx: 0, vy: 0, active: false, down: false };
  const motes = [];
  const petals = [];
  const sparks = [];

  function resize() {
    const r = section.getBoundingClientRect();
    width = Math.max(1, Math.round(r.width));
    height = Math.max(1, Math.round(r.height));
    dpr = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(width * dpr);
    canvas.height = Math.round(height * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

    if (motes.length === 0) {
      const count = isMorning ? 26 : 34;
      for (let i = 0; i < count; i++) {
        motes.push({
          x: Math.random() * width,
          y: height * (isMorning ? 0.35 + Math.random() * 0.6 : 0.15 + Math.random() * 0.78),
          vx: 0,
          vy: 0,
          r: isMorning ? 2.2 + Math.random() * 2.6 : 1.8 + Math.random() * 2.8,
          phase: Math.random() * Math.PI * 2,
          speed: 0.5 + Math.random() * 0.9,
          hue: isMorning ? (Math.random() < 0.7 ? "255, 224, 130" : "248, 175, 132") : "255, 225, 132",
        });
      }
    }
  }

  function spawnTrail(x, y, speed) {
    const count = Math.min(3, 1 + Math.floor(speed / 600));
    for (let i = 0; i < count; i++) {
      if (sparks.length > 90) sparks.shift();
      const angle = Math.random() * Math.PI * 2;
      const dist = 4 + Math.random() * 18;
      sparks.push({
        x: x + Math.cos(angle) * dist,
        y: y + Math.sin(angle) * dist,
        vx: (Math.random() - 0.5) * 34 + pointer.vx * 0.08,
        vy: -14 - Math.random() * 28 + pointer.vy * 0.06,
        age: 0,
        life: 0.55 + Math.random() * 0.5,
        size: 2.2 + Math.random() * 3.4,
        color: PETAL_COLORS[Math.floor(Math.random() * PETAL_COLORS.length)],
      });
    }
  }

  function burst(x, y) {
    for (const m of motes) {
      const dx = m.x - x;
      const dy = m.y - y;
      const d = Math.hypot(dx, dy) || 1;
      if (d < 240) {
        const push = (1 - d / 240) * 320;
        m.vx += (dx / d) * push;
        m.vy += (dy / d) * push - 60;
      }
    }
    for (let i = 0; i < 16; i++) {
      if (petals.length > 80) petals.shift();
      const a = -Math.PI / 2 + (Math.random() - 0.5) * Math.PI * 1.5;
      const spd = 120 + Math.random() * 220;
      petals.push({
        x,
        y,
        vx: Math.cos(a) * spd,
        vy: Math.sin(a) * spd,
        age: 0,
        life: 1.5 + Math.random() * 1.2,
        rot: Math.random() * Math.PI * 2,
        spin: (Math.random() - 0.5) * 7,
        size: 5 + Math.random() * 5,
        color: PETAL_COLORS[Math.floor(Math.random() * PETAL_COLORS.length)],
      });
    }
  }

  section.addEventListener("pointermove", (e) => {
    const r = section.getBoundingClientRect();
    const nx = e.clientX - r.left;
    const ny = e.clientY - r.top;
    if (pointer.active) {
      pointer.vx = (nx - pointer.x) * 30;
      pointer.vy = (ny - pointer.y) * 30;
    }
    pointer.x = nx;
    pointer.y = ny;
    pointer.active = true;

    const spd = Math.hypot(pointer.vx, pointer.vy);
    if (spd > 80) spawnTrail(nx, ny, spd);

    if (img) {
      const rx = (nx / Math.max(1, r.width) - 0.5) * -14;
      const ry = (ny / Math.max(1, r.height) - 0.5) * -10;
      img.style.setProperty("--px", `${rx.toFixed(1)}px`);
      img.style.setProperty("--py", `${ry.toFixed(1)}px`);
    }
  });

  section.addEventListener("pointerleave", () => {
    pointer.active = false;
    pointer.vx = 0;
    pointer.vy = 0;
    if (img) {
      img.style.setProperty("--px", "0px");
      img.style.setProperty("--py", "0px");
    }
  });

  section.addEventListener("pointerdown", (e) => {
    if (e.target.closest("a, button, input, summary")) return;
    const r = section.getBoundingClientRect();
    burst(e.clientX - r.left, e.clientY - r.top);
  });

  function frame(ts) {
    if (!visible) {
      rafId = 0;
      return;
    }
    const dt = lastTs ? Math.min(0.05, (ts - lastTs) / 1000) : 0.016;
    lastTs = ts;
    const t = ts * 0.001;

    ctx.clearRect(0, 0, width, height);

    // Subtle warm prismatic light aura following cursor
    if (pointer.active) {
      const grad = ctx.createRadialGradient(pointer.x, pointer.y, 0, pointer.x, pointer.y, 130);
      if (isMorning) {
        grad.addColorStop(0, "rgba(255, 224, 138, 0.20)");
        grad.addColorStop(0.5, "rgba(244, 158, 118, 0.08)");
        grad.addColorStop(1, "rgba(255, 224, 138, 0)");
      } else {
        grad.addColorStop(0, "rgba(255, 215, 110, 0.16)");
        grad.addColorStop(0.5, "rgba(130, 170, 255, 0.07)");
        grad.addColorStop(1, "rgba(255, 215, 110, 0)");
      }
      ctx.fillStyle = grad;
      ctx.beginPath();
      ctx.arc(pointer.x, pointer.y, 130, 0, Math.PI * 2);
      ctx.fill();
    }

    // Floating sunlight motes / twilight fireflies
    const damp = Math.exp(-dt * 2.2);
    for (const m of motes) {
      const o = t * m.speed + m.phase;
      m.vx += (Math.sin(o * 1.2) * 16 + Math.cos(o * 0.6) * 10) * dt;
      m.vy += (Math.cos(o * 1.1) * 12 - 6) * dt;

      if (pointer.active) {
        const dx = m.x - pointer.x;
        const dy = m.y - pointer.y;
        const d = Math.hypot(dx, dy) || 1;
        if (d < 135) {
          const f = (1 - d / 135) * 260 * dt;
          m.vx += (dx / d) * f;
          m.vy += (dy / d) * f;
        }
      }

      m.vx *= damp;
      m.vy *= damp;
      m.x += m.vx * dt;
      m.y += m.vy * dt;

      if (m.x < -16) m.x = width + 16;
      if (m.x > width + 16) m.x = -16;
      if (m.y < height * 0.1) m.y = height * 0.94;
      if (m.y > height + 16) m.y = height * 0.25;

      const glow = 0.25 + 0.75 * Math.pow(Math.max(0, Math.sin(t * 1.6 * m.speed + m.phase)), 2);
      const rad = m.r * (1.8 + glow * 1.4);
      const g = ctx.createRadialGradient(m.x, m.y, 0, m.x, m.y, rad);
      g.addColorStop(0, `rgba(${m.hue}, ${(0.75 * glow).toFixed(3)})`);
      g.addColorStop(1, `rgba(${m.hue}, 0)`);
      ctx.fillStyle = g;
      ctx.beginPath();
      ctx.arc(m.x, m.y, rad, 0, Math.PI * 2);
      ctx.fill();
    }

    // Cursor trail sparks
    for (let i = sparks.length - 1; i >= 0; i--) {
      const s = sparks[i];
      s.age += dt;
      if (s.age >= s.life) {
        sparks.splice(i, 1);
        continue;
      }
      s.x += s.vx * dt;
      s.y += s.vy * dt;
      const p = s.age / s.life;
      const alpha = Math.min(1, p / 0.15) * (1 - p) * (1 - p) * 0.85;
      ctx.globalAlpha = alpha;
      ctx.fillStyle = s.color;
      ctx.beginPath();
      ctx.arc(s.x, s.y, s.size * (0.6 + 0.5 * (1 - p)), 0, Math.PI * 2);
      ctx.fill();
    }

    // Click burst painterly petals
    const pDamp = Math.exp(-dt * 2.1);
    for (let i = petals.length - 1; i >= 0; i--) {
      const p = petals[i];
      p.age += dt;
      if (p.age >= p.life) {
        petals.splice(i, 1);
        continue;
      }
      p.vx = p.vx * pDamp + Math.sin(p.age * 5 + p.rot) * 48 * dt;
      p.vy = p.vy * pDamp + 190 * dt;
      p.x += p.vx * dt;
      p.y += p.vy * dt;
      p.rot += p.spin * dt;

      const fade = Math.min(1, (p.life - p.age) / 0.5) * Math.min(1, p.age / 0.06);
      ctx.save();
      ctx.globalAlpha = fade * 0.92;
      ctx.translate(p.x, p.y);
      ctx.rotate(p.rot);
      ctx.fillStyle = p.color;
      ctx.beginPath();
      ctx.ellipse(0, 0, p.size, p.size * 0.52, 0, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }
    ctx.globalAlpha = 1;

    rafId = requestAnimationFrame(frame);
  }

  resize();
  window.addEventListener("resize", resize, { passive: true });

  const io = new IntersectionObserver(
    (entries) => {
      visible = Boolean(entries[0]?.isIntersecting);
      if (visible && !rafId) {
        lastTs = 0;
        rafId = requestAnimationFrame(frame);
      }
    },
    { threshold: 0.02 }
  );
  io.observe(section);
}

init();
