package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"gorex/internal/rexapi"
)

// copyStdin and copyStdinIsTTY are overridden in tests.
var (
	copyStdin      io.Reader = os.Stdin
	copyStdinIsTTY           = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
)

// copyCmd writes UTF-8 text to a connected app client's clipboard through
// the Rex API gateway's client.clipboard.write method (docs/MOD-026-client-clipboard.md).
func copyCmd(args []string, out, errOut io.Writer) (int, bool) {
	if serverTarget == "" && len(args) >= 2 && (args[0] == "-S" || args[0] == "--server") {
		serverTarget, args = strings.TrimSpace(args[1]), args[2:]
	}
	fs := flagSet("copy", errOut)
	client := fs.String("c", "", "the client, as client_id")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	usage := func() (int, bool) {
		fmt.Fprintln(errOut, "gorex copy: use `gorex copy [-S HOST] [-c CLIENT] [--json] [TEXT...]` or pipe stdin")
		return ExitUsage, true
	}
	var text string
	if rest := fs.Args(); len(rest) > 0 {
		text = strings.Join(rest, " ")
	} else {
		if copyStdinIsTTY() {
			return usage()
		}
		b, err := io.ReadAll(io.LimitReader(copyStdin, rexapi.MaxClipboardBytes+1))
		if err != nil {
			fmt.Fprintln(errOut, "gorex copy:", err)
			return ExitFailed, true
		}
		text = string(b)
	}
	if text == "" {
		fmt.Fprintln(errOut, "gorex copy: text is empty")
		return ExitUsage, true
	}
	if !utf8.ValidString(text) {
		fmt.Fprintln(errOut, "gorex copy: text must be valid UTF-8")
		return ExitUsage, true
	}
	if len(text) > rexapi.MaxClipboardBytes {
		fmt.Fprintf(errOut, "gorex copy: text is longer than %d bytes\n", rexapi.MaxClipboardBytes)
		return ExitUsage, true
	}
	endpoint, code := gatewayEndpoint(errOut)
	if endpoint == "" {
		return code, true
	}
	payload := map[string]any{"text": text}
	if id := strings.TrimSpace(*client); id != "" {
		payload["client_id"] = id
	}
	raw, apiErr, err := rexapi.CallGateway(endpoint, "client.clipboard.write", payload, 30*time.Second)
	if err != nil {
		fmt.Fprintln(errOut, "gorex copy:", err)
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
		fmt.Fprintln(errOut, "gorex copy: the gateway's answer is not JSON")
		return ExitFailed, true
	}
	if *asJSON {
		WriteJSON(out, res)
		return ExitOK, true
	}
	fmt.Fprintln(out, "copied")
	return ExitOK, true
}
