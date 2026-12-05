package rex

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Program Resume: a program writes OSC 7577 with a command that starts it
// again, signed with a token only programs started in its terminal know.
// The terminal keeps at most 8 records and lists them for clients.

const (
	// maxResumeSeq is the longest report a terminal reads, terminator
	// included. The protocol asks for at least 2048 bytes; this accepts
	// long commands while keeping a cut sequence out of memory.
	maxResumeSeq = 64 << 10
	// maxResumeRecords is how many records a terminal keeps.
	maxResumeRecords = 8
	// resumeTimeWindow is how far a report's time may be from the
	// terminal's clock.
	resumeTimeWindow = 60 * time.Second
	// resumeGoneGrace is how long a record stays after its process exits,
	// so that one that exits a moment before its terminal is still listed.
	resumeGoneGrace = 2 * time.Second
)

// ProgramResumeRecord is one record the terminal keeps, as a client
// lists it. It travels in SessionInfo and becomes the block method's
// record in rexapi.
type ProgramResumeRecord struct {
	// PID and Name are the owning process.
	PID  int    `json:"pid"`
	Name string `json:"name,omitempty"`
	// Program is the last element of the command's program.
	Program string `json:"program"`
	// Cwd is the directory to run the command in, when the report named
	// one or the owning process had one when the report was accepted.
	Cwd string `json:"cwd,omitempty"`
	// CwdExplicit is true when Cwd came from the report's cwd key rather
	// than the owning process's directory. A missing explicit cwd refuses
	// resumption (OSC 7577 Revision 0.6).
	CwdExplicit bool `json:"cwd_explicit,omitempty"`
	// ReportedAt is the time the report gave.
	ReportedAt time.Time `json:"reported_at"`
	// Chosen marks the record a restart would resume.
	Chosen bool `json:"chosen,omitempty"`
	// Command starts the program again.
	Command []string `json:"command,omitempty"`

	seq    uint64
	goneAt time.Time
	seenAt time.Time
	exists bool
}

// programResume reads a terminal's output for reports and keeps their
// records by owner pid.
type programResume struct {
	// token is what reports are signed with, and what the terminal puts in
	// OSC7577_TOKEN for its programs.
	token string
	// carry is the start of a sequence a read cut, joined to the next.
	carry   []byte
	records map[int]*ProgramResumeRecord
	lastAt  map[int]int64
	updates uint64
	reason  string
	seq     uint64
	now     func() time.Time
}

// newProgramResume makes the state for one terminal, with a fresh token.
func newProgramResume() *programResume {
	return &programResume{
		token:   resumeToken(),
		records: map[int]*ProgramResumeRecord{},
		lastAt:  map[int]int64{},
	}
}

// resumeToken returns 32 random bytes as 43 URL-safe characters, within
// the 22 to 64 the protocol asks for.
func resumeToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Without a source of randomness the terminal has no token to
		// trust, and no report can be accepted.
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// reset drops every record, as RIS does.
func (r *programResume) reset() {
	if r == nil || len(r.records) == 0 {
		return
	}
	clear(r.records)
	r.updates++
	r.reason = "clear"
}

// feed reads output for reports, and returns how many queries it saw,
// which is always 0: the protocol has no query to answer.
// RIS and other unauthenticated terminal resets do not clear records.
func (r *programResume) feed(p []byte) {
	if r == nil || r.token == "" {
		return
	}
	feedOSC(&r.carry, p, "7577", maxResumeSeq, func() {}, func() {}, r.report)
}

// chosen returns the single record a restart would resume, or nil.
func (r *programResume) chosen(foreground int, now time.Time) *ProgramResumeRecord {
	recs := r.list(foreground, now)
	for i := range recs {
		if recs[i].Chosen {
			c := recs[i]
			return &c
		}
	}
	return nil
}

// list returns the records, newest report first, at most 8, with the one
// a restart would resume chosen. It drops records whose process exited,
// about two seconds after it did.
func (r *programResume) list(foreground int, now time.Time) []ProgramResumeRecord {
	if r == nil || len(r.records) == 0 {
		return nil
	}
	gone := false
	for pid, rec := range r.records {
		if now.Sub(rec.seenAt) >= time.Second {
			rec.exists = pidExists(pid)
			rec.seenAt = now
		}
		if !rec.exists {
			if rec.goneAt.IsZero() {
				rec.goneAt = now
			} else if now.Sub(rec.goneAt) >= resumeGoneGrace {
				delete(r.records, pid)
				gone = true
			}
		} else {
			rec.goneAt = time.Time{}
		}
	}
	if gone {
		r.updates++
		r.reason = "owner_exited"
	}
	out := make([]ProgramResumeRecord, 0, len(r.records))
	for _, rec := range r.records {
		c := *rec
		c.Command = append([]string(nil), rec.Command...)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].ReportedAt.Equal(out[j].ReportedAt) {
			return out[i].ReportedAt.After(out[j].ReportedAt)
		}
		return out[i].seq > out[j].seq
	})
	chosen := -1
	// A record of the program in the foreground wins; otherwise the
	// newest does. GoRex cannot read a process's parent, so it cannot
	// skip a record whose ancestor has one.
	for i := range out {
		if foreground > 0 && out[i].PID == foreground {
			chosen = i
			break
		}
	}
	if chosen < 0 && len(out) > 0 {
		chosen = 0
	}
	for i := range out {
		out[i].Chosen = i == chosen
	}
	return out
}

// recordsList copies the records as they are, for a saved session state.
func (r *programResume) recordsList() []ProgramResumeRecord {
	if r == nil || len(r.records) == 0 {
		return nil
	}
	out := make([]ProgramResumeRecord, 0, len(r.records))
	for _, rec := range r.records {
		c := *rec
		c.Command = append([]string(nil), rec.Command...)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seq < out[j].seq })
	return out
}

// restoreRecords puts back the records of a saved session state, with
// their saved token.
func (r *programResume) restoreRecords(records []ProgramResumeRecord) {
	for _, rec := range records {
		c := rec
		c.Command = append([]string(nil), rec.Command...)
		c.seq = r.nextSeq()
		r.records[c.PID] = &c
	}
}

// report applies one OSC 7577 body, unless it breaks a rule.
func (r *programResume) report(body string) {
	if body == "?" {
		// Reserved for future use; terminals must ignore it.
		return
	}
	at := time.Now()
	if r.now != nil {
		at = r.now()
	}
	// The mac comes last and signs everything before it. A report with a
	// missing, malformed, or mismatched mac is ignored with no effect.
	i := strings.LastIndex(body, ":mac=")
	if i < 0 {
		return
	}
	signed, mac := body[:i], body[i+5:]
	if len(mac) != sha256.Size*2 || !isLowerHex(mac) {
		return
	}
	bodyHash := sha256.New()
	bodyHash.Write([]byte(signed))
	bodyHash.Write([]byte(":"))
	bodyHash.Write([]byte(r.token))
	want := hex.EncodeToString(bodyHash.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(want), []byte(mac)) != 1 {
		return
	}

	// Verify time before decoding or rejecting anything else: a missing,
	// invalid, out-of-window, or older-than-last time is ignored with no
	// effect on existing records.
	timeVal, timeOK := extractSingleKey(signed, "time")
	if !timeOK {
		return
	}
	sec, ok := resumeSeconds(timeVal)
	if !ok || absSeconds(at.Unix()-sec) > int64(resumeTimeWindow/time.Second) {
		return
	}
	if pidVal, pidOK := extractSingleKey(signed, "pid"); pidOK {
		if p, ok := resumePid(pidVal); ok {
			if last, hasLast := r.lastAt[p]; hasLast && sec < last {
				return
			}
		}
	}

	kv := map[string]string{}
	for _, pair := range strings.Split(signed, ":") {
		k, v, ok := strings.Cut(pair, "=")
		if !ok || !isLowerAlpha(k) || !isResumeValue(v) {
			r.reject(signed, "a malformed pair")
			return
		}
		if _, dup := kv[k]; dup {
			r.reject(signed, "a repeated key")
			return
		}
		kv[k] = v
	}
	pid, ok := resumePid(kv["pid"])
	if !ok {
		r.reject(signed, "a bad pid")
		return
	}
	// A report that names a process that isn't running in the terminal
	// is rejected, and takes that process's record with it.
	if !pidExists(pid) {
		r.reject(signed, "the process is not running")
		return
	}
	if !resumeNeedSeen(kv["need"]) {
		r.reject(signed, "the report needs a key this terminal does not know")
		return
	}
	_, hasArgv := kv["argv"]
	if clearVal, ok := kv["clear"]; ok {
		if clearVal != "1" || hasArgv {
			r.reject(signed, "clear must stand alone")
			return
		}
		if _, had := r.records[pid]; !had {
			return
		}
		delete(r.records, pid)
		r.lastAt[pid] = sec
		r.updates++
		r.reason = "clear"
		return
	}
	argvText, ok := kv["argv"]
	if !ok {
		r.reject(signed, "a report needs argv or clear")
		return
	}
	argv, ok := resumeArgv(argvText)
	if !ok {
		r.reject(signed, "argv does not decode")
		return
	}
	var cwd string
	cwdExplicit := false
	if text, ok := kv["cwd"]; ok {
		b, ok := resumeBase64(text)
		if !ok || !utf8.Valid(b) || hasControl(string(b)) || !isResumeAbsPath(string(b), runtime.GOOS) {
			r.reject(signed, "cwd is not an absolute path")
			return
		}
		cwd = string(b)
		cwdExplicit = true
	} else if dir := inspect(pid).dir; dir != "" && isResumeAbsPath(dir, runtime.GOOS) {
		cwd = dir
	}

	rec := &ProgramResumeRecord{
		PID: pid, Name: processName(pid), Program: resumeProgramBase(argv[0]),
		Cwd: cwd, CwdExplicit: cwdExplicit, ReportedAt: time.Unix(sec, 0), Command: argv,
		seq: r.nextSeq(), exists: true, seenAt: at,
	}
	r.lastAt[pid] = sec
	r.records[pid] = rec
	r.updates++
	r.reason = "report"
	if len(r.records) > maxResumeRecords {
		r.dropOldest()
	}
}

// reject drops the record of the report's owner, when it names one.
func (r *programResume) reject(signed, why string) {
	pid := -1
	for _, pair := range strings.Split(signed, ":") {
		if v, ok := strings.CutPrefix(pair, "pid="); ok {
			if p, ok := resumePid(v); ok {
				pid = p
			}
		}
	}
	if pid < 0 {
		return
	}
	if _, had := r.records[pid]; !had {
		return
	}
	delete(r.records, pid)
	r.updates++
	r.reason = "rejected"
}

// dropOldest removes the oldest record, the one with the earliest report.
func (r *programResume) dropOldest() {
	var oldest int
	var at time.Time
	first := true
	for pid, rec := range r.records {
		if first || rec.ReportedAt.Before(at) {
			oldest, at, first = pid, rec.ReportedAt, false
		}
	}
	if !first {
		delete(r.records, oldest)
	}
}

func (r *programResume) nextSeq() uint64 {
	r.seq++
	return r.seq
}

// isImplementedResumeKey reports a key this implementation understands.
func isImplementedResumeKey(k string) bool {
	switch k {
	case "pid", "time", "argv", "cwd", "clear", "need", "mac":
		return true
	}
	return false
}

// isLowerAlpha reports a key the protocol allows: [a-z]+.
func isLowerAlpha(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

// isLowerHex reports whether s consists exclusively of lowercase hex digits.
func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// isResumeValue reports whether s fits the protocol value grammar [A-Za-z0-9_.,+/=-]*.
func isResumeValue(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '_' || c == '.' || c == ',' || c == '+' || c == '/' || c == '=' || c == '-':
		default:
			return false
		}
	}
	return true
}

// extractSingleKey returns the value of key when it appears exactly once in signed.
func extractSingleKey(signed, key string) (string, bool) {
	prefix := key + "="
	found := false
	var val string
	for _, pair := range strings.Split(signed, ":") {
		if v, ok := strings.CutPrefix(pair, prefix); ok {
			if found {
				return "", false
			}
			found, val = true, v
		}
	}
	return val, found
}

// resumeNeedSeen reports whether every key need names is one GoRex
// implements. Unknown keys are ignored, but a program can ask that one be
// understood, and then a terminal that doesn't must reject the report.
func resumeNeedSeen(need string) bool {
	if need == "" {
		return true
	}
	for _, k := range strings.Split(need, ",") {
		if !isImplementedResumeKey(k) {
			return false
		}
	}
	return true
}

func resumePid(s string) (int, bool) {
	if s == "" || s[0] < '1' || s[0] > '9' {
		return 0, false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func resumeSeconds(s string) (int64, bool) {
	if s == "" || s[0] < '1' || s[0] > '9' {
		return 0, false
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// resumeArgv decodes argv: base64 elements joined by commas, where an
// empty element is an empty argument. Padding is optional.
func resumeArgv(s string) ([]string, bool) {
	parts := strings.Split(s, ",")
	if len(parts) == 0 || parts[0] == "" {
		return nil, false
	}
	argv := make([]string, 0, len(parts))
	for _, part := range parts {
		b, ok := resumeBase64(part)
		if !ok || !utf8.Valid(b) || hasControl(string(b)) {
			return nil, false
		}
		argv = append(argv, string(b))
	}
	if argv[0] == "" || strings.HasPrefix(argv[0], "-") {
		return nil, false
	}
	if !isResumeCommandPath(argv[0], runtime.GOOS) {
		return nil, false
	}
	return argv, true
}

// isResumeCommandPath reports whether prog is a valid OSC 7577 argv[0]:
// either a bare command name or an absolute path for goos (Revision 0.6).
func isResumeCommandPath(prog, goos string) bool {
	if goos == "windows" {
		if !strings.ContainsAny(prog, `/\:`) {
			return true
		}
		return isResumeAbsPath(prog, goos)
	}
	if !strings.ContainsAny(prog, `/\`) {
		return true
	}
	return isResumeAbsPath(prog, goos)
}

// isResumeAbsPath reports whether p is an absolute path under OSC 7577
// Revision 0.6 rules for goos.
func isResumeAbsPath(p, goos string) bool {
	if p == "" {
		return false
	}
	if goos == "windows" {
		// Drive-letter absolute path: C:\... or C:/...
		if len(p) >= 3 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) &&
			p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
			return true
		}
		// UNC network share: \\server\share...
		if strings.HasPrefix(p, `\\`) && len(p) > 2 && p[2] != '\\' && p[2] != '/' {
			rest := p[2:]
			sep := strings.IndexAny(rest, `\/`)
			return sep > 0 && sep+1 < len(rest) && rest[sep+1] != '\\' && rest[sep+1] != '/'
		}
		return false
	}
	return strings.HasPrefix(p, "/")
}

// resumeProgramBase returns the last path element of an OSC 7577 argv[0].
func resumeProgramBase(prog string) string {
	if i := strings.LastIndexAny(prog, `/\`); i >= 0 && i+1 < len(prog) {
		return prog[i+1:]
	}
	return filepath.Base(prog)
}

// resumeBase64 decodes a value that may or may not carry padding.
func resumeBase64(s string) ([]byte, bool) {
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, true
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, true
	}
	return nil, false
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return true
		}
	}
	return false
}

func absSeconds(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// pidExists reports whether a process is running. inspect leaves both
// the name and the executable empty for one it cannot find.
func pidExists(pid int) bool {
	if pid <= 0 {
		return false
	}
	p := inspect(pid)
	return p.name != "" || p.path != ""
}

// FormatOSC7577 encodes a signed OSC 7577 Revision 0.6 Program Resume escape
// sequence for argv (and optional absolute cwd) owned by pid at time now.
// It returns ("", false) when any argument violates the protocol rules.
func FormatOSC7577(token string, pid int, now time.Time, argv []string, cwd string) (string, bool) {
	if token == "" || pid <= 0 || len(argv) == 0 || argv[0] == "" || strings.HasPrefix(argv[0], "-") {
		return "", false
	}
	if !isResumeCommandPath(argv[0], runtime.GOOS) {
		return "", false
	}
	encoded := make([]string, len(argv))
	for i, a := range argv {
		if !utf8.ValidString(a) || hasControl(a) {
			return "", false
		}
		encoded[i] = base64.StdEncoding.EncodeToString([]byte(a))
	}
	var b strings.Builder
	b.WriteString("pid=")
	b.WriteString(strconv.Itoa(pid))
	b.WriteString(":time=")
	b.WriteString(strconv.FormatInt(now.Unix(), 10))
	b.WriteString(":argv=")
	b.WriteString(strings.Join(encoded, ","))
	if cwd != "" {
		if !utf8.ValidString(cwd) || hasControl(cwd) || !isResumeAbsPath(cwd, runtime.GOOS) {
			return "", false
		}
		b.WriteString(":cwd=")
		b.WriteString(base64.StdEncoding.EncodeToString([]byte(cwd)))
	}
	signed := b.String()
	sum := sha256.Sum256([]byte(signed + ":" + token))
	return "\x1b]7577;" + signed + ":mac=" + hex.EncodeToString(sum[:]) + "\x1b\\", true
}

// processName is a process's name, as the process method names it; ""
// when it exited before the server read it.
func processName(pid int) string {
	return inspect(pid).programName()
}
