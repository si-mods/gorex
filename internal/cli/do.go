package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"gorex/internal/hosts"
	"gorex/internal/rex"
	"gorex/internal/rexapi"
)

// doCmd calls one method of the Rex API gateway: this machine's gateway by
// default, or the one at -S's address. It is the friendly form of
// `gorex rexapi call` for the methods an agent or a script uses, such as
// client.url.open.
func doCmd(args []string, out, errOut io.Writer) (int, bool) {
	if serverTarget == "" && len(args) >= 2 && (args[0] == "-S" || args[0] == "--server") {
		serverTarget, args = strings.TrimSpace(args[1]), args[2:]
	}
	fs := flagSet("do", errOut)
	sid := fs.String("s", "", "the session, as session_id")
	client := fs.String("c", "", "the client, as client_id")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	usage := func() (int, bool) {
		fmt.Fprintln(errOut, "gorex do: use `gorex do [-S HOST] [-s SESSION] [-c CLIENT] [--json] METHOD [KEY=VALUE...]`")
		return ExitUsage, true
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return usage()
	}
	method := rest[0]
	payload := map[string]any{}
	for _, pair := range rest[1:] {
		k, v, ok := strings.Cut(pair, "=")
		if !ok || k == "" {
			fmt.Fprintf(errOut, "gorex do: %q is not KEY=VALUE\n", pair)
			return ExitUsage, true
		}
		payload[k] = jsonValue(v)
	}
	if *sid != "" {
		payload["session_id"] = *sid
	}
	if *client != "" {
		payload["client_id"] = *client
	}
	endpoint, code := gatewayEndpoint(errOut)
	if endpoint == "" {
		return code, true
	}
	var body any
	if len(payload) > 0 {
		body = payload
	}
	// client.perform may wait its own 120 seconds; the connection waits more.
	raw, apiErr, err := rexapi.CallGateway(endpoint, method, body, 150*time.Second)
	if err != nil {
		fmt.Fprintln(errOut, "gorex do:", err)
		return ExitServer, true
	}
	if apiErr != nil {
		if *asJSON {
			WriteJSON(out, map[string]any{"error": apiErr})
		}
		fmt.Fprintf(errOut, "gorex: %s: %s\n", apiErr.Code, apiErr.Message)
		return ExitFailed, true
	}
	var res any
	if err := json.Unmarshal(raw, &res); err != nil {
		fmt.Fprintln(errOut, "gorex do: the gateway's answer is not JSON")
		return ExitFailed, true
	}
	if *asJSON {
		WriteJSON(out, res)
		return ExitOK, true
	}
	if m, ok := res.(map[string]any); ok {
		if opened, ok := m["opened"].(string); ok {
			fmt.Fprintln(out, opened)
			return ExitOK, true
		}
	}
	WriteJSON(out, res)
	return ExitOK, true
}

// jsonValue reads a KEY=VALUE value: a number, true, false, null or a
// quoted string as JSON has it, anything else as the string it is, so that
// url=https://example.com stays what the user typed.
func jsonValue(v string) any {
	var parsed any
	if err := json.Unmarshal([]byte(v), &parsed); err == nil {
		return parsed
	}
	return v
}

// isGatewayEndpoint tells whether s names a gateway itself: a Unix socket
// path, a unix:// or http(s):// URL, or host:port.
func isGatewayEndpoint(s string) bool {
	if strings.HasPrefix(s, "unix://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return true
	}
	if _, _, err := net.SplitHostPort(s); err == nil {
		return true
	}
	return strings.ContainsAny(s, `/\`)
}

// gatewayEndpoint is the gateway -S names: this machine's local socket
// without -S, an endpoint a saved host's address is, or -S itself.
func gatewayEndpoint(errOut io.Writer) (string, int) {
	if serverTarget == "" {
		return rexapi.SocketPath(), ExitOK
	}
	if isGatewayEndpoint(serverTarget) {
		return serverTarget, ExitOK
	}
	file, err := hosts.Load(rex.Dir())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return "", ExitFailed
	}
	var found []hosts.Host
	for _, h := range file {
		if strings.EqualFold(h.Name, serverTarget) || strings.EqualFold(h.Alias, serverTarget) {
			found = append(found, h)
		}
	}
	switch {
	case len(found) == 0:
		fmt.Fprintf(errOut, "gorex do: no host %q and not a gateway address; name one as -S host:port, -S http://host:port or -S unix://PATH\n", serverTarget)
		return "", ExitTarget
	case len(found) > 1:
		fmt.Fprintf(errOut, "gorex do: host %q is ambiguous\n", serverTarget)
		return "", ExitTarget
	}
	if isGatewayEndpoint(found[0].Address) {
		return found[0].Address, ExitOK
	}
	fmt.Fprintf(errOut, "gorex do: %s is a tailcat host, and its gateway takes a key this command does not carry; name its Rex API address instead, as -S HOST:PORT or -S http://HOST:PORT, or run gorex do on that host\n", serverTarget)
	return "", ExitTarget
}
