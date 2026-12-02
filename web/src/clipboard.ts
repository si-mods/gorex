/**
 * Writes text to the clipboard: starts the Clipboard API where the page has it
 * and, synchronously in the same user gesture, copies via a hidden textarea with
 * execCommand so a rejected Clipboard API promise (e.g. Safari on pointerup)
 * does not lose the gesture before the fallback runs. The keyboard goes back
 * where it was.
 */
export async function writeClipboard(text: string): Promise<boolean> {
  const api = window.isSecureContext && navigator.clipboard?.writeText
    ? navigator.clipboard.writeText(text).then(() => true, () => false)
    : undefined;
  const fallback = copyExec(text);
  if (api && await api) return true;
  return fallback;
}

function copyExec(text: string): boolean {
  const was = typeof HTMLElement !== "undefined" && document.activeElement instanceof HTMLElement
    ? document.activeElement
    : undefined;
  const ta = document.createElement("textarea");
  ta.value = text;
  ta.readOnly = true;
  ta.setAttribute("aria-hidden", "true");
  ta.style.cssText = "position:fixed;left:0;top:0;width:1px;height:1px;padding:0;border:0;opacity:0;pointer-events:none";
  document.body.append(ta);
  ta.focus({ preventScroll: true });
  ta.select();
  ta.setSelectionRange(0, text.length);
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  ta.remove();
  was?.focus({ preventScroll: true });
  return ok;
}

/**
 * Strips common leading spaces (up to startCol) from lines 2..N of a
 * multi-line linear selection that started past column 0, preserving relative
 * indentation and blank lines.
 */
export function dedentSelection(text: string, startCol: number): string {
  if (startCol <= 0 || !text.includes("\n")) return text;
  const lines = text.split("\n");
  let minIndent = startCol;
  let hasNonEmpty = false;
  for (let i = 1; i < lines.length; i++) {
    const line = lines[i];
    if (line === "") continue;
    hasNonEmpty = true;
    let n = 0;
    while (n < line.length && n < minIndent && line.charCodeAt(n) === 32) n++;
    if (n < minIndent) {
      minIndent = n;
      if (minIndent === 0) return text;
    }
  }
  if (!hasNonEmpty || minIndent === 0) return text;
  for (let i = 1; i < lines.length; i++) {
    if (lines[i].length >= minIndent) lines[i] = lines[i].slice(minIndent);
  }
  return lines.join("\n");
}
