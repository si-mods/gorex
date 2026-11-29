// Package hosts is the app's hosts.json: the remote hosts of the window,
// which the app writes and the CLI and the session server read. Its
// addresses are secrets, readable by the user only, never logged.
package hosts

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gorex/internal/atomicfile"
)

// Host is a remote host as hosts.json keeps it.
type Host struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Alias is the name the user gave the host here, "" for none: the
	// tailnet sets Name, never this.
	Alias   string `json:"alias,omitempty"`
	Address string `json:"address"`
	// TailnetOpened tells that the host is the user's, not the tailnet's
	// discovery: the user added it from the add sheet, or, in a file of
	// before, opened one discovery had saved. The app leaves out, as it
	// loads the file, a host of a tailnet address with none of this, no
	// alias and no icon (keptHosts), and offers the machine again.
	TailnetOpened bool `json:"tailnetOpened,omitempty"`
	// Machine is the machine the host is (rex.Hello.Machine), as it said
	// when it last connected: the Rex API names the host's panes by it,
	// for a phone that connects to that machine too.
	Machine string `json:"machine,omitempty"`
	// Glyph is the icon of the machine, as its last hello described it,
	// "" before (hostConn.remoteGlyph).
	Glyph string `json:"glyph,omitempty"`
	// Icon is the icon the user chose for the host (hostIcons), "" to
	// follow its machine's, Glyph.
	Icon string `json:"icon,omitempty"`
	// Kills are the sessions closed here while the host was away, to end
	// there once connected again, though GoRex quit meanwhile.
	Kills []string `json:"kills,omitempty"`
	// ForwardAgent opts this host into SSH agent forwarding when the global
	// switch is also enabled (docs/NET-005-desktop-ssh-and-agent.md).
	// Defaults to false on older hosts.json files.
	ForwardAgent bool `json:"forwardAgent,omitempty"`
}

// Label is the name the host shows by: its alias, else its name.
func (h Host) Label() string { return cmp.Or(h.Alias, h.Name) }

// File is hosts.json.
type File struct {
	Hosts []Host `json:"hosts"`
}

// ErrInvalid is a hosts.json that does not parse.
var ErrInvalid = errors.New("hosts.json is not valid")

// Path is the hosts file of the data directory dir.
func Path(dir string) string { return filepath.Join(dir, "hosts.json") }

// Load reads the hosts of dir; none when the file does not exist. A host
// a coordinator network brought ("net:" and its key) went with the
// networks, and no machine admits it as a member any more: it, and a host
// no ID or address, is left out. The file is only read; a caller that
// finds ErrInvalid decides whether to move it aside.
func Load(dir string) ([]Host, error) {
	b, err := os.ReadFile(Path(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, ErrInvalid
	}
	return slices.DeleteFunc(f.Hosts, func(h Host) bool {
		return h.ID == "" || h.Address == "" || strings.HasPrefix(h.ID, "net:")
	}), nil
}

// Save writes hosts to dir, readable by the user only, atomically. It does
// not write over a file it cannot read, nor one that does not parse.
func Save(dir string, list []Host) error {
	b, err := json.MarshalIndent(File{list}, "", "  ")
	if err != nil {
		return err
	}
	path := Path(dir)
	if old, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(old, &File{}) != nil {
			return errors.New("gorex: hosts.json is not valid: not writing over it")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return atomicfile.Write(path, b, 0o600)
}
