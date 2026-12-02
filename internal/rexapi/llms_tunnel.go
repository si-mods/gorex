package rexapi

// llmsTunnel documents tunnels on Unix sockets, which the help document
// the server embeds predates. GoRex serves them at revision 19.
var llmsTunnel = []byte(`
## Tunnel Unix Sockets

A tunnel can use a Unix socket where it used a TCP address. Each flavor takes ` + "`" + `path` + "`" + ` in place
of its address; giving both is an error.

- ` + "`" + `dial` + "`" + ` with ` + "`" + `path` + "`" + ` connects to that socket for each stream the owner opens, in place of ` + "`" + `host` + "`" + `
  and ` + "`" + `port` + "`" + `. It need not exist when the block is created.
- ` + "`" + `listen` + "`" + ` with ` + "`" + `path` + "`" + ` listens there, in place of ` + "`" + `address` + "`" + ` and ` + "`" + `port` + "`" + `.

` + "`" + `path` + "`" + ` is absolute, or starts with ` + "`" + `~/` + "`" + ` for the server account's home; it is resolved once,
at creation, and may not contain ` + "`" + `:` + "`" + `. ` + "`" + `info` + "`" + ` reports the resolved path in ` + "`" + `target` + "`" + ` (dial) or
` + "`" + `address` + "`" + ` (listen), and the option as sent in ` + "`" + `requested_path` + "`" + `, which is left out for a
TCP tunnel.

A listening socket is created with mode 0600 and missing parent directories with 0700. A stale socket
that nothing listens on is replaced; a socket in use fails with ` + "`" + `conflict` + "`" + `, and any other file
with ` + "`" + `bad_request` + "`" + `. The socket is removed when the block closes. ` + "`" + `connection_requested` + "`" + ` has an
empty ` + "`" + `peer` + "`" + ` for a connection to a socket.

A Windows server refuses ` + "`" + `path` + "`" + ` as a bad request: Unix sockets are not supported there. GoRex does
not yet port the ` + "`" + `ssh_agent` + "`" + ` option of a listen tunnel.
`)
