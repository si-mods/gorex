package rexapi

// llmsProgramResume documents revision 24's Program Resume records and
// event. GoRex serves them at revision 19.
var llmsProgramResume = []byte(`
## Revision 24: Program Resume

A terminal sets ` + "`" + `OSC7577_TOKEN` + "`" + ` in each session's environment. A program writes an OSC 7577
report with the command that starts it again, signed with that token, and the terminal keeps
at most 8 records of them.

### ` + "`" + `com.superlogical.terminal.program_resume_records` + "`" + `

List the terminal's records, newest report first, and mark the one a restart would use as
` + "`" + `chosen` + "`" + `. Arguments: none. It does not wake an idle terminal.

Each record has ` + "`" + `owner` + "`" + ` (` + "`" + `pid` + "`" + ` and ` + "`" + `name` + "`" + `), ` + "`" + `program` + "`" + ` (the last element of the command's
program), ` + "`" + `cwd` + "`" + ` when the report named one, ` + "`" + `reported_at` + "`" + `, ` + "`" + `chosen` + "`" + `, and ` + "`" + `command` + "`" + ` (the
restart command, which can hold a secret).

A report is ignored when its mac does not match the token or its time is more than a minute away;
it is rejected, and takes its process's record with it, when it breaks a rule of the protocol or
names a process that is not running. A clear report removes the process's record. A record lasts
about two seconds past its process.

### ` + "`" + `program_resume_changed` + "`" + `

Sent inside ` + "`" + `block_event` + "`" + ` with ` + "`" + `records` + "`" + ` (the whole list, without commands, because every
client listening receives it and a command can hold a secret) and ` + "`" + `reason` + "`" + `: ` + "`" + `report` + "`" + `,
` + "`" + `clear` + "`" + `, ` + "`" + `rejected` + "`" + `, ` + "`" + `owner_exited` + "`" + ` or ` + "`" + `rules_changed` + "`" + `. Replace your list with the
event's.

GoRex serves this at revision 19. It picks the record of the program in the foreground, or else the
newest one, as ` + "`" + `chosen` + "`" + `: it cannot read a process's parent, so it cannot skip a record whose
ancestor has one. It has no trust rules yet, so it leaves out ` + "`" + `trusted` + "`" + `, ` + "`" + `rule` + "`" + ` and
` + "`" + `untrusted_reason` + "`" + `, and a client treats every record as one it would ask the user about.
`)
