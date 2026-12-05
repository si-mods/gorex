package rexapi

import (
	_ "embed"
	"encoding/json"
	"sync"

	"gorex/internal/rex"
)

// blockEventSchemas are the events a GoRex block sends, as a
// block_creator's api.events lists them. Rex's help document lists none of
// the terminal's events, so these are GoRex's own, with the fields
// block_event events carry.
var blockEventSchemas = map[string]any{
	"bell": map[string]any{"type": "object"},
	"title_changed": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"title": map[string]any{"type": "string", "description": "The title the program set."},
		},
		"required": []string{"title"},
	},
	"program_status_changed": map[string]any{
		"type":        "object",
		"description": "The status the programs reported, as com.superlogical.terminal.program_status reports it.",
		"properties": map[string]any{
			"records":    map[string]any{"type": "array"},
			"seen_at":    map[string]any{"type": "string", "description": "When the latest record a client saw was updated (gorex.see_block); left out before any was."},
			"agentActor": map[string]any{"type": "object", "description": "CLI or delegated agent ownership for the block."},
		},
		"required": []string{"records"},
	},
	"agent_actor_changed": map[string]any{
		"type":        "object",
		"description": "The CLI or delegated agent actor state of the block changed.",
		"properties": map[string]any{
			"agentActor": map[string]any{"type": "object", "description": "Current agentActor state."},
		},
		"required": []string{"agentActor"},
	},
	"child_exited": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"exit_code": map[string]any{"type": "integer", "description": "The program's exit code."},
		},
		"required": []string{"exit_code"},
	},
	"pwd_changed": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"pwd":   map[string]any{"type": "string", "description": "The working directory, as a file:// URL."},
			"owner": map[string]any{"type": "object", "description": "The process that reported it."},
		},
		"required": []string{"pwd"},
	},
	"process_changed": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"generation": map[string]any{"type": "integer", "description": "Counts changes of the foreground process."},
			"foreground": map[string]any{"type": "object", "description": "The program in the foreground."},
			"ancestors":  map[string]any{"type": "array", "description": "The processes above it."},
		},
		"required": []string{"generation", "foreground"},
	},
	"ports_changed": map[string]any{
		"type":        "object",
		"description": "The TCP ports that the terminal's programs listen on, as com.superlogical.terminal.ports reports them.",
	},
	"program_resume_changed": map[string]any{
		"type":        "object",
		"description": "The terminal's Program Resume records changed, as com.superlogical.terminal.program_resume_records lists them, without commands: every client listening receives the event, and a command can hold a secret.",
		"properties": map[string]any{
			"records": map[string]any{"type": "array", "description": "The whole list, newest report first."},
			"reason":  map[string]any{"type": "string", "description": "Why the list changed: report, clear, rejected, owner_exited or rules_changed."},
		},
		"required": []string{"records", "reason"},
	},
	"program_status_removed": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ids":    map[string]any{"type": "array", "description": "The records that were removed."},
			"reason": map[string]any{"type": "string", "description": "Why they were removed."},
		},
		"required": []string{"ids"},
	},
}

// terminalBlockType is the help document's block type of the creator
// GoRex makes blocks with.
type terminalBlockType struct {
	Creator string   `json:"creator"`
	Flavors []string `json:"flavors"`
	Methods []struct {
		Name         string          `json:"name"`
		Description  string          `json:"description"`
		ArgsSchema   json.RawMessage `json:"args_schema"`
		OutputSchema json.RawMessage `json:"output_schema"`
	} `json:"methods"`
}

// terminalBlock returns the help document's description of the terminal
// creator.
func terminalBlock() (*terminalBlockType, bool) {
	var doc struct {
		BlockTypes []terminalBlockType `json:"block_types"`
	}
	if err := json.Unmarshal(helpJSON, &doc); err != nil {
		return nil, false
	}
	for i := range doc.BlockTypes {
		if doc.BlockTypes[i].Creator == creatorName {
			return &doc.BlockTypes[i], true
		}
	}
	return nil, false
}

// blockCreatorAPI returns the methods and events every GoRex block
// provides, as block_creator.list and session.describe_block report them.
func blockCreatorAPI(rev int) map[string]any {
	methods := map[string]any{}
	if bt, ok := terminalBlock(); ok {
		for _, m := range bt.Methods {
			if _, ours := blockMethods[m.Name]; !ours {
				continue
			}
			if !methodAvailable(rev, creatorName+"."+m.Name) {
				continue
			}
			entry := map[string]any{"description": m.Description}
			if len(m.ArgsSchema) > 0 {
				entry["input_schema"] = m.ArgsSchema
			}
			if len(m.OutputSchema) > 0 {
				entry["output_schema"] = m.OutputSchema
			}
			methods[m.Name] = entry
		}
	}
	// upload_begin, ports and program_resume_records postdate the
	// snapshot the method list comes from; describe_block reports them like
	// block_creator.list does.
	if rev >= 11 {
		methods["upload_begin"] = uploadBeginEntry
	}
	if _, creatorEntry := portsEntries(); creatorEntry != nil && rev >= 15 {
		methods["ports"] = creatorEntry
	}
	if entry := programResumeEntry(); entry != nil && rev >= 24 {
		methods["program_resume_records"] = entry
	}
	return map[string]any{"methods": methods, "events": blockEventSchemas}
}

// terminalCreatorJSON is the terminal creator exactly as a Rex server
// lists it (rex 0.0.1793289060), with its host_id left empty: Rex's apps
// decode block_creator.list strictly, and close the connection on a
// creator that leaves out what theirs has.
//
//go:embed testdata/rex-terminal-creator.json
var terminalCreatorJSON []byte

// portsMethodEntry is revision 15's ports method, as Rex describes it: a
// terminal block method, with the schemas a creator lists.
//
//go:embed testdata/rex-ports-method.json
var portsMethodJSON []byte

var (
	portsOnce         sync.Once
	portsMethodEntry  map[string]any
	portsCreatorEntry map[string]any
)

func portsEntries() (map[string]any, map[string]any) {
	portsOnce.Do(func() {
		if json.Unmarshal(portsMethodJSON, &portsMethodEntry) != nil {
			return
		}
		portsCreatorEntry = map[string]any{
			"description":   portsMethodEntry["description"],
			"input_schema":  portsMethodEntry["args_schema"],
			"output_schema": portsMethodEntry["output_schema"],
		}
	})
	return portsMethodEntry, portsCreatorEntry
}

// programResumeMethodJSON is revision 24's program_resume_records, as Rex
// describes it. The snapshot the help document comes from predates it.
//
//go:embed testdata/rex-program-resume-records.json
var programResumeMethodJSON []byte

var (
	programResumeOnce sync.Once
	programResumeDoc  map[string]any
)

func programResumeEntry() map[string]any {
	programResumeOnce.Do(func() {
		if json.Unmarshal(programResumeMethodJSON, &programResumeDoc) != nil {
			return
		}
	})
	if programResumeDoc == nil {
		return nil
	}
	entry := map[string]any{"description": programResumeDoc["description"]}
	if v, ok := programResumeDoc["args_schema"]; ok {
		entry["input_schema"] = v
	}
	if v, ok := programResumeDoc["output_schema"]; ok {
		entry["output_schema"] = v
	}
	return entry
}

// focusHistoryMethodJSON is revision 19's focus_history.reverse, as Rex
// describes it. The snapshot the help document comes from predates it.
//
//go:embed testdata/rex-focus-history-method.json
var focusHistoryMethodJSON []byte

// transferWindowMethodJSON is revision 22's session.transfer_window, as
// Rex describes it. GoRex serves it at revision 19, before the rest of
// revision 22 is ported.
//
//go:embed testdata/rex-transfer-window.json
var transferWindowMethodJSON []byte

// undoCloseMethodJSON is revision 20's client.undo_close, as Rex
// describes it. GoRex serves it at revision 19.
//
//go:embed testdata/rex-undo-close.json
var undoCloseMethodJSON []byte

// uploadBeginEntry is the method entry revision 11's terminal creator
// adds, which the revision 10 snapshot predates. Its prose and schemas
// come from Rex 0.1.0 (1861)'s own doc; the limits the schemas leave out
// are GoRex's, in upload.go.
var uploadBeginEntry = map[string]any{
	"description": "Reserve a file to upload to the terminal's machine, such as one the user dropped on the terminal, and get a ticket for the rex.data.bytes.v1 data stream that carries its bytes. Once every file of the batch has arrived, the terminal types their paths as if the user had pasted them.",
	"input_schema": map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"ref": map[string]any{
				"type":        "string",
				"description": "The upload's ref: upload: followed by a new UUID in lower-case canonical form.",
			},
			"name": map[string]any{
				"type":        "string",
				"description": "The file's name, which is its last path component only.",
			},
			"size": map[string]any{
				"type":        "integer",
				"description": "The file's exact size in bytes.",
			},
			"batch": map[string]any{
				"type":        "string",
				"description": "An ID the client chooses for a group of files whose paths are typed together.",
			},
			"index": map[string]any{
				"type":        "integer",
				"description": "The file's position in its batch, from 0.",
			},
			"count": map[string]any{
				"type":        "integer",
				"description": "How many files the batch has. Required with batch.",
			},
		},
		"required": []any{"ref", "name", "size"},
	},
	"output_schema": map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"ticket": map[string]any{
				"type":        "string",
				"description": "The ticket of the rex.data.bytes.v1 stream that carries the file, as data.connect's is.",
			},
			"expires_in_ms": map[string]any{
				"type":        "integer",
				"description": "How long the ticket works, in milliseconds.",
			},
		},
		"required": []any{"ticket", "expires_in_ms"},
	},
}

// listenersSchema is revision 12's listeners member of server.status,
// which the revision 10 document predates. Its descriptions come from
// Rex 0.1.0-preview.14's schema.
var listenersSchema = map[string]any{
	"type":        "array",
	"description": "Each endpoint the server accepts connections on, primary first. Servers older than API revision 12 leave it out. Doesn't include built-in Tailscale, which the tailscale member describes.",
	"items": map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"endpoint": map[string]any{
				"type":        "string",
				"description": "The endpoint the listener was configured with, such as unix:///run/rex.sock, 127.0.0.1:7297, or tailnet://:7297.",
			},
			"addresses": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "The addresses the listener is bound to, such as a socket path or 127.0.0.1:54321. They show the port that an endpoint like 127.0.0.1:0 got. Left out when the server can't tell.",
			},
			"transport": map[string]any{
				"type":        "string",
				"description": "How the listener identifies its callers: 'unix', 'named_pipe', 'tcp', or 'tailscale'. Show a value you don't know as it is.",
			},
			"admission": map[string]any{
				"type":        "string",
				"description": "Which callers the listener lets in: 'peer_credentials', 'anonymous', 'tailscale_owner', 'tailscale_identified', or 'login_server'. Left out when the server can't tell. Show a value you don't know as it is.",
			},
			"primary": map[string]any{
				"type":        "boolean",
				"description": "True for the server's primary endpoint, where commands such as rex server status and rex server stop look for the server. Left out for the other listeners.",
			},
		},
		"required": []any{"endpoint", "transport"},
	},
}

// laterSchema returns a method's entry of the help document as a client
// at rev sees it: from revision 12, server.status's result, and
// session.bootstrap's server_status, have listenersSchema, which the
// revision 10 document predates. Other entries are returned as they are.
func laterSchema(rev int, name string, raw json.RawMessage) json.RawMessage {
	if rev < 12 || name != "server.status" && name != "session.bootstrap" {
		return raw
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	out, _ := m["output_schema"].(map[string]any)
	if name == "session.bootstrap" {
		props, _ := out["properties"].(map[string]any)
		out, _ = props["server_status"].(map[string]any)
	}
	props, ok := out["properties"].(map[string]any)
	if !ok {
		return raw
	}
	props["listeners"] = listenersSchema
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

// withIdempotency adds revision 26's idempotency_key to a create method's
// input schema. GoRex accepts the member at its own revision 19, before
// the rest of revision 26 is ported, so every revision sees it here.
func withIdempotency(name string, raw json.RawMessage) json.RawMessage {
	if !idempotencyMethods[name] {
		return raw
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	in, _ := m["input_schema"].(map[string]any)
	if in == nil {
		return raw
	}
	props, _ := in["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
		in["properties"] = props
	}
	props["idempotency_key"] = map[string]any{
		"type":        "string",
		"description": idempotencyKeyDescription,
	}
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

// undoableMethods are the close methods that take Rex's undoable, which
// the revision 10 document predates.
var undoableMethods = map[string]bool{
	"block.close": true, "session.close_window": true, "session.destroy": true,
}

// withUndoable adds revision 20's undoable member to a close method's
// input schema. GoRex serves it at revision 19.
func withUndoable(name string, raw json.RawMessage) json.RawMessage {
	if !undoableMethods[name] {
		return raw
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return raw
	}
	in, _ := m["input_schema"].(map[string]any)
	if in == nil {
		return raw
	}
	props, _ := in["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
		in["properties"] = props
	}
	props["undoable"] = map[string]any{
		"type":        "boolean",
		"description": "If true, hold what this close closes for about a minute, so that the calling client can bring it back with client.undo_close. Send it when a person closed it. It only has an effect for a client attached to the session.",
	}
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}

// tiledZoomedBlockSchema is revision 21's tiled zoom member of a window,
// as Rex describes it.
var tiledZoomedBlockSchema = map[string]any{
	"type": []any{"string", "null"},
	"description": "The block of the tiled layer zoomed to fill the window, if any. " +
		"Focus can be on it or in a floating layer. Draw it over the whole window, " +
		"behind the floating layers. Layouts keep their normal sizes.",
}

// withTiledZoom adds revision 21's tiled_zoomed_block_id beside every
// zoomed_block_id in a method's schemas: the views of session.view,
// session.attach and session.bootstrap. GoRex serves it at revision 19.
func withTiledZoom(raw json.RawMessage) json.RawMessage {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return raw
	}
	addTiledZoom(v)
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return b
}

func addTiledZoom(v any) {
	switch x := v.(type) {
	case map[string]any:
		if props, ok := x["properties"].(map[string]any); ok {
			if _, ok := props["zoomed_block_id"]; ok {
				props["tiled_zoomed_block_id"] = tiledZoomedBlockSchema
			}
		}
		for _, e := range x {
			addTiledZoom(e)
		}
	case []any:
		for _, e := range x {
			addTiledZoom(e)
		}
	}
}

// idempotencyKeyDescription is Rex's own description of the member.
const idempotencyKeyDescription = "A key of up to 128 bytes, chosen by the caller, that makes the call safe to retry. A call that repeats the key of an earlier successful call to the same method by the same principal, a short time later, creates nothing and returns the earlier response."

// methodBlockCreatorList lists the creators GoRex can make blocks with:
// Rex's terminal, as Rex describes it. A method or option it lists that
// GoRex lacks fails when it is called, with the code doc.go gives.
//
// The creators' methods, events and schemas go without their
// descriptions: with them the answer is 68,614 bytes at revision 24,
// past the 64 KiB a client may cap one message at (65,536, the least a
// welcome's limits.max_message_bytes allows), and Rex's app closes the
// connection with 1009 and reconnects when it reads one that large. The
// descriptions are help.all's and session.help's, and the creator's and
// its flavors' own stay: Rex's schema of this answer requires them.
func methodBlockCreatorList(c *control, a args) (any, *apiError) {
	if aerr := a.only(); aerr != nil {
		return nil, aerr
	}
	var creator map[string]any
	if err := json.Unmarshal(terminalCreatorJSON, &creator); err != nil {
		return nil, errInternal("terminal creator: %v", err)
	}
	creator["host_id"] = c.g.host
	// Revision 11's terminal creator lists upload_begin, which the
	// snapshot predates; a client that decodes the creator strictly
	// closes the connection on a method its own has and this one leaves
	// out.
	if api, ok := creator["api"].(map[string]any); ok {
		if methods, ok := api["methods"].(map[string]any); ok {
			if c.rev >= 11 {
				methods["upload_begin"] = uploadBeginEntry
			}
			if _, creatorEntry := portsEntries(); creatorEntry != nil && c.rev >= 15 {
				methods["ports"] = creatorEntry
			}
			if entry := programResumeEntry(); entry != nil && c.rev >= 24 {
				methods["program_resume_records"] = entry
			}
		}
	}
	creators := []any{creator}
	if fs, ok := fsCreator(c.g.host); ok && c.g.hello.Can(rex.CapabilityFS) && c.rev >= 23 {
		creators = append(creators, fs)
	}
	if c.rev >= 14 {
		tc := make(map[string]any, len(tunnelCreatorEntry)+1)
		for k, v := range tunnelCreatorEntry {
			tc[k] = v
		}
		tc["host_id"] = c.g.host
		creators = append(creators, tc)
	}
	for _, raw := range creators {
		if creator, ok := raw.(map[string]any); ok {
			if api, ok := creator["api"].(map[string]any); ok {
				creator["api"] = withoutDescriptions(api)
			}
		}
	}
	return map[string]any{"creators": creators}, nil
}

// withoutDescriptions returns v with every "description" key below it
// left out, in copies of the maps.
func withoutDescriptions(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, e := range t {
			if k == "description" {
				continue
			}
			m[k] = withoutDescriptions(e)
		}
		return m
	case []any:
		s := make([]any, len(t))
		for i, e := range t {
			s[i] = withoutDescriptions(e)
		}
		return s
	default:
		return v
	}
}

// helpDocument returns the help document as this server serves it, limited
// to what it implements and to the methods a client at rev knows, with
// GoRex's own methods after Rex's (ownMethods); withHTTP adds the http
// field session.help has.
func helpDocument(rev int, withHTTP bool) map[string]json.RawMessage {
	src := helpDoc()
	doc := map[string]json.RawMessage{}
	var methodsDoc []json.RawMessage
	if raw, ok := src["methods"]; ok {
		json.Unmarshal(raw, &methodsDoc)
	}
	kept := make([]json.RawMessage, 0, len(methodsDoc))
	for _, raw := range methodsDoc {
		var m struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		if _, ok := methodTable()[m.Name]; !ok || !methodAvailable(rev, m.Name) {
			continue
		}
		entry := withIdempotency(m.Name, withProject(laterSchema(rev, m.Name, raw)))
		if rev >= 20 {
			entry = withUndoable(m.Name, entry)
		}
		if rev >= 21 {
			entry = withTiledZoom(entry)
		}
		kept = append(kept, entry)
	}
	if rev >= 19 {
		kept = append(kept, focusHistoryMethodJSON)
	}
	if rev >= 20 {
		kept = append(kept, undoCloseMethodJSON)
	}
	if rev >= 22 {
		kept = append(kept, transferWindowMethodJSON)
	}
	kept = append(kept, ownMethods()...)
	doc["methods"], _ = json.Marshal(kept)
	var blocks []json.RawMessage
	if raw, ok := src["block_types"]; ok {
		json.Unmarshal(raw, &blocks)
	}
	var keptBlocks []json.RawMessage
	for _, raw := range blocks {
		var b struct {
			Creator string `json:"creator"`
		}
		if json.Unmarshal(raw, &b) == nil && b.Creator == creatorName {
			keptBlocks = append(keptBlocks, filterCreatorMethods(withPortsMethod(raw), rev))
		}
	}
	if rev >= 23 {
		if fs, ok := fsHelpType(); ok {
			if raw, err := json.Marshal(fs); err == nil {
				keptBlocks = append(keptBlocks, raw)
			}
		}
	}
	doc["block_types"], _ = json.Marshal(keptBlocks)
	if withHTTP {
		if raw, ok := src["http"]; ok {
			doc["http"] = raw
		}
	}
	return doc
}

// helpAllDocument is help.all's answer: every method Rex's document lists,
// not only the implemented ones, limited to the methods a client at rev
// knows, and GoRex's own (ownMethods).
func helpAllDocument(rev int) map[string]json.RawMessage {
	src := helpDoc()
	doc := map[string]json.RawMessage{}
	var methodsDoc []json.RawMessage
	if raw, ok := src["methods"]; ok {
		json.Unmarshal(raw, &methodsDoc)
	}
	kept := make([]json.RawMessage, 0, len(methodsDoc))
	for _, raw := range methodsDoc {
		var m struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &m) != nil || !methodAvailable(rev, m.Name) {
			continue
		}
		entry := withIdempotency(m.Name, withProject(laterSchema(rev, m.Name, raw)))
		if rev >= 20 {
			entry = withUndoable(m.Name, entry)
		}
		if rev >= 21 {
			entry = withTiledZoom(entry)
		}
		kept = append(kept, entry)
	}
	if rev >= 19 {
		kept = append(kept, focusHistoryMethodJSON)
	}
	if rev >= 20 {
		kept = append(kept, undoCloseMethodJSON)
	}
	if rev >= 22 {
		kept = append(kept, transferWindowMethodJSON)
	}
	kept = append(kept, ownMethods()...)
	doc["methods"], _ = json.Marshal(kept)
	var blocks []json.RawMessage
	if raw, ok := src["block_types"]; ok {
		json.Unmarshal(raw, &blocks)
	}
	keptBlocks := make([]json.RawMessage, 0, len(blocks))
	for _, raw := range blocks {
		var b struct {
			Creator string `json:"creator"`
		}
		if json.Unmarshal(raw, &b) != nil {
			continue
		}
		if since, ok := creatorSince[b.Creator]; ok && rev < since {
			continue
		}
		if b.Creator == creatorName {
			if rev >= 15 {
				raw = withCreatorMethod(raw, "ports", portsEntries, "")
			}
			if rev >= 24 {
				raw = withCreatorMethod(raw, "program_resume_records", func() (map[string]any, map[string]any) {
					programResumeEntry()
					return programResumeDoc, nil
				}, creatorName+".program_resume_records")
			}
			raw = filterCreatorMethods(raw, rev)
		}
		keptBlocks = append(keptBlocks, raw)
	}
	if rev >= 23 {
		if fs, ok := fsHelpType(); ok {
			if raw, err := json.Marshal(fs); err == nil {
				keptBlocks = append(keptBlocks, raw)
			}
		}
	}
	doc["block_types"], _ = json.Marshal(keptBlocks)
	return doc
}

// withPortsMethod adds revision 15's ports method to a terminal creator's
// method list, which the snapshot the document comes from predates.
func withPortsMethod(raw json.RawMessage) json.RawMessage {
	return withCreatorMethod(raw, "ports", portsEntries, "")
}

// withCreatorMethod adds a block method that postdates the snapshot the
// help document comes from. full is the method as Rex describes it, or
// entries is a function that provides description, input and output
// schemas; invoke is the method's name when full doesn't carry it.
func withCreatorMethod(raw json.RawMessage, name string, entries func() (map[string]any, map[string]any), invoke string) json.RawMessage {
	full, _ := entries()
	if full == nil {
		return raw
	}
	var block map[string]any
	if json.Unmarshal(raw, &block) != nil {
		return raw
	}
	methods, _ := block["methods"].([]any)
	for _, m := range methods {
		if entry, ok := m.(map[string]any); ok && entry["name"] == name {
			return raw
		}
	}
	entry := make(map[string]any, len(full))
	for k, v := range full {
		entry[k] = v
	}
	if invoke != "" {
		entry["invoke"] = map[string]any{"method": invoke}
	}
	block["methods"] = append(methods, entry)
	out, err := json.Marshal(block)
	if err != nil {
		return raw
	}
	return out
}

// filterCreatorMethods drops a terminal block's methods a client at rev
// predates. The block's method names are short; the gate names the full
// method.
func filterCreatorMethods(raw json.RawMessage, rev int) json.RawMessage {
	if rev >= 24 {
		return raw
	}
	var block map[string]any
	if json.Unmarshal(raw, &block) != nil {
		return raw
	}
	methods, _ := block["methods"].([]any)
	kept := make([]any, 0, len(methods))
	changed := false
	for _, m := range methods {
		entry, ok := m.(map[string]any)
		if !ok {
			kept = append(kept, m)
			continue
		}
		name, _ := entry["name"].(string)
		if name != "" && !methodAvailable(rev, creatorName+"."+name) {
			changed = true
			continue
		}
		kept = append(kept, m)
	}
	if !changed {
		return raw
	}
	block["methods"] = kept
	out, err := json.Marshal(block)
	if err != nil {
		return raw
	}
	return out
}

// ownMethods are the help document's entries of GoRex's own methods,
// which Rex's document does not have: gorex.move_window,
// gorex.see_block, gorex.merge_windows, gorex.move_block_to_new_window,
// gorex.dir.list and gorex.push.*.
// urlOpenEntry is client.url.open, GoRex's own: client.perform action=url.open,
// which asks a client to open a URL.
var urlOpenEntry = map[string]any{
	"name":        "client.url.open",
	"description": "Ask a client to open a URL, as client.perform action=url.open does. Needs Remote Control on: turn it on in Settings > General on the device. The url is absolute and at most 8192 bytes. With one app client online it is the one asked; name another with client_id.",
	"input_schema": map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"url": map[string]any{
				"type":        "string",
				"description": "The absolute URL the client opens, such as https://example.com or a file: URL.",
			},
			"client_id": map[string]any{
				"type":        "string",
				"description": "The client asked, when more than one app is online.",
			},
		},
		"required": []any{"url"},
	},
	"output_schema": map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"opened": map[string]any{
				"type":        "string",
				"description": "What opened it: safari, mail, browser, quicklook or external.",
			},
		},
		"required": []any{"opened"},
	},
}

// clipboardWriteEntry is client.clipboard.write, GoRex's own:
// client.perform action=clipboard.write, which asks a client to write text
// to its clipboard.
var clipboardWriteEntry = map[string]any{
	"name":        "client.clipboard.write",
	"description": "Ask a client to write UTF-8 text to its clipboard, as client.perform action=clipboard.write does. Needs Remote Control on: turn it on in Settings > General on the device. Text is non-empty and at most 262144 bytes. With one app client online it is the one asked; name another with client_id.",
	"input_schema": map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"text": map[string]any{
				"type":        "string",
				"description": "The UTF-8 text to write to the client's clipboard (1 to 262144 bytes).",
			},
			"client_id": map[string]any{
				"type":        "string",
				"description": "The client asked, when more than one app is online.",
			},
		},
		"required": []any{"text"},
	},
	"output_schema": map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"copied": map[string]any{
				"type":        "boolean",
				"description": "True when the text was written to the client's clipboard.",
			},
			"bytes": map[string]any{
				"type":        "integer",
				"description": "Number of UTF-8 bytes written.",
			},
		},
		"required": []any{"copied"},
	},
}

func ownMethods() []json.RawMessage {
	var out []json.RawMessage
	for _, e := range append([]map[string]any{moveWindowEntry, seeBlockEntry, mergeWindowsEntry, newWindowFromBlockEntry, spacesApplyEntry, dirListEntry, dirMkdirEntry, agentsListEntry, restoreRunEntry, portOpenEntry, portCloseEntry, pushRegisterEntry, pushSeenEntry, pushUnregisterEntry, urlOpenEntry, clipboardWriteEntry}, projectEntries...) {
		if raw, err := json.Marshal(e); err == nil {
			out = append(out, raw)
		}
	}
	return out
}
