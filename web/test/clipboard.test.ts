import assert from "node:assert/strict";
import { test } from "node:test";
import { dedentSelection, writeClipboard } from "../src/clipboard";

function setupMockDOM(options: {
  isSecureContext: boolean;
  writeText?: (text: string) => Promise<void>;
  execCommand: () => boolean;
}) {
  const events: string[] = [];
  const ta = {
    value: "",
    readOnly: false,
    style: { cssText: "" },
    setAttribute() {},
    focus() { events.push("ta.focus"); },
    select() { events.push("ta.select"); },
    setSelectionRange() {},
    remove() { events.push("ta.remove"); },
  };
  const g = globalThis as Record<string, unknown>;
  const prevWindow = g.window;
  const prevNav = g.navigator;
  const prevDoc = g.document;
  g.window = { isSecureContext: options.isSecureContext };
  Object.defineProperty(g, "navigator", {
    configurable: true,
    value: { clipboard: options.writeText ? { writeText: options.writeText } : undefined },
  });
  g.document = {
    activeElement: undefined,
    createElement: () => ta,
    body: { append() { events.push("body.append"); } },
    execCommand: (cmd: string) => {
      events.push(`execCommand:${cmd}`);
      return options.execCommand();
    },
  };
  return {
    events,
    ta,
    restore() {
      g.window = prevWindow;
      Object.defineProperty(g, "navigator", { configurable: true, value: prevNav });
      g.document = prevDoc;
    },
  };
}

test("writeClipboard runs execCommand synchronously before Clipboard API rejects", async () => {
  let gestureActive = true;
  const dom = setupMockDOM({
    isSecureContext: true,
    writeText: async () => {
      // Simulate async rejection after gesture expires.
      await Promise.resolve();
      throw new DOMException("NotAllowedError");
    },
    execCommand: () => gestureActive,
  });
  try {
    const p = writeClipboard("hello");
    // Simulate synchronous event handler ending right after writeClipboard() is called.
    gestureActive = false;
    const ok = await p;
    assert.equal(ok, true);
    assert.equal(dom.ta.value, "hello");
    assert.ok(dom.events.includes("execCommand:copy"));
  } finally {
    dom.restore();
  }
});

test("writeClipboard returns true when Clipboard API resolves even if execCommand fails", async () => {
  const dom = setupMockDOM({
    isSecureContext: true,
    writeText: async () => {},
    execCommand: () => false,
  });
  try {
    assert.equal(await writeClipboard("world"), true);
  } finally {
    dom.restore();
  }
});

test("writeClipboard returns false when both Clipboard API and execCommand fail", async () => {
  const dom = setupMockDOM({
    isSecureContext: true,
    writeText: async () => { throw new Error("denied"); },
    execCommand: () => false,
  });
  try {
    assert.equal(await writeClipboard("nope"), false);
  } finally {
    dom.restore();
  }
});

test("dedentSelection strips common leading spaces up to startCol on subsequent lines", () => {
  assert.equal(dedentSelection("hello", 5), "hello");
  assert.equal(dedentSelection("     a\n     b", 0), "     a\n     b");
  assert.equal(dedentSelection("cmd one\n     cmd two\n     cmd three", 5), "cmd one\ncmd two\ncmd three");
  assert.equal(dedentSelection("def f():\n      return 1", 4), "def f():\n  return 1");
  assert.equal(dedentSelection("a\n    b\n\n    c", 4), "a\nb\n\nc");
  assert.equal(dedentSelection("a\n  b\n    c", 5), "a\nb\n  c");
  assert.equal(dedentSelection("world\nsecond", 6), "world\nsecond");
  assert.equal(dedentSelection("a\n\n", 4), "a\n\n");
});
