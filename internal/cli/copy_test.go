package cli

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"gorex/internal/rexapi"
)

// connectFakeAppClient dials the test gateway's /api/control as an app client
// at API revision 19, answers one clipboard.write call with reply, and returns
// its client_id and a channel that receives the copied text.
func connectFakeAppClient(t *testing.T, sock string) (string, <-chan string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	hc := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	ws, resp, err := websocket.Dial(ctx, "ws://localhost/api/control", &websocket.DialOptions{
		HTTPClient:   hc,
		Subprotocols: []string{"rex.control.v1"},
	})
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	if err != nil {
		t.Fatalf("dial fake app: %v", err)
	}
	t.Cleanup(func() { ws.Close(websocket.StatusNormalClosure, "") })

	hello, _ := json.Marshal(map[string]any{
		"type":         "hello",
		"api_revision": 19,
		"client":       map[string]any{"kind": "app", "platform": "linux", "name": "alice-iphone", "version": "test"},
	})
	if err := ws.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatalf("write hello: %v", err)
	}
	_, raw, err := ws.Read(ctx)
	if err != nil {
		t.Fatalf("read welcome: %v", err)
	}
	var welcome struct {
		Type   string `json:"type"`
		Client struct {
			ID string `json:"id"`
		} `json:"client"`
	}
	if err := json.Unmarshal(raw, &welcome); err != nil || welcome.Type != "welcome" || welcome.Client.ID == "" {
		t.Fatalf("welcome = %s, %v", raw, err)
	}

	got := make(chan string, 4)
	go func() {
		for {
			_, msg, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			var env struct {
				Type    string `json:"type"`
				Payload struct {
					Type    string         `json:"type"`
					Payload map[string]any `json:"payload"`
				} `json:"payload"`
			}
			if json.Unmarshal(msg, &env) != nil || env.Type != "event" || env.Payload.Type != "client_perform_requested" {
				continue
			}
			p := env.Payload.Payload
			if p["action"] != "clipboard.write" {
				continue
			}
			argsMap, _ := p["args"].(map[string]any)
			text, _ := argsMap["text"].(string)
			got <- text
			reply, _ := json.Marshal(map[string]any{
				"type":   "request",
				"id":     "reply-" + p["call_id"].(string),
				"method": "client.reply",
				"payload": map[string]any{
					"call_id": p["call_id"],
					"result":  map[string]any{"copied": true, "bytes": len(text)},
				},
			})
			_ = ws.Write(context.Background(), websocket.MessageText, reply)
		}
	}()
	return welcome.Client.ID, got
}

func TestCopy(t *testing.T) {
	c := startServer(t)
	startGateway(t, c)
	sock := os.Getenv("GOREX_REXAPI_SOCKET")

	origStdin, origTTY := copyStdin, copyStdinIsTTY
	t.Cleanup(func() {
		copyStdin = origStdin
		copyStdinIsTTY = origTTY
	})

	// TTY with no args exits usage without dialing the gateway.
	copyStdinIsTTY = func() bool { return true }
	if code, _, _, errOut := runMain(t, "copy"); code != ExitUsage || !strings.Contains(errOut, "gorex copy") {
		t.Fatalf("copy tty no args: %d %s", code, errOut)
	}

	// Empty stdin exits usage.
	copyStdinIsTTY = func() bool { return false }
	copyStdin = strings.NewReader("")
	if code, _, _, errOut := runMain(t, "copy"); code != ExitUsage || !strings.Contains(errOut, "empty") {
		t.Fatalf("copy empty stdin: %d %s", code, errOut)
	}

	// Invalid UTF-8 exits usage.
	copyStdin = strings.NewReader(string([]byte{0xff, 0xfe}))
	if code, _, _, errOut := runMain(t, "copy"); code != ExitUsage || !strings.Contains(errOut, "UTF-8") {
		t.Fatalf("copy invalid utf-8: %d %s", code, errOut)
	}

	// Oversized input exits usage before reaching the gateway.
	copyStdin = strings.NewReader(strings.Repeat("x", rexapi.MaxClipboardBytes+1))
	if code, _, _, errOut := runMain(t, "copy"); code != ExitUsage || !strings.Contains(errOut, "longer than") {
		t.Fatalf("copy oversized: %d %s", code, errOut)
	}

	// Remote Control off returns remote_control_off.
	code, _, _, errOut := runMain(t, "copy", "hello")
	if code != ExitFailed || !strings.Contains(errOut, "remote_control_off") {
		t.Fatalf("copy remote_control_off: %d %s", code, errOut)
	}

	// Enable Remote Control and attach a fake app client.
	if err := c.RemoteControl(true); err != nil {
		t.Fatalf("RemoteControl: %v", err)
	}
	t.Cleanup(func() { _ = c.RemoteControl(false) })
	clientID, copied := connectFakeAppClient(t, sock)

	// Positional arguments joined with a space.
	code, _, out, errOut := runMain(t, "copy", "hello", "world")
	if code != ExitOK || strings.TrimSpace(out) != "copied" {
		t.Fatalf("copy args: %d out=%q err=%q", code, out, errOut)
	}
	if got := <-copied; got != "hello world" {
		t.Fatalf("copied args = %q, want %q", got, "hello world")
	}

	// Multiline stdin with --json and explicit -c.
	copyStdin = strings.NewReader("line 1\nline 2\n")
	code, _, out, errOut = runMain(t, "copy", "-c", clientID, "--json")
	if code != ExitOK {
		t.Fatalf("copy stdin --json: %d err=%q", code, errOut)
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(out), &res); err != nil || res["copied"] != true || res["bytes"] != float64(14) {
		t.Fatalf("copy --json = %q (%v)", out, err)
	}
	if got := <-copied; got != "line 1\nline 2\n" {
		t.Fatalf("copied stdin = %q", got)
	}

	// Built-in skill guide documents gorex copy.
	if code, _, skillOut, errOut := runMain(t, "__internal", "skill"); code != ExitOK || !strings.Contains(skillOut, "gorex copy") {
		t.Fatalf("skill guide missing gorex copy: code=%d err=%q", code, errOut)
	}
}
