import assert from "node:assert/strict";
import { test } from "node:test";
import { programName, programOf } from "../src/programs";

test("programName prefers script over interpreter argv0 and strips extensions", () => {
  assert.equal(programName({ script: "/Users/alice/.local/bin/hermes", argv0: "python3", name: "Python" }), "hermes");
  assert.equal(programName({ script: "hermes", argv0: "/Users/alice/.hermes/tools/bin/python3", name: "hermes" }), "hermes");
  assert.equal(programName({ script: "C:\\Users\\alice\\venv\\Scripts\\hermes-script.py", argv0: "python.exe", name: "python" }), "hermes");
  assert.equal(programName({ argv0: "C:\\Users\\alice\\.local\\bin\\claude.exe", name: "x" }), "claude");
  assert.equal(programName({ argv0: "", name: "claude" }), "claude");
});

test("programOf resolves Hermes aliases and versioned Python binaries", () => {
  const hermes = programOf("hermes");
  assert.equal(hermes.name, "Hermes");
  assert.equal(hermes.tileBg, 0xffffff);
  assert.equal(hermes.tileFg, 0x000000);
  assert.equal(hermes.tileBorder, true);
  assert.equal(programOf("hermes-agent").name, "Hermes");
  assert.equal(programOf("hermes-acp").name, "Hermes");
  assert.equal(programOf("python3.12").name, "Python");
  assert.equal(programOf("python3.13t").name, "Python");
});
