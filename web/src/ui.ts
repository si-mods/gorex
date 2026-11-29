// Shared DOM UI primitives (icons, check column, copyable command box).
import { el } from "./dom";
import { localize, t } from "./i18n";

/** A lucide icon of the repo, drawn in the text's colour; "tailscale" is Tailscale's own mark. */
export function icon(name: string): HTMLElement {
  if (name === "tailscale") return tailscaleMark();
  const i = el("i", "pane-icon");
  i.style.setProperty("--icon", `url(icons/${name}.svg)`);
  return i;
}

/**
 * Tailscale's mark, from its media kit (tailscale.com/press,
 * Tailscale_icon_*_rgb.svg): nine dots, the T solid and the rest at 40%,
 * in the text's colour. Inline, as one colour at two opacities is not a mask.
 */
function tailscaleMark(): HTMLElement {
  const i = el("i", "pane-icon ts-mark");
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 169 169");
  svg.setAttribute("aria-hidden", "true");
  const solid = new Set(["0,1", "1,1", "2,1", "1,2"]);
  for (let col = 0; col < 3; col++)
    for (let row = 0; row < 3; row++) {
      const c = document.createElementNS(ns, "circle");
      c.setAttribute("cx", String(30.5 + 54 * col));
      c.setAttribute("cy", String(30.5 + 54 * row));
      c.setAttribute("r", "18");
      c.setAttribute("fill", "currentColor");
      if (!solid.has(`${col},${row}`)) c.setAttribute("fill-opacity", "0.4");
      svg.append(c);
    }
  i.append(svg);
  return i;
}

/** The check column of a picker row: a check mark when chosen, else the same width empty. */
export function check(on: boolean): HTMLElement {
  const c = el("span", "theme-check");
  if (on) c.append(icon("check"));
  return c;
}

/** A command in a box, with a button that copies it. */
export function commandBox(command: string): HTMLElement {
  const box = el("div", "command");
  const code = el("code", "", command);
  const copy = el("button", "command-copy");
  copy.type = "button";
  localize(copy, (b) => (b.textContent = t("commonCopy")));
  copy.onclick = async () => {
    try {
      await navigator.clipboard.writeText(command);
      copy.textContent = t("commonCopied");
    } catch {
      getSelection()?.selectAllChildren(code);
      copy.textContent = t("commonSelected");
    }
    setTimeout(() => (copy.textContent = t("commonCopy")), 1500);
  };
  box.append(code, copy);
  return box;
}
