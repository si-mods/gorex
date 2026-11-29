package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"gorex/internal/hosts"
	"gorex/internal/rex"
	"gorex/internal/rexapi"
)

// savedHost is a remote host as hosts.json keeps it. Address is a secret
// and is never printed here.
type savedHost = hosts.Host

func hostsCmd(args []string, out, errOut io.Writer) (int, bool) {
	if len(args) > 0 {
		switch args[0] {
		case "ls":
			args = args[1:]
		case "add":
			return hostsAddCmd(args[1:], out, errOut)
		case "rm", "remove":
			return hostsRmCmd(args[1:], out, errOut)
		}
	}
	fs := flagSet("hosts", errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	probe := fs.Bool("probe", false, "dial peers to report reachability, OS, agents, and projects")
	timeout := fs.Duration("timeout", 5*time.Second, "per-host probe timeout")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintln(errOut, "gorex hosts: use `gorex hosts [ls] [--probe] [--timeout D] [--json]` or `gorex hosts add <name> <address>` or `gorex hosts rm <name|id>`")
		return ExitUsage, true
	}
	if *probe && *timeout <= 0 {
		fmt.Fprintln(errOut, "gorex hosts: --timeout must be positive")
		return ExitUsage, true
	}
	f, err := hosts.Load(rex.Dir())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	if *probe {
		cands := collectProbeCandidates(f, probeTailnetHosts())
		probed := probeHosts(cands, *timeout)
		if *asJSON {
			WriteJSON(out, probed)
			return ExitOK, true
		}
		writeProbedHostsTable(out, probed)
		return ExitOK, true
	}
	if *asJSON {
		type shown struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Alias string `json:"alias,omitempty"`
		}
		shownHosts := make([]shown, 0, len(f))
		for _, h := range f {
			shownHosts = append(shownHosts, shown{ID: h.ID, Name: h.Name, Alias: h.Alias})
		}
		WriteJSON(out, shownHosts)
		return ExitOK, true
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tALIAS\tID")
	for _, h := range f {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", printable(h.Name), printable(h.Alias), h.ID)
	}
	tw.Flush()
	return ExitOK, true
}

func hostsAddCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("hosts add", errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	forwardAgent := fs.Bool("forward-agent", false, "opt this host into SSH agent forwarding")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if len(fs.Args()) != 2 {
		fmt.Fprintln(errOut, "gorex hosts add: use `gorex hosts add [--forward-agent] [--json] <name> <address>`")
		return ExitUsage, true
	}
	name := strings.TrimSpace(fs.Arg(0))
	addr := strings.TrimSpace(fs.Arg(1))
	if name == "" {
		fmt.Fprintln(errOut, "gorex hosts add: host name cannot be empty")
		return ExitUsage, true
	}
	if rex.IsSSHAddress(addr) {
		if _, err := rex.ParseSSHAddress(addr); err != nil {
			fmt.Fprintf(errOut, "gorex hosts add: %v\n", err)
			return ExitUsage, true
		}
	} else if !rex.ValidRemoteAddress(addr) {
		fmt.Fprintln(errOut, "gorex hosts add: address must be an ssh://[user@]host[:port][/socket] or tailcat address")
		return ExitUsage, true
	}

	// If the desktop app is running, route through its server command channel
	// so the app's in-memory host list stays the single writer of hosts.json.
	if local, err := rex.ConnectExisting(); err == nil {
		res, cerr := local.Command(rex.LayoutCommand{
			Op:           "hosts.add",
			Name:         name,
			Host:         addr,
			ForwardAgent: *forwardAgent,
		})
		local.Close()
		if cerr == nil && res.Code != "desktop_unavailable" {
			if res.Code != "" {
				fmt.Fprintf(errOut, "gorex hosts add: %s\n", res.Error)
				return ExitFailed, true
			}
			if *asJSON {
				WriteJSON(out, struct {
					ID           string `json:"id"`
					Name         string `json:"name"`
					ForwardAgent bool   `json:"forwardAgent,omitempty"`
				}{ID: res.New, Name: name, ForwardAgent: *forwardAgent})
				return ExitOK, true
			}
			fmt.Fprintf(out, "added %s (%s)\n", printable(name), res.New)
			return ExitOK, true
		}
	}

	dir := rex.Dir()
	list, err := hosts.Load(dir)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	for _, h := range list {
		if h.Address == addr {
			fmt.Fprintf(errOut, "gorex hosts add: host with this address is already saved as %q\n", h.Label())
			return ExitFailed, true
		}
		if strings.EqualFold(h.Name, name) || (h.Alias != "" && strings.EqualFold(h.Alias, name)) {
			fmt.Fprintf(errOut, "gorex hosts add: host name %q is already in use\n", name)
			return ExitFailed, true
		}
	}
	var idBytes [6]byte
	_, _ = rand.Read(idBytes[:])
	added := hosts.Host{
		ID:           hex.EncodeToString(idBytes[:]),
		Name:         name,
		Address:      addr,
		ForwardAgent: *forwardAgent,
	}
	list = append(list, added)
	if err := hosts.Save(dir, list); err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	if *asJSON {
		WriteJSON(out, struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			ForwardAgent bool   `json:"forwardAgent,omitempty"`
		}{ID: added.ID, Name: added.Name, ForwardAgent: added.ForwardAgent})
		return ExitOK, true
	}
	fmt.Fprintf(out, "added %s (%s)\n", printable(added.Name), added.ID)
	return ExitOK, true
}

func hostsRmCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("hosts rm", errOut)
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if len(fs.Args()) != 1 {
		fmt.Fprintln(errOut, "gorex hosts rm: use `gorex hosts rm [--json] <name|id>`")
		return ExitUsage, true
	}
	target := strings.TrimSpace(fs.Arg(0))
	if local, err := rex.ConnectExisting(); err == nil {
		res, cerr := local.Command(rex.LayoutCommand{Op: "hosts.rm", Host: target})
		local.Close()
		if cerr == nil && res.Code != "desktop_unavailable" {
			if res.Code == "host_not_found" {
				fmt.Fprintf(errOut, "gorex hosts rm: no host %q\n", target)
				return ExitTarget, true
			}
			if res.Code != "" {
				fmt.Fprintf(errOut, "gorex hosts rm: %s\n", res.Error)
				return ExitFailed, true
			}
			if *asJSON {
				WriteJSON(out, struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				}{ID: res.New, Name: res.Name})
				return ExitOK, true
			}
			fmt.Fprintf(out, "removed %s (%s)\n", printable(res.Name), res.New)
			return ExitOK, true
		}
	}

	dir := rex.Dir()
	list, err := hosts.Load(dir)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	idx := slices.IndexFunc(list, func(h hosts.Host) bool {
		return h.ID == target || strings.EqualFold(h.Name, target) || (h.Alias != "" && strings.EqualFold(h.Alias, target))
	})
	if idx < 0 {
		fmt.Fprintf(errOut, "gorex hosts rm: no host %q\n", target)
		return ExitTarget, true
	}
	removed := list[idx]
	list = slices.Delete(list, idx, idx+1)
	if err := hosts.Save(dir, list); err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	if rex.IsSSHAddress(removed.Address) {
		rex.CloseSSHHost(removed.Address)
	}
	if *asJSON {
		WriteJSON(out, struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{ID: removed.ID, Name: removed.Name})
		return ExitOK, true
	}
	fmt.Fprintf(out, "removed %s (%s)\n", printable(removed.Label()), removed.ID)
	return ExitOK, true
}

// pairCmd is "gorex pair": it prints the QR code another device scans to
// reach a server in Rex, the tailnet address that holds no credential:
// this machine's, or with -S a host's, which its hello carries.
func pairCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("pair", errOut)
	asJSON := fs.Bool("json", false, "print the address as JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintln(errOut, "gorex pair: use `gorex [-S HOST] pair [--json]`")
		return ExitUsage, true
	}
	url := ""
	if serverTarget == "" {
		// The gateway knows this machine's address; the server's own
		// hello leaves it out, so that it never waits on the gateway.
		found, err := rexapi.PairAddress()
		if err != nil {
			fmt.Fprintln(errOut, "gorex pair:", err)
			return ExitFailed, true
		}
		url = found
	} else {
		c, code := connect(errOut)
		if c == nil {
			return code, true
		}
		defer c.Close()
		h, err := c.Hello()
		if err != nil {
			fmt.Fprintln(errOut, "gorex pair:", err)
			return ExitServer, true
		}
		if h.RexPairURL == "" {
			fmt.Fprintf(errOut, "gorex pair: %s sends no pairing address: its built-in Tailscale is off or not signed in, or its tailnet HTTPS address is not ready\n", serverTarget)
			return ExitFailed, true
		}
		url = h.RexPairURL
	}
	if err := writePair(out, url, *asJSON); err != nil {
		fmt.Fprintln(errOut, "gorex pair:", err)
		return ExitFailed, true
	}
	return ExitOK, true
}

// writePair prints the address as JSON, or as the QR code that holds it
// with the line that says what to scan it with.
func writePair(out io.Writer, url string, asJSON bool) error {
	if asJSON {
		return WriteJSON(out, map[string]string{"url": url})
	}
	art, err := rexapi.RenderQR(url)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, art); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "\nScan with Rex on a device on the same tailnet: %s\n", url)
	return err
}

// contextValue keeps an environment value from adding lines or prompt text
// to an agent's context.
func contextValue(s string) string {
	s = printable(s)
	if len(s) > 128 {
		s = s[:128]
	}
	return s
}

// printable keeps a name from moving the cursor or changing the title.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}
