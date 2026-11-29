package cli

import (
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"gorex/internal/rex"
)

// lifecycleCmd drives the server's lifecycle protocol
// (docs/MOD-017-lifecycle.md): the tabs it creates for callers, their
// states, and their close and reap. Spawning stays behind delegate, which
// maps its flags onto a spawn.

func lifecycleCmd(args []string, out, errOut io.Writer) (int, bool) {
	if len(args) == 0 {
		lifecycleUsage(errOut)
		return ExitUsage, true
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "list", "ls":
		return lifecycleListCmd(rest, out, errOut)
	case "get", "show":
		return lifecycleGetCmd(rest, out, errOut)
	case "close":
		return lifecycleCloseCmd(rest, out, errOut)
	case "reap":
		return lifecycleReapCmd(rest, out, errOut)
	case "help", "-h", "--help":
		lifecycleUsage(out)
		return ExitOK, true
	}
	fmt.Fprintf(errOut, "gorex lifecycle: unknown command %q\n", sub)
	lifecycleUsage(errOut)
	return ExitUsage, true
}

func lifecycleUsage(w io.Writer) {
	fmt.Fprint(w, `gorex lifecycle — the tabs the server manages for callers

Usage:
  gorex lifecycle list [--owner OWNER] [--prefix PREFIX] [--state STATE]... [--project PROJECT] [--space SPACE] [--json]
  gorex lifecycle get ID [--owner OWNER] [--capture] [--json]
  gorex lifecycle close ID [--owner OWNER] [--keep-branch] [--force] [--json]
  gorex lifecycle reap [--owner OWNER] [--prefix PREFIX] [--state STATE]... [--idle-for D] [--include-failed] [--force] [--dry-run] [--json]
`)
}

// lifecycleStates is the --state flag, which may repeat.
type lifecycleStates []string

func (s *lifecycleStates) String() string { return strings.Join(*s, ",") }

func (s *lifecycleStates) Set(v string) error {
	for _, name := range strings.Split(v, ",") {
		if name = strings.TrimSpace(name); name != "" {
			*s = append(*s, name)
		}
	}
	return nil
}

func lifecycleConnect(errOut io.Writer) (*rex.Client, int, bool) {
	c, code := connect(errOut)
	if c == nil {
		return nil, code, true
	}
	h, err := c.Hello()
	if err != nil {
		fmt.Fprintln(errOut, err)
		c.Close()
		return nil, ExitServer, true
	}
	if !h.Can(rex.CapabilityLifecycle) {
		fmt.Fprintln(errOut, "gorex lifecycle: the server does not serve the lifecycle protocol; upgrade GoRex")
		c.Close()
		return nil, ExitFailed, true
	}
	return c, 0, false
}

func lifecycleListCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("lifecycle list", errOut)
	owner := fs.String("owner", "", "only this owner's lifecycles")
	prefix := fs.String("prefix", "", "only IDs that start with this")
	var states lifecycleStates
	fs.Var(&states, "state", "only this state (repeatable)")
	project := fs.String("project", "", "only this project, as a session ID")
	space := fs.String("space", "", "only this space")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if extra := fs.Args(); len(extra) > 0 {
		fmt.Fprintf(errOut, "gorex lifecycle list: unexpected argument %q\n", extra[0])
		return ExitUsage, true
	}
	c, code, stop := lifecycleConnect(errOut)
	if stop {
		return code, true
	}
	defer c.Close()
	res, err := c.LifecycleList(rex.LifecycleListOptions{
		Owner: *owner, Prefix: *prefix, States: states, ProjectID: *project, Space: *space,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	if *asJSON {
		recs := res.Lifecycles
		if recs == nil {
			recs = []*rex.Lifecycle{}
		}
		WriteJSON(out, map[string]any{"lifecycles": recs})
		return ExitOK, true
	}
	if len(res.Lifecycles) == 0 {
		return ExitOK, true
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tOWNER\tSTATE\tTURN\tTAB\tDIR")
	for _, rec := range res.Lifecycles {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\n", rec.ID, rec.Owner, rec.State, rec.Turn, rec.TabID, rec.Dir)
	}
	tw.Flush()
	return ExitOK, true
}

func lifecycleGetCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("lifecycle get", errOut)
	owner := fs.String("owner", "", "the ID's owner")
	capture := fs.Bool("capture", false, "include the live screen")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	id, rest, code, stop := lifecycleIDArg(fs)
	if stop {
		return code, true
	}
	if id == "" || len(rest) > 0 {
		fmt.Fprintln(errOut, "gorex lifecycle get: give one lifecycle ID")
		return ExitUsage, true
	}
	c, code, stop := lifecycleConnect(errOut)
	if stop {
		return code, true
	}
	defer c.Close()
	res, err := c.LifecycleGet(rex.LifecycleGetOptions{ID: id, Owner: *owner, IncludeCapture: *capture})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	rec := res.Lifecycle
	if *asJSON {
		WriteJSON(out, rec)
		return ExitOK, true
	}
	fmt.Fprintf(out, "id: %s\nowner: %s\nkind: %s\nstate: %s\nseq: %d\nturn: %d\n",
		rec.ID, rec.Owner, rec.Kind, rec.State, rec.Seq, rec.Turn)
	if rec.Dir != "" {
		fmt.Fprintf(out, "dir: %s\n", rec.Dir)
	}
	if rec.TabID != "" {
		fmt.Fprintf(out, "tab: %s\n", rec.TabID)
	}
	if rec.ProjectID != "" {
		fmt.Fprintf(out, "project: %s\n", rec.ProjectID)
	}
	if rec.Agent.AgentSession != "" {
		fmt.Fprintf(out, "agent_session: %s\n", rec.Agent.AgentSession)
	}
	if !rec.TookOverAt.IsZero() {
		fmt.Fprintf(out, "took_over_at: %s\n", rec.TookOverAt.UTC().Format(time.RFC3339))
	}
	if rec.ErrorCode != "" {
		fmt.Fprintf(out, "error: %s: %s\n", rec.ErrorCode, rec.Error)
	}
	if rec.RawCapture != "" {
		fmt.Fprintf(out, "capture:\n%s\n", strings.TrimRight(rec.RawCapture, "\n"))
	}
	return ExitOK, true
}

func lifecycleCloseCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("lifecycle close", errOut)
	owner := fs.String("owner", "", "the ID's owner")
	keepBranch := fs.Bool("keep-branch", true, "keep the git branch and its worktree")
	force := fs.Bool("force", false, "close a tab a human took over")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	id, rest, code, stop := lifecycleIDArg(fs)
	if stop {
		return code, true
	}
	if id == "" || len(rest) > 0 {
		fmt.Fprintln(errOut, "gorex lifecycle close: give one lifecycle ID")
		return ExitUsage, true
	}
	c, code, stop := lifecycleConnect(errOut)
	if stop {
		return code, true
	}
	defer c.Close()
	res, err := c.LifecycleClose(rex.LifecycleCloseOptions{
		ID: id, Owner: *owner, KeepBranch: *keepBranch, Force: *force,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	if *asJSON {
		WriteJSON(out, res.Lifecycle)
		return ExitOK, true
	}
	fmt.Fprintf(out, "%s: %s\n", res.Lifecycle.ID, res.Lifecycle.State)
	if res.Lifecycle.ErrorCode == "worktree_kept" {
		fmt.Fprintf(errOut, "gorex lifecycle close: %s\n", res.Lifecycle.Error)
	}
	return ExitOK, true
}

func lifecycleReapCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("lifecycle reap", errOut)
	owner := fs.String("owner", "", "only this owner's lifecycles")
	prefix := fs.String("prefix", "", "only IDs that start with this")
	var states lifecycleStates
	fs.Var(&states, "state", "only this state (repeatable)")
	idleFor := fs.Duration("idle-for", 0, "reap an idle lifecycle not updated for this long")
	includeFailed := fs.Bool("include-failed", false, "evict failed tombstones too")
	force := fs.Bool("force", false, "reap a tab a human took over")
	dryRun := fs.Bool("dry-run", false, "list what would be reaped")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if extra := fs.Args(); len(extra) > 0 {
		fmt.Fprintf(errOut, "gorex lifecycle reap: unexpected argument %q\n", extra[0])
		return ExitUsage, true
	}
	if *idleFor < 0 {
		fmt.Fprintln(errOut, "gorex lifecycle reap: --idle-for must not be negative")
		return ExitUsage, true
	}
	c, code, stop := lifecycleConnect(errOut)
	if stop {
		return code, true
	}
	defer c.Close()
	res, err := c.LifecycleReap(rex.LifecycleReapOptions{
		Owner: *owner, Prefix: *prefix, States: states, IdleForMs: idleFor.Milliseconds(),
		IncludeFailed: *includeFailed, Force: *force, DryRun: *dryRun,
	})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	if *asJSON {
		WriteJSON(out, map[string]any{
			"reaped": res.Reaped, "skipped_taken_over": res.Skipped,
		})
		return ExitOK, true
	}
	sort.Strings(res.Reaped)
	for _, id := range res.Reaped {
		fmt.Fprintf(out, "reaped %s\n", id)
	}
	for _, id := range res.Skipped {
		fmt.Fprintf(out, "skipped %s (taken over)\n", id)
	}
	return ExitOK, true
}

// lifecycleIDArg reads the ID of get and close, before or after their
// flags: the bare word is taken out and the flags after it parsed. stop
// tells that the flags asked to stop, with code.
func lifecycleIDArg(fs *flag.FlagSet) (id string, rest []string, code int, stop bool) {
	rest = fs.Args()
	if len(rest) == 0 {
		return "", nil, 0, false
	}
	if strings.HasPrefix(rest[0], "-") {
		return "", rest, 0, false
	}
	id = strings.TrimSpace(rest[0])
	if code, stop := parse(fs, rest[1:]); stop {
		return "", nil, code, true
	}
	return id, fs.Args(), 0, false
}

// waitLifecycleCmd waits for a lifecycle state on the server's event
// stream: it subscribes before reading the record, so no transition
// between the read and the subscription is lost, and returns when the
// record passes the state, or at once when it fails or closes first.
func waitLifecycleCmd(c *rex.Client, id, owner, want string, timeout time.Duration, asJSON bool, out, errOut io.Writer) (int, bool) {
	if want == "" {
		want = "ready"
	}
	if !lifecycleStateName(want) {
		fmt.Fprintf(errOut, "gorex wait: %q is not a lifecycle state\n", want)
		return ExitUsage, true
	}
	if err := c.Subscribe(); err != nil {
		fmt.Fprintln(errOut, err)
		return ExitServer, true
	}
	res, err := c.LifecycleGet(rex.LifecycleGetOptions{ID: id, Owner: owner})
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitFailed, true
	}
	var deadline <-chan time.Time
	timer := time.NewTimer(timeout)
	if timeout <= 0 {
		timer.Stop()
		deadline = nil
	} else {
		deadline = timer.C
	}
	defer timer.Stop()
	match := func(rec *rex.Lifecycle) bool {
		return rec != nil && rec.ID == id && (owner == "" || rec.Owner == owner)
	}
	reached := func(rec *rex.Lifecycle) bool {
		return lifecyclePast(rec.State, want)
	}
	if reached(res.Lifecycle) {
		return waitLifecycleDone(res.Lifecycle, asJSON, out)
	}
	if code, done := waitLifecycleFailed(res.Lifecycle, want, asJSON, out, errOut); done {
		return code, true
	}
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				fmt.Fprintln(errOut, "gorex wait: the connection ended")
				return ExitServer, true
			}
			if ev.Kind != "lifecycle" || !match(ev.Lifecycle) {
				continue
			}
			if reached(ev.Lifecycle) {
				return waitLifecycleDone(ev.Lifecycle, asJSON, out)
			}
			if code, done := waitLifecycleFailed(ev.Lifecycle, want, asJSON, out, errOut); done {
				return code, true
			}
		case <-deadline:
			msg := fmt.Sprintf("lifecycle %q did not reach %s in %v", id, want, timeout)
			if asJSON {
				WriteJSON(out, map[string]any{"id": id, "error": msg})
			}
			fmt.Fprintln(errOut, "gorex wait:", msg)
			return ExitFailed, true
		}
	}
}

// lifecyclePast tells whether a lifecycle in state has passed want: ready
// is reached by busy and idle too, and spawning by every later state.
func lifecyclePast(state rex.LifecycleState, want string) bool {
	if string(state) == want {
		return true
	}
	switch rex.LifecycleState(want) {
	case rex.LifecycleSpawning:
		switch state {
		case rex.LifecycleSpawning, rex.LifecycleAwaitingPrompt, rex.LifecycleReady,
			rex.LifecycleBusy, rex.LifecycleIdle, rex.LifecycleClosing, rex.LifecycleClosed,
			rex.LifecycleFailed:
			return true
		}
	case rex.LifecycleReady:
		return state.Settled()
	case rex.LifecycleIdle:
		return state == rex.LifecycleIdle
	}
	return false
}

// waitLifecycleFailed returns the exit code of a lifecycle that failed or
// closed before reaching want.
func waitLifecycleFailed(rec *rex.Lifecycle, want string, asJSON bool, out, errOut io.Writer) (int, bool) {
	if rec.State != rex.LifecycleFailed && rec.State != rex.LifecycleClosed {
		return 0, false
	}
	if string(rec.State) == want {
		return 0, false
	}
	msg := fmt.Sprintf("lifecycle %q is %s", rec.ID, rec.State)
	if rec.Error != "" {
		msg += ": " + rec.Error
	}
	if asJSON {
		WriteJSON(out, map[string]any{"id": rec.ID, "state": rec.State, "error_code": rec.ErrorCode, "error": msg})
	}
	fmt.Fprintln(errOut, "gorex wait:", msg)
	return ExitFailed, true
}

func waitLifecycleDone(rec *rex.Lifecycle, asJSON bool, out io.Writer) (int, bool) {
	if asJSON {
		WriteJSON(out, rec)
	}
	return ExitOK, true
}

// lifecycleStateName tells whether s names a lifecycle state.
func lifecycleStateName(s string) bool {
	switch rex.LifecycleState(s) {
	case rex.LifecyclePending, rex.LifecycleSpawning, rex.LifecycleAwaitingPrompt,
		rex.LifecycleReady, rex.LifecycleBusy, rex.LifecycleIdle, rex.LifecycleClosing,
		rex.LifecycleClosed, rex.LifecycleFailed:
		return true
	}
	return false
}
