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
      "No Electron, no account wall, no cloud lock-in.",
    "hero.noteMac":
      "Apple Silicon (macOS 13.0+). No Electron, no account wall.",
    "hero.noteWin":
      "Windows 10 1809+ (x64 & ARM64). No Electron, no account wall.",
    "hero.noteLinux":
      "Desktop & headless server (amd64 & arm64). One-line script, .deb, .rpm, or tarball.",
    "demo.eyebrow": "LIVE GOREX WEB",
    "demo.title": "Not a screenshot.",
    "demo.lead":
      "This is the real GoRex Web client powered by Ghostty WASM. Click a pane and type help or gorex ls, drag the split divider, or switch spaces.",
    "demo.openFull": "Open full screen ↗",
    "demo.caption":
      "Running live in your browser with libghostty-vt WebAssembly — zero account required.",
    "dl.eyebrow": "GET GOREX",
    "dl.title": "Download & install.",
    "dl.lead": "Native binaries for desktop and headless servers.",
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
      "Make GoRex your daily terminal. Installs in seconds and never drops a running session.",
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
      "无 Electron，无账号门槛，无云端锁定。",
    "hero.noteMac":
      "Apple Silicon（macOS 13.0+）。无 Electron，无账号门槛。",
    "hero.noteWin":
      "Windows 10 1809+（x64 与 ARM64）。无 Electron，无账号门槛。",
    "hero.noteLinux":
      "支持桌面端与无头服务器（amd64 / arm64），提供一键脚本、.deb、.rpm 与压缩包。",
    "demo.eyebrow": "真实 GOREX WEB",
    "demo.title": "不是静态截图。",
    "demo.lead":
      "下方直接运行真实 GoRex Web 与 Ghostty WASM 终端。点击窗格输入 help 或 gorex ls，拖拽分屏线，或切换工作空间。",
    "demo.openFull": "全屏体验 ↗",
    "demo.caption":
      "由 libghostty-vt WebAssembly 在浏览器内实时驱动，无需登录或配置主机。",
    "dl.eyebrow": "获取 GOREX",
    "dl.title": "下载与安装。",
    "dl.lead": "面向桌面端与无头服务器的原生安装包。",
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
      "把 GoRex 设为你的主力终端。秒级安装，永不丢失运行中的会话。",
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

let currentLang = "en";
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

/* ==========================================================================
 * WebGL2 Oil-Paint Smear & Spring Displacement-Field Engine
 * Inspired by ardia.dev's uSmear + spring-damped vector field:
 * Moving the cursor physically pushes, swirls, and ripples the impasto oil
 * painting pixels, catches directional brushstroke relief light, and springs
 * back smoothly. Clicking sends a radial wave + painterly petal burst.
 * ========================================================================== */

const PAINT_VS = `#version 300 es
in vec2 aPos;
out vec2 vUv;
void main() {
  vUv = aPos * 0.5 + 0.5;
  gl_Position = vec4(aPos, 0.0, 1.0);
}
`;

const PAINT_FS = `#version 300 es
precision highp float;

uniform sampler2D uImage;
uniform sampler2D uField;
uniform vec2 uRes;
uniform vec2 uImgSize;
uniform vec2 uFocus;
uniform vec2 uParallax;
uniform float uTime;
uniform float uMode; // 0.0 = morning, 1.0 = twilight

in vec2 vUv;
out vec4 outColor;

float hash12(vec2 p) {
  vec3 p3 = fract(vec3(p.xyx) * 0.1031);
  p3 += dot(p3, p3.yzx + 33.33);
  return fract((p3.x + p3.y) * p3.z);
}

vec2 coverUv(vec2 uv) {
  float winAspect = uRes.x / max(1.0, uRes.y);
  float imgAspect = uImgSize.x / max(1.0, uImgSize.y);
  vec2 scale = vec2(1.0);
  if (winAspect > imgAspect) {
    scale.y = imgAspect / winAspect;
  } else {
    scale.x = winAspect / imgAspect;
  }
  scale *= 0.96;
  vec2 centered = (uv - uFocus) * scale + uFocus + uParallax;
  return clamp(vec2(centered.x, 1.0 - centered.y), 0.001, 0.999);
}

void main() {
  // Spring-damped parting field (encoded in 0..1 around 0.5)
  vec4 f = texture(uField, vUv);
  vec2 smear = (f.xy - 0.5) * 2.0;
  float wake = f.z;
  float speed = length(smear);

  // Gentle organic meadow breeze in the lower half
  float meadowMask = smoothstep(0.62, 0.08, vUv.y);
  vec2 wind = vec2(
    sin(uTime * 1.15 + vUv.x * 11.0 + vUv.y * 5.0) * 0.0022,
    cos(uTime * 0.85 + vUv.x * 7.5) * 0.0009
  ) * meadowMask;

  // Painterly brushstroke cell quantization in brushed areas (no rubbery stretch, no RGB glitch)
  vec2 px = vUv * uRes;
  float cellPx = 14.0;
  vec2 cellId = floor(px / cellPx);
  vec2 cellJitter = (vec2(hash12(cellId), hash12(cellId + 19.7)) - 0.5) * 0.45;
  vec2 cellCenterUv = (cellId + 0.5 + cellJitter) * cellPx / uRes;
  float brushAmt = smoothstep(0.03, 0.45, speed + wake * 0.6);

  // Subtle parting displacement (stronger on the meadow grass, softer on the sky)
  float partWeight = mix(0.35, 1.0, meadowMask);
  vec2 disp = smear * 0.020 * partWeight + wind;
  vec2 sampleUv = mix(vUv - disp, cellCenterUv - disp * 1.15, brushAmt * 0.42);
  vec3 col = texture(uImage, coverUv(sampleUv)).rgb;

  // Fine impasto bristle ridges along the brushstroke direction
  float bristle = sin(dot(px, vec2(0.55, 0.83)) + hash12(cellId) * 6.2831) * 0.5 + 0.5;
  vec2 texel = vec2(1.0 / 64.0, 1.0 / 36.0);
  float hL = length(texture(uField, vUv - vec2(texel.x, 0.0)).xy - 0.5);
  float hR = length(texture(uField, vUv + vec2(texel.x, 0.0)).xy - 0.5);
  float hD = length(texture(uField, vUv - vec2(0.0, texel.y)).xy - 0.5);
  float hU = length(texture(uField, vUv + vec2(0.0, texel.y)).xy - 0.5);
  vec3 nrm = normalize(vec3((hL - hR) * 4.0, (hD - hU) * 4.0, 0.6));
  vec3 lightDir = normalize(vec3(0.45, 0.7, 0.55));
  float relief = max(0.0, dot(nrm, lightDir)) * smoothstep(0.03, 0.35, speed);

  vec3 lightTint = uMode < 0.5
    ? vec3(1.0, 0.95, 0.82)
    : vec3(0.98, 0.88, 0.58);
  col += lightTint * relief * (0.06 + 0.05 * bristle);
  col += lightTint * wake * 0.03 * meadowMask;

  outColor = vec4(col, 1.0);
}
`;

function compileShader(gl, type, src) {
  const sh = gl.createShader(type);
  if (!sh) return null;
  gl.shaderSource(sh, src);
  gl.compileShader(sh);
  if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) {
    gl.deleteShader(sh);
    return null;
  }
  return sh;
}

function initOilPaintScene({ sectionId, canvasId, backdropSel, mode, focus }) {
  if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const section = document.getElementById(sectionId);
  const fxCanvas = document.getElementById(canvasId);
  const backdrop = section?.querySelector(backdropSel);
  const img = backdrop?.querySelector("img");
  if (!section || !fxCanvas || !backdrop || !img) return;

  // Create WebGL2 canvas behind the text & petal overlay
  const glCanvas = document.createElement("canvas");
  glCanvas.className = "scene-gl";
  glCanvas.setAttribute("aria-hidden", "true");
  backdrop.insertBefore(glCanvas, img);

  const gl = glCanvas.getContext("webgl2", { antialias: false, alpha: false, depth: false, stencil: false });
  const fxCtx = fxCanvas.getContext("2d");
  if (!gl) {
    glCanvas.remove();
    return;
  }

  const vs = compileShader(gl, gl.VERTEX_SHADER, PAINT_VS);
  const fs = compileShader(gl, gl.FRAGMENT_SHADER, PAINT_FS);
  if (!vs || !fs) {
    glCanvas.remove();
    return;
  }
  const prog = gl.createProgram();
  gl.attachShader(prog, vs);
  gl.attachShader(prog, fs);
  gl.linkProgram(prog);
  if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) {
    glCanvas.remove();
    return;
  }

  // Fullscreen quad
  const vao = gl.createVertexArray();
  gl.bindVertexArray(vao);
  const buf = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buf);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
  const aPos = gl.getAttribLocation(prog, "aPos");
  gl.enableVertexAttribArray(aPos);
  gl.vertexAttribPointer(aPos, 2, gl.FLOAT, false, 0, 0);

  // Image texture
  const imgTex = gl.createTexture();
  gl.activeTexture(gl.TEXTURE0);
  gl.bindTexture(gl.TEXTURE_2D, imgTex);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);

  // Spring-damped smear field (64x36 grid, RGBA8 with hardware LINEAR filtering)
  const COLS = 64;
  const ROWS = 36;
  const field = new Float32Array(COLS * ROWS * 3); // dx, dy, wake
  const vel = new Float32Array(COLS * ROWS * 2);   // vx, vy
  const hold = new Float32Array(COLS * ROWS);
  const fieldBytes = new Uint8Array(COLS * ROWS * 4);
  for (let i = 0; i < COLS * ROWS; i++) {
    fieldBytes[i * 4] = 128;
    fieldBytes[i * 4 + 1] = 128;
    fieldBytes[i * 4 + 2] = 0;
    fieldBytes[i * 4 + 3] = 255;
  }

  const fieldTex = gl.createTexture();
  gl.activeTexture(gl.TEXTURE1);
  gl.bindTexture(gl.TEXTURE_2D, fieldTex);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, COLS, ROWS, 0, gl.RGBA, gl.UNSIGNED_BYTE, fieldBytes);

  const uImage = gl.getUniformLocation(prog, "uImage");
  const uField = gl.getUniformLocation(prog, "uField");
  const uRes = gl.getUniformLocation(prog, "uRes");
  const uImgSize = gl.getUniformLocation(prog, "uImgSize");
  const uFocus = gl.getUniformLocation(prog, "uFocus");
  const uParallax = gl.getUniformLocation(prog, "uParallax");
  const uTime = gl.getUniformLocation(prog, "uTime");
  const uMode = gl.getUniformLocation(prog, "uMode");

  const isMorning = mode === "morning";
  const PETAL_COLORS = isMorning
    ? ["#f4b942", "#e87e52", "#7f96d6", "#f7e3b5", "#d98276"]
    : ["#ffd56b", "#f4976c", "#9eb8ff", "#efe8dc"];

  let imgReady = false;
  let imgW = 1376;
  let imgH = 768;
  let width = 1;
  let height = 1;
  let visible = false;
  let rafId = 0;
  let lastTs = 0;

  const ptr = { u: 0.5, v: 0.5, prevU: 0.5, prevV: 0.5, active: false, down: false };
  const par = { x: 0, y: 0, tx: 0, ty: 0 };
  const petals = [];

  function uploadImage() {
    if (!img.complete || img.naturalWidth === 0) return;
    imgW = img.naturalWidth;
    imgH = img.naturalHeight;
    gl.activeTexture(gl.TEXTURE0);
    gl.bindTexture(gl.TEXTURE_2D, imgTex);
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, img);
    imgReady = true;
    backdrop.classList.add("has-gl");
  }
  if (img.complete && img.naturalWidth > 0) uploadImage();
  else img.addEventListener("load", uploadImage, { once: true });

  function resize() {
    const r = section.getBoundingClientRect();
    width = Math.max(1, Math.round(r.width));
    height = Math.max(1, Math.round(r.height));
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    glCanvas.width = Math.round(width * dpr);
    glCanvas.height = Math.round(height * dpr);
    fxCanvas.width = Math.round(width * dpr);
    fxCanvas.height = Math.round(height * dpr);
    if (fxCtx) fxCtx.setTransform(dpr, 0, 0, dpr, 0, 0);
    gl.viewport(0, 0, glCanvas.width, glCanvas.height);
  }

  function stepField(dt) {
    let du = 0;
    let dv = 0;
    if (ptr.active && dt > 0) {
      du = ((ptr.u - ptr.prevU) * width) / dt;
      dv = ((ptr.v - ptr.prevV) * height) / dt;
    }
    ptr.prevU = ptr.u;
    ptr.prevV = ptr.v;

    const spd = Math.min(Math.hypot(du, dv), 2800);
    const dragScale = spd > 1 ? Math.min(spd / 520, 2.2) / spd : 0;
    const baseRadius = Math.min(width, height) * 0.22;
    const radius = baseRadius * (1 + Math.min(spd / 2200, 0.55));
    const wakeDecay = Math.exp(-dt / 2.2);

    for (let row = 0; row < ROWS; row++) {
      const cv = (row + 0.5) / ROWS;
      for (let col = 0; col < COLS; col++) {
        const idx = row * COLS + col;
        const fi = idx * 3;
        const vi = idx * 2;

        let targetX = 0;
        let targetY = 0;
        let w = 0;
        if (ptr.active) {
          const dx = ((col + 0.5) / COLS - ptr.u) * width;
          const dy = (cv - ptr.v) * height;
          const dist = Math.hypot(dx, dy);
          if (dist < radius) {
            const k = 1 - dist / radius;
            w = k * k * (3 - 2 * k);
            const core = Math.min(1, dist / (radius * 0.14));
            const push = (ptr.down ? 1.35 : 0.95) * Math.min(1, w * 1.65) * core;
            targetX = (dx / (dist || 1)) * push;
            targetY = (dy / (dist || 1)) * push;
          }
        }

        const hit = w > 0.02;
        hold[idx] = hit ? Math.max(hold[idx], 0.72 * Math.min(1, w * 2)) : Math.max(0, hold[idx] - dt);
        const omega = 6.4 - 4.8 * Math.min(1, hold[idx] / 0.14);
        const kSpring = hit ? 240 * w + omega * omega : omega * omega;
        const cDamp = hit ? 28 * Math.sqrt(w) + 2 * omega : 2 * omega;

        const left = col > 0 ? fi - 3 : fi;
        const right = col < COLS - 1 ? fi + 3 : fi;
        const down = row > 0 ? fi - COLS * 3 : fi;
        const up = row < ROWS - 1 ? fi + COLS * 3 : fi;

        for (let axis = 0; axis < 2; axis++) {
          const cur = field[fi + axis];
          const avg = (field[left + axis] + field[right + axis] + field[down + axis] + field[up + axis]) * 0.25;
          const tgt = axis === 0 ? targetX : targetY;
          const swipe = (axis === 0 ? du : dv) * dragScale * w;
          const acc = kSpring * (tgt - cur) - cDamp * vel[vi + axis] + 5.5 * (avg - cur);
          vel[vi + axis] += acc * dt + swipe * 16 * dt;
          const next = Math.max(-1.0, Math.min(1.0, cur + vel[vi + axis] * dt));
          field[fi + axis] = next;
        }

        const wake = Math.max(field[fi + 2] * wakeDecay, w * w * Math.min(1, 0.35 + spd / 900));
        field[fi + 2] = wake < 0.004 ? 0 : Math.min(1, wake);

        const bi = idx * 4;
        fieldBytes[bi] = Math.round((field[fi] * 0.5 + 0.5) * 255);
        fieldBytes[bi + 1] = Math.round((field[fi + 1] * 0.5 + 0.5) * 255);
        fieldBytes[bi + 2] = Math.round(field[fi + 2] * 255);
      }
    }
  }

  function rippleAndBurst(px, py) {
    const u = px / Math.max(1, width);
    const v = 1 - py / Math.max(1, height);
    const rad = Math.min(width, height) * 0.28;
    for (let row = 0; row < ROWS; row++) {
      const cv = (row + 0.5) / ROWS;
      for (let col = 0; col < COLS; col++) {
        const dx = ((col + 0.5) / COLS - u) * width;
        const dy = (cv - v) * height;
        const dist = Math.hypot(dx, dy) || 1;
        if (dist < rad) {
          const k = 1 - dist / rad;
          const idx = row * COLS + col;
          const impulse = k * k * 9.5;
          vel[idx * 2] += (dx / dist) * impulse;
          vel[idx * 2 + 1] += (dy / dist) * impulse;
          field[idx * 3 + 2] = Math.min(1, field[idx * 3 + 2] + k * 0.85);
        }
      }
    }

    for (let i = 0; i < 16; i++) {
      if (petals.length > 72) petals.shift();
      const a = -Math.PI / 2 + (Math.random() - 0.5) * Math.PI * 1.5;
      const s = 110 + Math.random() * 210;
      petals.push({
        x: px,
        y: py,
        vx: Math.cos(a) * s,
        vy: Math.sin(a) * s,
        age: 0,
        life: 1.4 + Math.random() * 1.1,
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
    ptr.u = nx / Math.max(1, r.width);
    ptr.v = 1 - ny / Math.max(1, r.height);
    if (!ptr.active) {
      ptr.prevU = ptr.u;
      ptr.prevV = ptr.v;
    }
    ptr.active = true;
    par.tx = (ptr.u - 0.5) * -0.012;
    par.ty = (ptr.v - 0.5) * -0.009;
  });

  section.addEventListener("pointerleave", () => {
    ptr.active = false;
    ptr.down = false;
    par.tx = 0;
    par.ty = 0;
  });

  section.addEventListener("pointerdown", (e) => {
    if (e.target.closest("a, button, input, summary")) return;
    ptr.down = true;
    const r = section.getBoundingClientRect();
    rippleAndBurst(e.clientX - r.left, e.clientY - r.top);
  });

  window.addEventListener("pointerup", () => {
    ptr.down = false;
  });

  function render(ts) {
    if (!visible) {
      rafId = 0;
      return;
    }
    const dt = lastTs ? Math.min(0.05, (ts - lastTs) / 1000) : 0.016;
    lastTs = ts;

    stepField(dt);
    par.x += (par.tx - par.x) * Math.min(1, dt * 6);
    par.y += (par.ty - par.y) * Math.min(1, dt * 6);

    if (imgReady) {
      gl.activeTexture(gl.TEXTURE1);
      gl.bindTexture(gl.TEXTURE_2D, fieldTex);
      gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, COLS, ROWS, gl.RGBA, gl.UNSIGNED_BYTE, fieldBytes);

      gl.useProgram(prog);
      gl.bindVertexArray(vao);
      gl.uniform1i(uImage, 0);
      gl.uniform1i(uField, 1);
      gl.uniform2f(uRes, width, height);
      gl.uniform2f(uImgSize, imgW, imgH);
      gl.uniform2f(uFocus, focus[0], focus[1]);
      gl.uniform2f(uParallax, par.x, par.y);
      gl.uniform1f(uTime, ts * 0.001);
      gl.uniform1f(uMode, isMorning ? 0.0 : 1.0);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    }

    if (fxCtx) {
      fxCtx.clearRect(0, 0, width, height);
      const damp = Math.exp(-dt * 2.1);
      for (let i = petals.length - 1; i >= 0; i--) {
        const p = petals[i];
        p.age += dt;
        if (p.age >= p.life) {
          petals.splice(i, 1);
          continue;
        }
        p.vx = p.vx * damp + Math.sin(p.age * 5 + p.rot) * 48 * dt;
        p.vy = p.vy * damp + 190 * dt;
        p.x += p.vx * dt;
        p.y += p.vy * dt;
        p.rot += p.spin * dt;

        const fade = Math.min(1, (p.life - p.age) / 0.5) * Math.min(1, p.age / 0.06);
        fxCtx.save();
        fxCtx.globalAlpha = fade * 0.92;
        fxCtx.translate(p.x, p.y);
        fxCtx.rotate(p.rot);
        fxCtx.fillStyle = p.color;
        fxCtx.beginPath();
        fxCtx.ellipse(0, 0, p.size, p.size * 0.52, 0, 0, Math.PI * 2);
        fxCtx.fill();
        fxCtx.restore();
      }
      fxCtx.globalAlpha = 1;
    }

    rafId = requestAnimationFrame(render);
  }

  resize();
  window.addEventListener("resize", resize, { passive: true });

  const io = new IntersectionObserver(
    (entries) => {
      visible = Boolean(entries[0]?.isIntersecting);
      if (visible && !rafId) {
        lastTs = 0;
        rafId = requestAnimationFrame(render);
      }
    },
    { threshold: 0.02 },
  );
  io.observe(section);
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

  // Platform jump links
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

  // WebGL2 interactive wet-paint smear on Hero and Twilight paintings
  initOilPaintScene({
    sectionId: "top",
    canvasId: "hero-fx",
    backdropSel: ".hero-backdrop",
    mode: "morning",
    focus: [0.62, 0.42],
  });
  initOilPaintScene({
    sectionId: "ready",
    canvasId: "closing-fx",
    backdropSel: ".closing-backdrop",
    mode: "twilight",
    focus: [0.68, 0.48],
  });
}

init();
