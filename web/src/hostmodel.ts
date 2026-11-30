// Pure host data model, browser storage, URL/pairing parsers, and connection
// diagnostics (zero DOM dependencies so transport layers stay decoupled from UI).
import { PlainKey, t } from "./i18n";
import { joinHostURL, withToken } from "./share";

/** A host as the user added it, as built-in Tailscale found it (kind "tailnet"), or shared by Rex Go (kind "share"). */
export interface Host {
  id: string;
  name: string;
  /**
   * The gateway, as http(s)://host[:port] or http://host[:port]/h/<id>
   * when shared. A tailcat host's is only a label ("tailcat"): its real
   * address is a secret in `address`.
   */
  url: string;
  /** One of icons' names. */
  icon: string;
  kind?: "direct" | "tailnet" | "tailcat" | "share";
  /**
   * A tailcat host's address, "tc…" (docs/WEB-006-tailcat.md): the
   * pre-shared key of the host, a secret. The page keeps it, sends it to
   * the tailcat engine only, and never shows it.
   */
  address?: string;
  /** Base64url SHA-256 of the host's self-signed ECDSA cert for WebTransport. */
  certHash?: string;
  /** The LAN gateway's pairing token (base64url), sent as ?k= on each connection. Kept in this browser's storage like the rest. */
  token?: string;
}

/** The icons a host can take, as the iOS app offers them, from the repo's lucide set. */
export const icons: [name: string, label: PlainKey][] = [
  ["laptop", "hostIconLaptop"],
  ["monitor", "hostIconDesktop"],
  ["server", "hostIconServer"],
  ["globe", "hostIconGlobe"],
];

const listKey = "gorex.hosts";

/** The hosts kept in this browser; none without storage. */
export function loadHosts(): Host[] {
  try {
    const list = JSON.parse(localStorage.getItem(listKey) ?? "[]");
    return Array.isArray(list)
      ? list.filter((h) => typeof h?.id === "string" && typeof h.url === "string" && typeof h.name === "string").map((h) => {
          const host = { icon: "laptop", ...h };
          if (host.kind === "tailcat" && typeof host.address !== "string") delete host.kind;
          return host;
        })
      : [];
  } catch {
    return [];
  }
}

export function saveHosts(hosts: Host[]) {
  try {
    localStorage.setItem(listKey, JSON.stringify(hosts));
  } catch {
    // Without storage the list lasts until the page closes.
  }
}

/**
 * Reads a gateway's address as typed: http or https, a host and maybe a
 * port, nothing else. A bare host:port is taken as http://. Returns the
 * URL as http(s)://host[:port], or why it is not one.
 */
export function hostURL(typed: string): { url: string } | { error: string } {
  let s = typed.trim();
  if (!s) return { error: t("hostUrlEmpty") };
  if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(s)) s = "http://" + s;
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return { error: t("hostUrlInvalid", { address: typed.trim() }) };
  }
  if (u.protocol !== "http:" && u.protocol !== "https:") return { error: t("hostUrlScheme") };
  if (u.username || u.password) return { error: t("hostUrlUser") };
  if ((u.pathname !== "/" && u.pathname !== "") || u.search || u.hash) return { error: t("hostUrlPath") };
  return { url: u.origin };
}

/**
 * Parses either a plain host address (`hostURL`) or a full pairing link
 * (`https://web.gorex.uk/#host=...&wt=sha256-...` or `?host=...#wt=...`).
 */
export function parsePairingLink(search: string, hash: string): { url: string; certHash?: string; token?: string } | undefined {
  const q = new URLSearchParams(search.startsWith("?") ? search.slice(1) : search);
  const f = new URLSearchParams(hash.startsWith("#") ? hash.slice(1) : hash);
  const rawHost = f.get("host") || q.get("host");
  if (!rawHost) return undefined;
  const r = hostURL(rawHost);
  if (!("url" in r)) return undefined;
  const wt = f.get("wt") || q.get("wt") || undefined;
  // The token only from the fragment, which the browser never sends: a
  // ?k= in the page's own address would reach the web server's logs.
  const k = f.get("k") || undefined;
  return { url: r.url, certHash: wt, ...(k ? { token: k } : {}) };
}

/**
 * A tailcat address, as the host's QR dialog shows it: the rexgo link
 * (`rexgo://tailcat?a=tc…&n=name`) or the bare "tc…" string
 * (docs/WEB-006-tailcat.md). Returns the address and the name the link
 * carries, or undefined when it is not one (a gateway URL then).
 */
export function parseTailcatAddress(typed: string): { address: string; name?: string } | undefined {
  const s = typed.trim();
  if (/^tc[0-9A-Za-z_-]{8,}$/.test(s)) return { address: s };
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return undefined;
  }
  if (u.protocol !== "rexgo:" || u.hostname.toLowerCase() !== "tailcat") return undefined;
  if (u.pathname || u.username || u.password || u.port || u.hash) return undefined;
  const a = u.searchParams.get("a") ?? "";
  if (!/^tc[0-9A-Za-z_-]{8,}$/.test(a)) return undefined;
  const n = u.searchParams.get("n")?.trim() || undefined;
  return { address: a, ...(n ? { name: n } : {}) };
}

/**
 * A host's name until the user gives one, as iOS's HostConfig.name: an IP
 * address as is, else the first label of the DNS name, less the "-gorex"
 * suffix GoRex's built-in Tailscale adds.
 */
export function defaultName(url: string): string {
  const h = new URL(url).hostname.replace(/^\[|\]$/g, "");
  if (/^[\d.]+$|:/.test(h)) return h;
  const label = h.split(".")[0] || h;
  return label.endsWith("-gorex") && label.length > 6 ? label.slice(0, -6) : label;
}

/** The command that makes a host trust this page. */
export function allowCommand(): string {
  return `gorex rexapi web allow ${location.origin}`;
}

/**
 * Whether a browser may let an https page open plain ws:// to host:
 * Chrome's Local Network Access exempts loopback and private IP literals,
 * localhost and .local names from mixed content blocking (behind a
 * permission). Other browsers may still block them.
 */
function mayBeExempt(hostname: string): boolean {
  const h = hostname.replace(/^\[|\]$/g, "").toLowerCase();
  if (h === "localhost" || h.endsWith(".localhost") || h.endsWith(".local") || h === "::1") return true;
  const m = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(h);
  if (m) {
    const [a, b] = [Number(m[1]), Number(m[2])];
    return a === 127 || a === 10 || (a === 172 && b >= 16 && b < 32) || (a === 192 && b === 168) || (a === 169 && b === 254);
  }
  return /^f[cd]/.test(h) || h.startsWith("fe80:");
}

/**
 * What went wrong with a host, for the page to show. Its words are said as
 * they are read (problem() makes them getters), so that a problem shown
 * again after a change of language is in the new one.
 */
export interface Problem {
  readonly title: string;
  readonly text: string;
  /** A command to run on the host, shown to copy. */
  readonly command?: string;
  /** The technical why, behind a Learn more disclosure. */
  readonly details?: string;
}

/** A problem whose title, text and details are said in the page's language each time they are read. */
export function problem(title: () => string, text: () => string, command?: string, details?: () => string): Problem {
  return {
    get title() {
      return title();
    },
    get text() {
      return text();
    },
    command,
    get details() {
      return details?.();
    },
  };
}

/** A host that answers but does not trust this page: the command that makes it, and why, in plain words. */
export function untrusted(text: () => string): Problem {
  return problem(() => t("problemUntrustedTitle"), text, allowCommand(), () => t("problemUntrustedDetails", { origin: location.origin }));
}

/** Whether a host can never be reached from this page: plain http from an https page. */
export function mixedContent(url: string): Problem | undefined {
  const u = new URL(url);
  if (location.protocol !== "https:" || u.protocol !== "http:" || mayBeExempt(u.hostname)) return undefined;
  return mixedProblem;
}

const mixedProblem: Problem = problem(() => t("problemMixedTitle"), () => t("problemMixedText"));

/**
 * Tells why a host's control connection did not open. A WebSocket that
 * fails tells nothing, so this asks the gateway's help document twice: as
 * the page (CORS), which a gateway that trusts the page answers, and
 * without reading it (no-cors), which any server that is there answers.
 */
export async function diagnose(url: string, token?: string): Promise<Problem> {
  const help = withToken(joinHostURL(url, "/api/help"), token);
  const wait = () => AbortSignal.timeout(8000);
  try {
    const r = await fetch(help, { cache: "no-store", signal: wait() });
    if (r.status === 403) {
      let why = "";
      try {
        why = (await r.json()).error ?? "";
      } catch {}
      // The gateway's reason is its own words, in English.
      return problem(() => t("problemRefusedTitle"), () => why || t("problemRefusedText"));
    }
    const status = String(r.status);
    return problem(() => t("problemFailedTitle"), () => t("problemFailedText", { status }));
  } catch {
    // Not trusted, not there, or blocked by the browser.
  }
  try {
    await fetch(help, { mode: "no-cors", cache: "no-store", signal: wait() });
  } catch {
    const u = new URL(url);
    if (location.protocol === "https:" && u.protocol === "http:") return mixedProblem;
    return problem(() => t("problemUnreachableTitle"), () => t("problemUnreachableText", { url }));
  }
  return untrusted(() => t("problemUntrustedText", { url }));
}
