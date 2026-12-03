// The New Project sheet and Change Folder (docs/MOD-002-projects.md, Desktop): a
// host, a folder browsed through gorex.dir.list, a name. The state is
// projects.ts's FolderBrowser; this draws it, as manage.ts's confirmDanger
// draws its question (the same frosted dialog).
import { el } from "./dom";
import type { HostConn } from "./hostconn";
import { icon } from "./ui";
import { describe } from "./pane";
import { t } from "./i18n";
import { browserCrumbs, collapseCrumbs, defaultHost, FolderBrowser, folderName, hostState, HostState } from "./projects";
import { setTooltip } from "./tooltip";

export interface Chosen {
  conn: HostConn;
  dir: string;
  /** The project's name; empty when the sheet asked for none. */
  name: string;
}

export interface SheetOptions {
  title: string;
  action: string;
  /** Every host's connection, in the sidebar's order. */
  hosts: HostConn[];
  /** The host to start on, when it can be picked. */
  host?: string;
  /** The folder to start in, on that host. */
  dir?: string;
  /** Ask for the project's name, which is the folder's by default. */
  named: boolean;
}

function why(s: HostState, name: string): string {
  return s === "offline" ? t("projectHostOffline", { host: name }) : t("projectHostOld", { host: name });
}

/** Opens the sheet; the choice, or none when it is cancelled. */
export function chooseFolder(o: SheetOptions): Promise<Chosen | undefined> {
  return new Promise((resolve) => {
    const states = o.hosts.map((c) => ({ host: c, state: hostState({ connected: c.state === "connected" && c.live, listsDirs: c.listsDirs, projectsV2: c.v2 }) }));
    const first = defaultHost(states.map((s) => ({ id: s.host.host.id, state: s.state })), o.host);
    let conn = o.hosts.find((c) => c.host.id === first);
    let named = false;
    let shownPath = "";
    let browser: FolderBrowser;

    const d = el("dialog", "confirm project-sheet");
    d.setAttribute("aria-label", o.title);
    const h = el("h2", undefined, o.title);

    const hostLabel = el("label", "sheet-label", t("projectHost"));
    const select = el("select", "sheet-field");
    for (const s of states) {
      const opt = el("option", undefined, s.state === "ok" ? s.host.host.name : why(s.state, s.host.host.name));
      opt.value = s.host.host.id;
      opt.disabled = s.state !== "ok";
      select.append(opt);
    }
    if (conn) select.value = conn.host.id;
    hostLabel.append(select);

    const bar = el("div", "sheet-bar");
    const home = el("button", "icon");
    home.type = "button";
    home.append(icon("house"));
    const homeTip = t("projectHome");
    setTooltip(home, homeTip, "project-dialog");
    home.setAttribute("aria-label", homeTip);
    const up = el("button", "icon");
    up.type = "button";
    up.append(icon("arrow-up"));
    const upTip = t("projectUp");
    setTooltip(up, upTip, "project-dialog");
    up.setAttribute("aria-label", upTip);
    const path = el("input", "sheet-field");
    path.type = "text";
    path.spellcheck = false;
    path.autocomplete = "off";
    path.setAttribute("aria-label", t("projectPath"));
    bar.append(home, up, path);

    const crumbBar = el("nav", "sheet-crumbs");
    crumbBar.setAttribute("aria-label", t("projectCrumbs"));

    const list = el("ul", "sheet-list");
    const note = el("p", "sheet-note");
    const nameLabel = el("label", "sheet-label", t("projectName"));
    const name = el("input", "sheet-field");
    name.type = "text";
    name.autocomplete = "off";
    nameLabel.append(name);
    nameLabel.hidden = !o.named;

    const row = el("div", "confirm-buttons");
    const cancel = el("button", "host-add", t("commonCancel"));
    cancel.type = "button";
    const ok = el("button", "host-add primary", o.action);
    ok.type = "button";
    row.append(cancel, ok);
    d.append(h, hostLabel, bar, crumbBar, list, note, nameLabel, row);

    function draw() {
      const b = browser;
      // The field shows the folder listed; a path being typed stays until another folder is listed.
      const shown = b.atDrives ? t("projectThisPC") : b.path;
      if (shown !== shownPath) {
        shownPath = shown;
        path.value = shown;
      }
      drawCrumbs(b);
      up.disabled = !b.canUp;
      home.disabled = !conn || b.loading;
      if (o.named && !named) name.value = folderName(b.path) || conn?.host.name || "";
      ok.disabled = !conn || !b.canChoose || (o.named && !name.value.trim());
      list.replaceChildren(
        ...b.dirs.map((dir) => {
          const li = el("li");
          const btn = el("button", "sheet-dir");
          btn.type = "button";
          btn.append(icon("folder"), el("span", undefined, dir));
          btn.onclick = () => void b.open(dir);
          li.append(btn);
          return li;
        }),
      );
      const host = conn?.host.name ?? "";
      note.textContent = !conn
        ? t("projectNoHosts")
        : b.error
          ? t("projectListFailed", { error: b.error })
          : b.missing
            ? t("projectFolderMissing", { dir: b.missing, host })
            : b.code === "not_found"
            ? t("projectNotFound", { host })
            : b.code === "denied"
              ? t("projectDenied", { host })
              : b.more
                ? t("projectMore")
                : !b.loading && !b.dirs.length && b.path
                  ? t("projectNoFolders")
                  : "";
    }

    function crumbButton(c: { name: string; path: string }, last: boolean): HTMLElement {
      if (last) {
        const cur = el("span", "sheet-crumb current", c.name);
        cur.setAttribute("aria-current", "location");
        setTooltip(cur, c.name, "project-dialog");
        return cur;
      }
      const btn = el("button", "sheet-crumb", c.name);
      btn.type = "button";
      setTooltip(btn, c.path, "project-dialog");
      btn.onclick = () => void browser.go(c.path);
      return btn;
    }

    /** The breadcrumb: all of it when it fits, else its middle as "…"; the last crumb always, ellipsized only when alone too long. */
    function drawCrumbs(b: FolderBrowser) {
      const cs = browserCrumbs(b.path, b.atDrives, t("projectThisPC"));
      const render = (hidden: number) => {
        const { head, gone, tail } = collapseCrumbs(cs, hidden);
        const nodes: HTMLElement[] = [];
        const add = (n: HTMLElement) => {
          if (nodes.length) nodes.push(icon("chevron-right"));
          nodes.push(n);
        };
        head.forEach((c) => add(crumbButton(c, cs.length === 1)));
        if (gone.length) {
          const more = el("button", "sheet-crumb", "…");
          more.type = "button";
          setTooltip(more, gone.map((c) => c.name).join(" / "), "project-dialog");
          more.onclick = () => void b.go(gone[gone.length - 1].path);
          add(more);
        }
        tail.forEach((c) => add(crumbButton(c, c === cs[cs.length - 1])));
        crumbBar.replaceChildren(...nodes);
      };
      render(0);
      // The bar is laid out once the sheet is open; hide crumbs until the rest fits and the last shows whole.
      const cut = () => {
        const last = crumbBar.lastElementChild as HTMLElement | null;
        return crumbBar.scrollWidth > crumbBar.clientWidth || (!!last && last.scrollWidth > last.clientWidth);
      };
      for (let k = 1; k <= cs.length - 2 && cut(); k++) render(k);
    }

    function start() {
      const c = conn;
      browser = new FolderBrowser(async (p) => {
        if (!c) throw new Error(t("projectNoHosts"));
        try {
          return await c.dirList(p);
        } catch (e) {
          throw new Error(describe(e));
        }
      }, draw);
      draw();
      if (c) void (o.dir && c.host.id === o.host ? browser.goNearest(o.dir) : browser.go(""));
    }

    select.onchange = () => {
      conn = o.hosts.find((c) => c.host.id === select.value);
      named = false;
      start();
    };
    home.onclick = () => void browser.goHome();
    up.onclick = () => void browser.up();
    path.onkeydown = (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        const v = path.value.trim();
        void browser.go(v === t("projectThisPC") ? "/" : v);
      }
    };
    name.oninput = () => {
      named = true;
      draw();
    };
    name.onkeydown = (e) => {
      if (e.key === "Enter" && !ok.disabled) ok.click();
    };

    let answer: Chosen | undefined;
    cancel.onclick = () => d.close();
    ok.onclick = () => {
      if (conn && browser.canChoose) answer = { conn, dir: browser.path, name: o.named ? name.value.trim() : "" };
      d.close();
    };
    d.addEventListener("close", () => {
      d.remove();
      resolve(answer);
    });
    document.body.append(d);
    d.showModal();
    start();
    (o.named ? name : path).focus();
  });
}

export interface SpaceHostChoice {
  id: string;
  name: string;
  checked: boolean;
  projects: number;
}

function buildHostChecklist(choices: SpaceHostChoice[]): { wrap: HTMLElement; checked: Map<string, boolean> } {
  const checked = new Map<string, boolean>(choices.map((h) => [h.id, h.checked]));
  const wrap = el("div", "space-hosts-list");
  wrap.style.display = "flex";
  wrap.style.flexDirection = "column";
  wrap.style.gap = "6px";
  wrap.style.maxHeight = "220px";
  wrap.style.overflowY = "auto";
  wrap.style.marginTop = "6px";
  for (const h of choices) {
    const row = el("label", "space-host-row");
    row.style.display = "flex";
    row.style.alignItems = "center";
    row.style.gap = "8px";
    row.style.padding = "4px 6px";
    row.style.borderRadius = "6px";
    row.style.cursor = "pointer";
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = h.checked;
    const nameEl = el("span", undefined, h.name);
    nameEl.style.flex = "1";
    const hintEl = el("span", "muted", h.projects > 0 ? t("spaceHostsHiddenHint", { n: h.projects }) : "");
    hintEl.style.fontSize = "12px";
    hintEl.style.opacity = "0.75";
    hintEl.hidden = h.checked || h.projects === 0;
    cb.onchange = () => {
      checked.set(h.id, cb.checked);
      hintEl.hidden = cb.checked || h.projects === 0;
    };
    row.append(cb, nameEl, hintEl);
    wrap.append(row);
  }
  return { wrap, checked };
}

/** Dialog for picking which hosts appear in an existing space. */
export function askSpaceHosts(title: string, choices: SpaceHostChoice[], okLabel: string): Promise<Map<string, boolean> | undefined> {
  return new Promise((resolve) => {
    const d = el("dialog", "sheet") as HTMLDialogElement;
    d.setAttribute("aria-label", title);
    const h = el("h2", undefined, title);
    const { wrap, checked } = buildHostChecklist(choices);
    const row = el("div", "confirm-buttons");
    const cancel = el("button", "host-add", t("commonCancel")) as HTMLButtonElement;
    cancel.type = "button";
    const ok = el("button", "host-add primary", okLabel) as HTMLButtonElement;
    ok.type = "button";
    row.append(cancel, ok);
    d.append(h, wrap, row);
    let answer: Map<string, boolean> | undefined;
    cancel.onclick = () => d.close();
    ok.onclick = () => {
      answer = checked;
      d.close();
    };
    d.addEventListener("close", () => {
      d.remove();
      resolve(answer);
    });
    document.body.append(d);
    d.showModal();
  });
}

/** Dialog for New Space… with an optional host checklist when multiple hosts exist. */
export function askNewSpace(hosts: { id: string; name: string }[]): Promise<{ name: string; hidden: Set<string> } | undefined> {
  return new Promise((resolve) => {
    const d = el("dialog", "sheet") as HTMLDialogElement;
    const title = t("spaceNewTitle");
    d.setAttribute("aria-label", title);
    const h = el("h2", undefined, title);
    const input = el("input", "sheet-field") as HTMLInputElement;
    input.type = "text";
    input.placeholder = t("spaceNameLabel");
    input.setAttribute("aria-label", t("spaceNameLabel"));
    input.style.width = "100%";
    const body = el("div", "sheet-body");
    body.append(input);
    let checkedMap = new Map<string, boolean>();
    if (hosts.length > 1) {
      const lbl = el("div", "muted", t("spaceHostsLabel"));
      lbl.style.marginTop = "12px";
      lbl.style.fontSize = "12px";
      const list = buildHostChecklist(hosts.map((host) => ({ id: host.id, name: host.name, checked: true, projects: 0 })));
      checkedMap = list.checked;
      body.append(lbl, list.wrap);
    }
    const row = el("div", "confirm-buttons");
    const cancel = el("button", "host-add", t("commonCancel")) as HTMLButtonElement;
    cancel.type = "button";
    const ok = el("button", "host-add primary", t("spaceCreate")) as HTMLButtonElement;
    ok.type = "button";
    ok.disabled = true;
    const sync = () => {
      ok.disabled = !input.value.trim();
    };
    input.oninput = sync;
    input.onkeydown = (e) => {
      if (e.key === "Enter" && !ok.disabled) ok.click();
    };
    row.append(cancel, ok);
    d.append(h, body, row);
    let answer: { name: string; hidden: Set<string> } | undefined;
    cancel.onclick = () => d.close();
    ok.onclick = () => {
      const name = input.value.trim();
      if (!name) return;
      const hidden = new Set<string>();
      for (const [id, on] of checkedMap) if (!on) hidden.add(id);
      answer = { name, hidden };
      d.close();
    };
    d.addEventListener("close", () => {
      d.remove();
      resolve(answer);
    });
    document.body.append(d);
    d.showModal();
    input.focus();
  });
}
