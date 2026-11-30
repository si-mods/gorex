package rexapi

import "gorex/internal/rex"

// restore.run resumes coding-agent panes on this host after a server restart
// (docs/MOD-021-restore-agent-panes.md): the GoRex server's "restore.run"
// (rex.CapabilityRestore).

// featureRestore is the welcome's feature of a gateway whose server supports
// restore.run.
const featureRestore = "restore.run"

// methodRestoreRun invokes the server's restore.run engine.
func methodRestoreRun(c *control, a args) (any, *apiError) {
	if !c.g.hello.Can(rex.CapabilityRestore) {
		return nil, errNotSupported("the GoRex server does not support restore.run; update GoRex")
	}
	if aerr := a.only("pane", "dry_run", "dryRun", "wait"); aerr != nil {
		return nil, aerr
	}
	pane, _, aerr := a.str("pane")
	if aerr != nil {
		return nil, aerr
	}
	dryRun, okDry, aerr := a.boolean("dry_run")
	if aerr != nil {
		return nil, aerr
	}
	if !okDry {
		dryRun, _, aerr = a.boolean("dryRun")
		if aerr != nil {
			return nil, aerr
		}
	}
	wait, _, aerr := a.boolean("wait")
	if aerr != nil {
		return nil, aerr
	}
	res, err := c.g.opt.Client.RestoreRun(rex.RestoreRequest{
		Pane:   pane,
		DryRun: dryRun,
		Wait:   wait,
	})
	if err != nil {
		return nil, errInternal("restore.run: %v", err)
	}
	if res.Panes == nil {
		res.Panes = []rex.RestorePaneResult{}
	}
	return res, nil
}

// restoreRunEntry is restore.run's entry of the help document.
var restoreRunEntry = map[string]any{
	"name":        "restore.run",
	"description": "Resume coding-agent panes on this host after a server restart, optionally in dry-run mode or waiting for verification. Available when the welcome's features list restore.run.",
	"invoke":      map[string]any{"method": "restore.run"},
	"input_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"pane":    map[string]any{"type": "string", "description": "Optional pane/session ID to restore; omit to process all local panes."},
			"dry_run": map[string]any{"type": "boolean", "description": "Plan commands without typing into shells."},
			"dryRun":  map[string]any{"type": "boolean", "description": "Alias for dry_run."},
			"wait":    map[string]any{"type": "boolean", "description": "Wait up to 10s per pane to verify agent startup."},
		},
		"additionalProperties": false,
	},
	"output_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"panes": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pane":         map[string]any{"type": "string"},
						"sid":          map[string]any{"type": "string"},
						"agent":        map[string]any{"type": "string"},
						"conversation": map[string]any{"type": "string"},
						"command":      map[string]any{"type": "string"},
						"status":       map[string]any{"type": "string", "enum": []any{"resumed", "shell", "failed"}},
						"detail":       map[string]any{"type": "string"},
					},
					"required":             []any{"pane", "sid", "status"},
					"additionalProperties": false,
				},
			},
		},
		"required":             []any{"panes"},
		"additionalProperties": false,
	},
	"request_example":  `{"dry_run": true}`,
	"response_example": "{\n  \"panes\": [\n    {\"pane\": \"a1b2c3\", \"sid\": \"a1b2c3\", \"agent\": \"claude\", \"conversation\": \"5d454f1b-0c2e-4b8a-9f00-0123456789ab\", \"status\": \"resumed\"}\n  ]\n}",
	"validation_notes": []any{
		"A server whose welcome does not list restore.run fails with not_supported.",
	},
}

// llmsRestore documents restore.run for /llms.txt.
var llmsRestore = []byte(`
### restore.run

Feature: ` + "`restore.run`" + `. Resume coding-agent panes on this host after a server restart.

Arguments: optional ` + "`pane`" + ` (string), ` + "`dry_run`" + ` / ` + "`dryRun`" + ` (boolean), ` + "`wait`" + ` (boolean).

The result has ` + "`panes`" + `, an array of objects with ` + "`pane`" + `, ` + "`sid`" + `, ` + "`agent`" + `, ` + "`conversation`" + `, ` + "`status`" + ` (` + "`resumed`" + ` | ` + "`shell`" + ` | ` + "`failed`" + `), and ` + "`detail`" + `.
`)
