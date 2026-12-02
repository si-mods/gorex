// Offline interactive demo host for ?demo=1 (used on https://gorex.uk/#demo).
// Implements Transport + SocketLike in memory so the real GoRex Web UI,
// Ghostty WASM terminal, sidebar, spaces, splits and command palette run live
// with zero network requests and zero localStorage mutations.

import { Host } from "./hostmodel";
import { RexProtocol } from "./rex-protocol.gen";
import { SocketLike, Transport } from "./rex";

/** Authentic blank 80x24 GHOSTSNP binary snapshot from libghostty-vt. */
const BLANK_SNAPSHOT_B64 =
  "R0hPU1RTTlABAAEAmQMAANiTMotQABgAAAAAAAAAAAAAABcAAABPAAAAAAEA/////wEBAgEAAAAACAAEMgBkQAAAAAQiAGQAAAAABCIAZEAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADoAwAAAAAAAP//////////AAEBAQEBAQEBAR0fIcxmZrW9aPDGdIGivrKUu4q+t8XIxmZmZtVOU7nKSufFR3qm2sOX2HDAserq6gAAAAAAXwAAhwAArwAA1wAA/wBfAABfXwBfhwBfrwBf1wBf/wCHAACHXwCHhwCHrwCH1wCH/wCvAACvXwCvhwCvrwCv1wCv/wDXAADXXwDXhwDXrwDX1wDX/wD/AAD/XwD/hwD/rwD/1wD//18AAF8AX18Ah18Ar18A118A/19fAF9fX19fh19fr19f119f/1+HAF+HX1+Hh1+Hr1+H11+H/1+vAF+vX1+vh1+vr1+v11+v/1/XAF/XX1/Xh1/Xr1/X11/X/1//AF//X1//h1//r1//11///4cAAIcAX4cAh4cAr4cA14cA/4dfAIdfX4dfh4dfr4df14df/4eHAIeHX4eHh4eHr4eH14eH/4evAIevX4evh4evr4ev14ev/4fXAIfXX4fXh4fXr4fX14fX/4f/AIf/X4f/h4f/r4f/14f//68AAK8AX68Ah68Ar68A168A/69fAK9fX69fh69fr69f169f/6+HAK+HX6+Hh6+Hr6+H16+H/6+vAK+vX6+vh6+vr6+v16+v/6/XAK/XX6/Xh6/Xr6/X16/X/6//AK//X6//h6//r6//16///9cAANcAX9cAh9cAr9cA19cA/9dfANdfX9dfh9dfr9df19df/9eHANeHX9eHh9eHr9eH19eH/9evANevX9evh9evr9ev19ev/9fXANfXX9fXh9fXr9fX19fX/9f/ANf/X9f/h9f/r9f/19f///8AAP8AX/8Ah/8Ar/8A1/8A//9fAP9fX/9fh/9fr/9f1/9f//+HAP+HX/+Hh/+Hr/+H1/+H//+vAP+vX/+vh/+vr/+v1/+v///XAP/XX//Xh//Xr//X1//X////AP//X///h///r///1////wgICBISEhwcHCYmJjAwMDo6OkRERE5OTlhYWGJiYmxsbHZ2doCAgIqKipSUlJ6enqioqLKysry8vMbGxtDQ0Nra2uTk5O7u7gAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAACADYAAABQc8lPAAABAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAAAAAAAAACAAAAAAAAAAAAAAAAAAAAwBgAAAAU2gJqlAAGAAAAAAAgADAAAAgAAAACAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAcAAAAAACeAY9EFAAAAAADkIO8KBAAGAAAAoRGKXgAAAAAAAAYAAAAAAD7rUz4=";

const enc = new TextEncoder();
const dec = new TextDecoder();

function decodeB64(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function toB64Url(bytes: Uint8Array): string {
  let s = "";
  for (let i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i]);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function concatBytes(a: Uint8Array, b: Uint8Array): Uint8Array {
  const out = new Uint8Array(a.length + b.length);
  out.set(a, 0);
  out.set(b, a.length);
  return out;
}

export function isDemoMode(): boolean {
  try {
    return (
      new URLSearchParams(location.search).has("demo") ||
      location.pathname.endsWith("/demo.html")
    );
  } catch {
    return false;
  }
}

export function demoHost(): Host {
  return {
    id: "demo",
    name: "alice-laptop",
    url: "https://demo.gorex.uk",
    icon: "laptop",
  };
}

interface DemoBlock {
  id: string;
  sessionId: string;
  title: string;
  program: string;
  dir: string;
  banner: string;
  prompt: string;
  line: string;
  sockets: Set<MockSocket>;
}

class MockSocket implements SocketLike {
  binaryType: BinaryType = "arraybuffer";
  onopen: ((e: Event) => any) | null = null;
  onmessage: ((m: MessageEvent) => any) | null = null;
  onclose: ((e: CloseEvent) => any) | null = null;
  closed = false;

  constructor(
    readonly protocol: string,
    private onSend: (data: string | ArrayBufferLike | ArrayBufferView, sock: MockSocket) => void,
    private onClosed?: (sock: MockSocket) => void,
  ) {
    queueMicrotask(() => {
      if (!this.closed) this.onopen?.(new Event("open"));
    });
  }

  send(data: string | ArrayBufferLike | ArrayBufferView) {
    if (this.closed) return;
    this.onSend(data, this);
  }

  emitText(obj: any) {
    if (this.closed) return;
    const text = JSON.stringify(obj);
    queueMicrotask(() => {
      if (!this.closed) this.onmessage?.(new MessageEvent("message", { data: text }));
    });
  }

  emitBytes(bytes: Uint8Array) {
    if (this.closed) return;
    const copy = bytes.slice().buffer;
    queueMicrotask(() => {
      if (!this.closed) this.onmessage?.(new MessageEvent("message", { data: copy }));
    });
  }

  close(code = 1000, reason = "") {
    if (this.closed) return;
    this.closed = true;
    this.onClosed?.(this);
    queueMicrotask(() => {
      this.onclose?.(new CloseEvent("close", { code, reason }));
    });
  }
}

/** Creates an in-memory Transport serving a live interactive GoRex demo host. */
export function demoTransport(): Transport {
  const blankSnap = decodeB64(BLANK_SNAPSHOT_B64);
  let seq = 1;
  let ticketCounter = 1;
  let idCounter = 10;

  const blocks = new Map<string, DemoBlock>();
  const tickets = new Map<string, string>(); // hex ticket -> blockId

  const makeBlock = (
    id: string,
    sessionId: string,
    title: string,
    program: string,
    dir: string,
    banner: string,
  ): DemoBlock => {
    const b: DemoBlock = {
      id,
      sessionId,
      title,
      program,
      dir,
      banner,
      prompt: `\x1b[38;5;114malice\x1b[0m@\x1b[38;5;111mgorex\x1b[0m \x1b[38;5;222m${dir}\x1b[0m \x1b[38;5;244m$\x1b[0m `,
      line: "",
      sockets: new Set(),
    };
    blocks.set(id, b);
    return b;
  };

  makeBlock(
    "blk-agent",
    "sess-gorex",
    "claude · gorex",
    "claude",
    "~/src/gorex",
    [
      "\x1b[1;36m● GoRex Interactive Demo\x1b[0m \x1b[90m(Ghostty WASM · live shell)\x1b[0m",
      "",
      "\x1b[32m$ go test ./internal/rexapi -run TestGateway\x1b[0m",
      "=== RUN   TestGatewayWebTransport",
      "\x1b[32m--- PASS:\x1b[0m TestGatewayWebTransport (0.14s)",
      "=== RUN   TestGatewayPairingApproval",
      "\x1b[32m--- PASS:\x1b[0m TestGatewayPairingApproval (0.09s)",
      "\x1b[1;32mPASS\x1b[0m\tok  github.com/si-mods/gorex/internal/rexapi\t0.38s",
      "",
      "\x1b[33mTip:\x1b[0m Click here and type \x1b[1mhelp\x1b[0m, \x1b[1mgorex ls\x1b[0m, \x1b[1mls\x1b[0m, or \x1b[1mclear\x1b[0m.",
      "",
    ].join("\r\n"),
  );

  makeBlock(
    "blk-editor",
    "sess-gorex",
    "nvim · site",
    "nvim",
    "~/src/gorex/site",
    [
      "\x1b[1;34m  1\x1b[0m \x1b[90m// gorex.uk · Cloudflare Workers\x1b[0m",
      "\x1b[1;34m  2\x1b[0m {",
      '\x1b[1;34m  3\x1b[0m   \x1b[36m"name"\x1b[0m: \x1b[32m"gorex-site"\x1b[0m,',
      '\x1b[1;34m  4\x1b[0m   \x1b[36m"assets"\x1b[0m: { \x1b[36m"directory"\x1b[0m: \x1b[32m"./public"\x1b[0m },',
      '\x1b[1;34m  5\x1b[0m   \x1b[36m"routes"\x1b[0m: [{ \x1b[36m"pattern"\x1b[0m: \x1b[32m"gorex.uk"\x1b[0m, \x1b[36m"custom_domain"\x1b[0m: \x1b[33mtrue\x1b[0m }]',
      "\x1b[1;34m  6\x1b[0m }",
      "",
      "\x1b[7m NORMAL \x1b[0m  wrangler.jsonc  \x1b[90m6L, 214B · Try dragging the split divider!\x1b[0m",
      "",
    ].join("\r\n"),
  );

  makeBlock(
    "blk-verify",
    "sess-gorex",
    "tools/verify",
    "go",
    "~/src/gorex",
    [
      "\x1b[32m$ go run ./tools/verify\x1b[0m",
      "\x1b[32m✓\x1b[0m gofmt (0 files)",
      "\x1b[32m✓\x1b[0m go vet (linux, windows, darwin)",
      "\x1b[32m✓\x1b[0m cross-build (linux/amd64, linux/arm64, windows/amd64, darwin/arm64)",
      "\x1b[32m✓\x1b[0m golangci-lint & actionlint",
      "",
      "\x1b[1;32mVerified:\x1b[0m go run ./tools/verify passed",
      "",
    ].join("\r\n"),
  );

  makeBlock(
    "blk-remote",
    "sess-infra",
    "tailcat · build-linux",
    "gorex",
    "/opt/gorex",
    [
      "\x1b[32m$ gorex remote status\x1b[0m",
      "Host:      \x1b[1mbuild-linux\x1b[0m",
      "Tailcat:   \x1b[32mconnected\x1b[0m (direct WireGuard UDP, 9ms)",
      "Relay:     derp.gorex.uk (standby)",
      "Sessions:  4 running (uptime 19d 4h)",
      "",
      "\x1b[32m$ gorex server upgrade\x1b[0m",
      "\x1b[1;32mupgraded in place; terminal sessions kept\x1b[0m",
      "",
    ].join("\r\n"),
  );

  const sessions: Record<string, any> = {
    "sess-gorex": {
      session_id: "sess-gorex",
      label: "gorex",
      revision: 1,
      project: { id: "proj-gorex", name: "gorex", dir: "~/src/gorex", space: "Work" },
      active_window_id: "win-dev",
      windows: [
        {
          window_id: "win-dev",
          label: "dev + editor",
          layers: [
            {
              layer_id: "layer-dev",
              kind: "tiled",
              layout: {
                split: {
                  split_id: "split-dev",
                  direction: "horizontal",
                  ratio: 0.54,
                  before: { block_id: "blk-agent" },
                  after: { block_id: "blk-editor" },
                },
              },
              blocks: [
                { block_id: "blk-agent", flavor: "com.superlogical.terminal.shell" },
                { block_id: "blk-editor", flavor: "com.superlogical.terminal.shell" },
              ],
            },
          ],
        },
        {
          window_id: "win-verify",
          label: "tools/verify",
          layers: [
            {
              layer_id: "layer-verify",
              kind: "tiled",
              layout: { block_id: "blk-verify" },
              blocks: [{ block_id: "blk-verify", flavor: "com.superlogical.terminal.shell" }],
            },
          ],
        },
      ],
    },
    "sess-infra": {
      session_id: "sess-infra",
      label: "build-linux",
      revision: 1,
      project: { id: "proj-infra", name: "build-linux", dir: "/opt/gorex", space: "Infra" },
      active_window_id: "win-remote",
      windows: [
        {
          window_id: "win-remote",
          label: "tailcat + upgrade",
          layers: [
            {
              layer_id: "layer-remote",
              kind: "tiled",
              layout: { block_id: "blk-remote" },
              blocks: [{ block_id: "blk-remote", flavor: "com.superlogical.terminal.shell" }],
            },
          ],
        },
      ],
    },
  };

  function broadcastBlock(b: DemoBlock, text: string) {
    const bytes = enc.encode(text);
    for (const s of b.sockets) s.emitBytes(bytes);
  }

  function runDemoCommand(b: DemoBlock, raw: string) {
    const cmd = raw.trim();
    if (!cmd) {
      broadcastBlock(b, "\r\n" + b.prompt);
      return;
    }
    let out = "";
    if (cmd === "help") {
      out = [
        "\x1b[1;36mGoRex Demo Shell\x1b[0m — available commands:",
        "  \x1b[33mgorex ls\x1b[0m             List live sessions in this demo",
        "  \x1b[33mgorex remote status\x1b[0m  Show WireGuard / tailcat link",
        "  \x1b[33mgorex version\x1b[0m        Print GoRex version",
        "  \x1b[33mls\x1b[0m                   List files in current directory",
        "  \x1b[33muname -a\x1b[0m             Show host system info",
        "  \x1b[33mclear\x1b[0m                Clear terminal screen",
      ].join("\r\n");
    } else if (cmd === "clear") {
      broadcastBlock(b, "\x1b[2J\x1b[H" + b.prompt);
      return;
    } else if (cmd === "ls") {
      out = "\x1b[34massets/\x1b[0m  \x1b[34mdocs/\x1b[0m  \x1b[34minternal/\x1b[0m  \x1b[34mios/\x1b[0m  \x1b[34msite/\x1b[0m  \x1b[34mweb/\x1b[0m  go.mod  mygo.json  README.md";
    } else if (cmd === "gorex ls") {
      out = [
        "SESSION      PROJECT      TAB              PROGRAM",
        "sess-gorex   gorex        dev + editor     claude, nvim",
        "sess-gorex   gorex        tools/verify     go",
        "sess-infra   build-linux  tailcat + upg…   gorex",
      ].join("\r\n");
    } else if (cmd === "gorex remote status") {
      out = "Host: alice-laptop · Tailcat: connected (WireGuard E2E, 9ms) · Relay: derp.gorex.uk";
    } else if (cmd === "gorex version") {
      out = "gorex v0.74.0 (libghostty-vt WASM demo)";
    } else if (cmd === "uname -a") {
      out = "GoRex DemoOS 0.74.0 wasm32-ghostty-vt";
    } else if (cmd.startsWith("echo ")) {
      out = cmd.slice(5);
    } else {
      out = `\x1b[33mdemo:\x1b[0m command not found: ${cmd} \x1b[90m(try 'help' or 'gorex ls')\x1b[0m`;
    }
    broadcastBlock(b, "\r\n" + out + "\r\n" + b.prompt);
  }

  function handleInput(b: DemoBlock, data: Uint8Array) {
    const str = dec.decode(data);
    for (const ch of str) {
      if (ch === "\r" || ch === "\n") {
        const line = b.line;
        b.line = "";
        runDemoCommand(b, line);
      } else if (ch === "\x7f" || ch === "\b") {
        if (b.line.length > 0) {
          b.line = b.line.slice(0, -1);
          broadcastBlock(b, "\b \b");
        }
      } else if (ch === "\x03") {
        b.line = "";
        broadcastBlock(b, "^C\r\n" + b.prompt);
      } else if (ch === "\x0c") {
        b.line = "";
        broadcastBlock(b, "\x1b[2J\x1b[H" + b.prompt);
      } else if (ch >= " ") {
        b.line += ch;
        broadcastBlock(b, ch);
      }
    }
  }

  function handleControl(msg: any, sock: MockSocket) {
    if (msg.type === "hello") {
      sock.emitText({
        type: "welcome",
        protocol: RexProtocol.controlProtocol,
        api_revision: RexProtocol.apiRevision,
        client: { id: "demo-web", reconnect_token: "demo-token" },
        features: { "gorex.projects": 2 },
      });
      return;
    }
    if (msg.type !== "request") return;

    const reply = (payload: any = {}) => sock.emitText({ type: "response", id: msg.id, seq: ++seq, payload });
    const p = msg.payload ?? {};

    switch (msg.method) {
      case "session.bootstrap":
        return reply({});
      case "session.list":
        return reply({
          sessions: Object.values(sessions).map((s) => ({
            session_id: s.session_id,
            label: s.label,
            project: s.project,
          })),
        });
      case "session.attach": {
        const s = sessions[p.session_id];
        return reply({ view: s });
      }
      case "session.view": {
        const s = sessions[p.session_id];
        return reply(s);
      }
      case "gorex.space.list":
        return reply({ spaces: [{ name: "Work" }, { name: "Infra" }] });
      case "gorex.agents.list":
        return reply({ agents: [] });
      case "session.own_block":
      case "session.disown_block":
      case "com.superlogical.terminal.resize":
        return reply({});
      case "com.superlogical.terminal.title": {
        const b = blocks.get(p.block_id);
        return reply({ title: b?.title ?? "shell" });
      }
      case "com.superlogical.terminal.process": {
        const b = blocks.get(p.block_id);
        return reply({ foreground: { name: b?.program ?? "zsh", cwd: b?.dir ?? "~" } });
      }
      case "com.superlogical.terminal.program_status":
        return reply({ seen_at: new Date().toISOString(), records: [] });
      case "com.superlogical.terminal.write": {
        const b = blocks.get(p.block_id);
        if (b) {
          if (typeof p.args?.data === "string") {
            handleInput(b, enc.encode(p.args.data));
          } else if (typeof p.args?.data_base64 === "string") {
            handleInput(b, decodeB64(p.args.data_base64));
          }
        }
        return reply({});
      }
      case "data.connect": {
        const raw = new Uint8Array(16);
        const n = ++ticketCounter;
        raw[0] = n & 0xff;
        raw[1] = (n >> 8) & 0xff;
        raw[15] = 0xde;
        const ticket = toB64Url(raw);
        tickets.set(ticket, p.block_id);
        return reply({ ticket });
      }
      case "session.new_window": {
        const s = sessions[p.session_id];
        if (!s) return reply({});
        const num = ++idCounter;
        const wid = `win-${num}`;
        const bid = `blk-${num}`;
        makeBlock(bid, s.session_id, `shell · ${num}`, "zsh", s.project?.dir ?? "~", "\x1b[36mNew demo tab ready.\x1b[0m Type \x1b[1mhelp\x1b[0m to try commands.\r\n\r\n");
        s.windows.push({
          window_id: wid,
          label: `shell ${num}`,
          layers: [
            {
              layer_id: `layer-${num}`,
              kind: "tiled",
              layout: { block_id: bid },
              blocks: [{ block_id: bid, flavor: "com.superlogical.terminal.shell" }],
            },
          ],
        });
        s.revision++;
        s.active_window_id = wid;
        sock.emitText({
          type: "event",
          seq: ++seq,
          payload: { type: "session_event", payload: { session_id: s.session_id, event: { type: "layout_changed", payload: {} } } },
        });
        return reply({ window_id: wid, block_id: bid });
      }
      default:
        return reply({});
    }
  }

  return {
    kind: "direct",
    socket(path, protocol) {
      if (path === "/api/control") {
        return new MockSocket(protocol, (data, sock) => {
          if (typeof data === "string") handleControl(JSON.parse(data), sock);
        });
      }
      // /api/data
      let boundBlock: DemoBlock | undefined;
      return new MockSocket(
        protocol,
        (data, sock) => {
          if (typeof data === "string") return;
          const bytes =
            data instanceof Uint8Array
              ? data
              : ArrayBuffer.isView(data)
                ? new Uint8Array(data.buffer, data.byteOffset, data.byteLength)
                : new Uint8Array(data);
          if (bytes.length >= 17 && bytes[0] === 0x01) {
            const ticket = toB64Url(bytes.slice(1, 17));
            const blockId = tickets.get(ticket);
            boundBlock = blockId ? blocks.get(blockId) : undefined;
            const welcome = new Uint8Array(32);
            welcome[0] = RexProtocol.dataWelcomeByte;
            welcome.set(bytes.slice(1, 17), 1);
            const dv = new DataView(welcome.buffer);
            dv.setUint32(20, 30000, true);
            dv.setBigUint64(24, 1n, true);
            sock.emitBytes(welcome);
            const initial = boundBlock
              ? concatBytes(blankSnap, enc.encode(boundBlock.banner + boundBlock.prompt))
              : blankSnap;
            if (boundBlock) boundBlock.sockets.add(sock);
            // Deliver initial snapshot + banner in a macrotask so DataStream.open()
            // resolves and pane.ts creates TerminalStream before bytes arrive.
            setTimeout(() => {
              if (!sock.closed) sock.emitBytes(initial);
            }, 0);
          }
        },
        (sock) => {
          boundBlock?.sockets.delete(sock);
        },
      );
    },
    fetch: () => Promise.resolve(new Response(null, { status: 404 })),
  };
}
