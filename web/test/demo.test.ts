import assert from "node:assert/strict";
import test from "node:test";
import { demoTransport } from "../src/demo";
import { Control, DataStream, TerminalStream } from "../src/rex";

test("demoTransport delivers snapshot after DataStream.open and responds to UTF-8 terminal.write", async () => {
  const tr = demoTransport();
  const c = await Control.open(tr);
  try {
    const listed = (await c.call("session.list")).payload.sessions;
    assert.ok(listed.length >= 1);
    const ticket = (
      await c.call("data.connect", {
        session_id: "sess-gorex",
        block_id: "blk-agent",
        data_ref_id: "terminal",
      })
    ).payload.ticket;
    assert.ok(typeof ticket === "string" && ticket.length > 0);

    const ds = new DataStream(tr);
    let stream: TerminalStream | undefined;
    const chunks: string[] = [];
    let gotSnapshot = false;
    const dec = new TextDecoder();

    ds.onBytes = (b) => {
      assert.ok(stream, "bytes must arrive after DataStream.open resolves and TerminalStream is created");
      for (const item of stream.feed(b)) {
        if (item.kind === "snapshot") gotSnapshot = true;
        if (item.kind === "output") chunks.push(dec.decode(item.data));
      }
    };

    await ds.open(ticket);
    stream = new TerminalStream(ds.nonce);

    // Wait for initial snapshot + banner macrotask.
    await new Promise((r) => setTimeout(r, 25));
    assert.equal(gotSnapshot, true);
    assert.match(chunks.join(""), /GoRex Interactive Demo/);

    // Send plain UTF-8 "help\r" exactly as pane.ts does.
    chunks.length = 0;
    await c.callBlock("write", "sess-gorex", "blk-agent", { data: "help\r" });
    await new Promise((r) => setTimeout(r, 25));
    assert.match(chunks.join(""), /GoRex Demo Shell/);
    ds.close();
  } finally {
    c.close();
  }
});
