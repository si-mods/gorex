package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"gorex/internal/hosts"
)

func TestHostsAddAndRmSSH(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)

	var out, errOut bytes.Buffer
	code, handled := hostsCmd([]string{"add", "--forward-agent", "--json", "Alice Laptop", "ssh://alice@alice-laptop:2222/run/gorex/server.sock"}, &out, &errOut)
	if !handled || code != ExitOK {
		t.Fatalf("hosts add code=%d handled=%v stderr=%q", code, handled, errOut.String())
	}
	var added struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		ForwardAgent bool   `json:"forwardAgent"`
	}
	if err := json.Unmarshal(out.Bytes(), &added); err != nil {
		t.Fatalf("json decode: %v (%q)", err, out.String())
	}
	if added.ID == "" || added.Name != "Alice Laptop" || !added.ForwardAgent {
		t.Fatalf("unexpected added host: %+v", added)
	}

	// Duplicate name is refused.
	out.Reset()
	errOut.Reset()
	code, _ = hostsCmd([]string{"add", "Alice Laptop", "ssh://bob@bob-box"}, &out, &errOut)
	if code != ExitFailed || !strings.Contains(errOut.String(), "already in use") {
		t.Fatalf("duplicate name code=%d stderr=%q", code, errOut.String())
	}

	// Invalid ssh:// address with password is refused.
	out.Reset()
	errOut.Reset()
	code, _ = hostsCmd([]string{"add", "Bad", "ssh://alice:secret@alice-laptop"}, &out, &errOut)
	if code != ExitUsage || !strings.Contains(errOut.String(), "password") {
		t.Fatalf("password ssh address code=%d stderr=%q", code, errOut.String())
	}

	// Saved in hosts.json.
	saved, err := hosts.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].Address != "ssh://alice@alice-laptop:2222/run/gorex/server.sock" || !saved[0].ForwardAgent {
		t.Fatalf("saved hosts = %+v", saved)
	}

	// Remove by name.
	out.Reset()
	errOut.Reset()
	code, _ = hostsCmd([]string{"rm", "Alice Laptop"}, &out, &errOut)
	if code != ExitOK {
		t.Fatalf("hosts rm code=%d stderr=%q", code, errOut.String())
	}
	saved, err = hosts.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 0 {
		t.Fatalf("expected 0 hosts after rm, got %+v", saved)
	}
}
