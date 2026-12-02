package rexapi

import (
	"archive/tar"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The filesystem block's transfers carry plain PAX tar streams, as Rex's
// revision 23 says. A tar is hostile input: names are checked, nothing is
// written through a link, and limits the client stated are enforced.

// fsError is why a transfer failed, as the status its stream ends with.
type fsError struct {
	code string // "policy", "resource_exhausted", "internal" or "aborted"
	err  error
}

func (e *fsError) Error() string {
	if e == nil {
		return ""
	}
	if e.err == nil {
		return e.code
	}
	return e.code + ": " + e.err.Error()
}

func fsPolicy(format string, a ...any) *fsError {
	return &fsError{code: "policy", err: fmt.Errorf(format, a...)}
}

func fsInternal(err error) *fsError { return &fsError{code: "internal", err: err} }

// tarEntry is one entry of a tar built for a download.
type tarEntry struct {
	path string // where it is on this machine
	name string // its name in the tar, with forward slashes
	info fs.FileInfo
	link string // a symbolic link's target
}

// tarPlan is what a download will send, counted before the call answers.
type tarPlan struct {
	entries  []tarEntry
	roots    int
	entriesN int
	size     int64
	seen     map[string]bool // tar names already planned
	topNames map[string]bool // the top-level names, for duplicates
}

// planDownload walks the matches of paths, following a match that is a
// symbolic link and sending links inside a directory as links, and
// counts what the tar will hold.
func planDownload(paths []string, workingDir string, recursive bool) (*tarPlan, *apiError) {
	p := &tarPlan{seen: map[string]bool{}, topNames: map[string]bool{}}
	for _, raw := range paths {
		resolved, _, aerr := resolveFSPath(raw, workingDir)
		if aerr != nil {
			return nil, aerr
		}
		matches, err := filepath.Glob(resolved)
		if err != nil {
			return nil, errBadRequest("%s is not a pattern: %v", raw, err)
		}
		if len(matches) == 0 {
			return nil, errNotFound("%s matches nothing", raw)
		}
		for _, m := range matches {
			name := filepath.Base(m)
			if p.topNames[name] {
				return nil, errBadRequest("two matches are named %s", name)
			}
			p.topNames[name] = true
			if aerr := p.walk(m, name, true, recursive); aerr != nil {
				return nil, aerr
			}
		}
	}
	if len(p.topNames) == 0 {
		return nil, errNotFound("nothing to send")
	}
	p.roots = len(p.topNames)
	return p, nil
}

// walk adds one path and, for a directory, everything under it.
func (p *tarPlan) walk(file, name string, root, recursive bool) *apiError {
	info, err := os.Lstat(file)
	if err != nil {
		return errNotFound("%s: %v", file, err)
	}
	// A path named as a source is followed if it is a link.
	if root && info.Mode()&fs.ModeSymlink != 0 {
		info, err = os.Stat(file)
		if err != nil {
			return errNotFound("%s: %v", file, err)
		}
	}
	switch {
	case info.IsDir():
		if root && !recursive {
			return errBadRequest("%s is a directory; send recursive", file)
		}
		if aerr := p.add(tarEntry{path: file, name: name, info: info}); aerr != nil {
			return aerr
		}
		entries, err := os.ReadDir(file)
		if err != nil {
			return fsReadError(file, err)
		}
		for _, e := range entries {
			child := filepath.Join(file, e.Name())
			if aerr := p.walk(child, name+"/"+e.Name(), false, recursive); aerr != nil {
				return aerr
			}
		}
		return nil
	case info.Mode().IsRegular():
		return p.add(tarEntry{path: file, name: name, info: info})
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(file)
		if err != nil {
			return fsReadError(file, err)
		}
		// A tar's names and links use forward slashes, whichever system
		// reads it.
		return p.add(tarEntry{path: file, name: name, info: info, link: filepath.ToSlash(target)})
	default:
		if root {
			return errBadRequest("%s is not a file, directory or symbolic link", file)
		}
		return nil
	}
}

// add records one entry, in the order a tar needs: a directory before what
// it holds.
func (p *tarPlan) add(e tarEntry) *apiError {
	if p.seen[e.name] {
		return errBadRequest("two entries are named %s", e.name)
	}
	p.seen[e.name] = true
	p.entries = append(p.entries, e)
	p.entriesN++
	if !e.info.IsDir() && e.info.Mode().IsRegular() {
		p.size += e.info.Size()
	}
	return nil
}

func fsReadError(file string, err error) *apiError {
	if os.IsPermission(err) {
		return errBadRequest("%s may not be read: %v", file, err)
	}
	return errNotFound("%s: %v", file, err)
}

// writeTarPlan writes the plan as a PAX tar: permission bits and
// modification times, no ownership, and no setuid, setgid or sticky bits.
func writeTarPlan(w io.Writer, p *tarPlan) error {
	tw := tar.NewWriter(w)
	for _, e := range p.entries {
		hdr := &tar.Header{
			Name:    e.name,
			Mode:    int64(e.info.Mode().Perm()),
			ModTime: e.info.ModTime().Truncate(time.Second),
			Format:  tar.FormatPAX,
		}
		switch {
		case e.info.IsDir():
			hdr.Typeflag = tar.TypeDir
		case e.info.Mode().IsRegular():
			hdr.Typeflag = tar.TypeReg
			hdr.Size = e.info.Size()
		case e.info.Mode()&fs.ModeSymlink != 0:
			hdr.Typeflag = tar.TypeSymlink
			hdr.Linkname = e.link
			hdr.Mode = 0o777
		default:
			continue
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		f, err := os.Open(e.path)
		if err != nil {
			return err
		}
		n, err := io.CopyN(tw, f, hdr.Size)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s changed while it was sent: %w", e.name, err)
		}
		if n != hdr.Size {
			return fmt.Errorf("%s shrank while it was sent", e.name)
		}
	}
	return tw.Close()
}

// fsSpareBytes is the room an upload leaves free on the destination's
// filesystem, as Rex asks for 2 GiB. Tests lower it where the filesystem
// is small.
var fsSpareBytes uint64 = 2 << 30

// uploadPlan says where an upload goes, once its tar has checked out.
type uploadPlan struct {
	staging string // where the tar unpacks
	intoDir bool   // the destination is a directory: each root goes inside
	target  string // the destination for the one root, or the directory
	mustDir bool   // the destination must be a directory
	roots   int
	entries int
	size    int64
}

// planUpload resolves an upload's destination and checks what it can
// before any bytes move.
func planUpload(rawPath, workingDir string, roots, entries int, size int64) (*uploadPlan, *apiError) {
	dest, trailing, aerr := resolveFSPath(rawPath, workingDir)
	if aerr != nil {
		return nil, aerr
	}
	info, err := os.Stat(dest)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return nil, errBadRequest("%s: %v", dest, err)
	}
	p := &uploadPlan{roots: roots, entries: entries, size: size, mustDir: trailing}
	stagingParent := filepath.Dir(dest)
	switch {
	case exists && info.IsDir():
		p.intoDir, p.target = true, dest
	default:
		if exists && !info.Mode().IsRegular() {
			return nil, errBadRequest("%s is not a file or a directory", dest)
		}
		parentInfo, err := os.Stat(stagingParent)
		if err != nil || !parentInfo.IsDir() {
			return nil, errNotFound("the directory that would hold %s is not there", dest)
		}
		if roots != 1 {
			return nil, errBadRequest("%s is not a directory, so the tar must hold one top-level entry, not %d", dest, roots)
		}
		p.target = dest
	}
	if trailing && exists && !info.IsDir() {
		return nil, errBadRequest("%s is not a directory", dest)
	}
	if trailing && !exists {
		p.target = dest
	}
	// The destination's filesystem must hold the files with 2 GiB to spare.
	if free, err := freeSpace(stagingParent); err == nil {
		if uint64(size)+fsSpareBytes > free {
			return nil, errTooLarge("%s has %d bytes free, too few for %d bytes with 2 GiB to spare", stagingParent, free, size)
		}
	}
	staging, err := os.MkdirTemp(stagingParent, ".rex-fs-upload-*")
	if err != nil {
		return nil, errInternal("making a place for the upload: %v", err)
	}
	p.staging = staging
	return p, nil
}

// unpackTar reads a hostile tar into the plan's staging directory, then
// moves the top-level entries into place. A failure before the move leaves
// the destination unchanged.
func unpackTar(r io.Reader, p *uploadPlan) *fsError {
	defer os.RemoveAll(p.staging)
	tr := tar.NewReader(r)
	seen := map[string]bool{}
	roots := map[string]bool{}
	entries := 0
	var size int64
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fsPolicy("the tar is malformed or cut short: %v", err)
		}
		name := path.Clean(strings.TrimSuffix(hdr.Name, "/"))
		if aerr := checkTarName(name); aerr != nil {
			return aerr
		}
		if seen[name] {
			return fsPolicy("%s appears twice", name)
		}
		seen[name] = true
		entries++
		if entries > p.entries {
			return fsPolicy("the tar holds more than its %d entries", p.entries)
		}
		roots[firstPart(name)] = true
		if len(roots) > p.roots {
			return fsPolicy("the tar holds more than its %d top-level entries", p.roots)
		}
		dest := filepath.Join(p.staging, filepath.FromSlash(name))
		if err := safeParents(p.staging, name); err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, fs.FileMode(hdr.Mode)&0o777); err != nil {
				return fsWriteError(err)
			}
		case tar.TypeReg, tar.TypeRegA:
			if hdr.Size < 0 {
				return fsPolicy("%s has a negative size", name)
			}
			size += hdr.Size
			if size > p.size {
				return fsPolicy("the tar holds more file content than its %d bytes", p.size)
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return fsWriteError(err)
			}
			f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fs.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return fsWriteError(err)
			}
			n, err := io.CopyN(f, tr, hdr.Size)
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				return fsPolicy("%s was cut short", name)
			}
			if n != hdr.Size {
				return fsPolicy("%s was cut short", name)
			}
		case tar.TypeSymlink:
			if strings.ContainsRune(hdr.Linkname, 0) {
				return fsPolicy("%s has an invalid link", name)
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return fsWriteError(err)
			}
			if err := os.Symlink(hdr.Linkname, dest); err != nil {
				return fsWriteError(err)
			}
		case tar.TypeLink:
			return fsPolicy("%s is a hard link, which is not accepted", name)
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			return fsPolicy("%s is a device or a pipe, which is not accepted", name)
		default:
			return fsPolicy("%s is of a kind the block does not write", name)
		}
	}
	// Every top-level entry is present in the staging directory, or the
	// tar was empty.
	staged, err := os.ReadDir(p.staging)
	if err != nil {
		return fsInternal(err)
	}
	if len(staged) != len(roots) || len(roots) == 0 {
		return fsPolicy("the tar's top-level entries are not the ones it counted")
	}
	return commitUpload(p, staged)
}

// checkTarName refuses a name that is absolute or has a .. part.
func checkTarName(name string) *fsError {
	if name == "." || name == "" {
		return fsPolicy("an entry has no name")
	}
	if path.IsAbs(name) || strings.ContainsRune(name, '\\') || filepath.IsAbs(name) {
		return fsPolicy("%s is an absolute or invalid name", name)
	}
	if name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") || strings.HasSuffix(name, "/..") {
		return fsPolicy("%s names a parent directory", name)
	}
	return nil
}

func firstPart(name string) string {
	if i := strings.IndexByte(name, '/'); i >= 0 {
		return name[:i]
	}
	return name
}

// safeParents refuses a path that would be written through a symbolic
// link from earlier in the same tar.
func safeParents(staging, name string) *fsError {
	parts := strings.Split(name, "/")
	dir := staging
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fsInternal(err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fsPolicy("%s is written through a symbolic link", name)
		}
	}
	return nil
}

// commitUpload moves the staged top-level entries into the destination,
// merging into existing directories. A type conflict stops before any move.
func commitUpload(p *uploadPlan, staged []fs.DirEntry) *fsError {
	type move struct{ from, to string }
	var moves []move
	if p.intoDir {
		for _, e := range staged {
			moves = append(moves, move{filepath.Join(p.staging, e.Name()), filepath.Join(p.target, e.Name())})
		}
	} else {
		if len(staged) != 1 {
			return fsPolicy("the destination is not a directory, so the tar must hold one top-level entry")
		}
		moves = append(moves, move{filepath.Join(p.staging, staged[0].Name()), p.target})
		if p.mustDir {
			info, err := os.Lstat(moves[0].from)
			if err != nil {
				return fsInternal(err)
			}
			if !info.IsDir() {
				return fsPolicy("%s must be a directory", p.target)
			}
		}
	}
	for _, m := range moves {
		if err := checkMerge(m.from, m.to); err != nil {
			return err
		}
	}
	for _, m := range moves {
		if err := mergeMove(m.from, m.to); err != nil {
			return fsInternal(err)
		}
	}
	return nil
}

// checkMerge refuses a file where the destination has a directory, or the
// reverse, before anything moves.
func checkMerge(from, to string) *fsError {
	src, err := os.Lstat(from)
	if err != nil {
		return fsInternal(err)
	}
	dst, err := os.Lstat(to)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fsInternal(err)
	}
	if src.IsDir() != dst.IsDir() {
		return fsPolicy("%s would replace a %s with a %s", to, kindOf(dst), kindOf(src))
	}
	if !src.IsDir() {
		return nil
	}
	children, err := os.ReadDir(from)
	if err != nil {
		return fsInternal(err)
	}
	for _, c := range children {
		if aerr := checkMerge(filepath.Join(from, c.Name()), filepath.Join(to, c.Name())); aerr != nil {
			return aerr
		}
	}
	return nil
}

func kindOf(info fs.FileInfo) string {
	if info.IsDir() {
		return "directory"
	}
	return "file"
}

// mergeMove puts from at to: over a file, or merged into a directory,
// leaving the files already there that the tar did not send.
func mergeMove(from, to string) error {
	src, err := os.Lstat(from)
	if err != nil {
		return err
	}
	dst, err := os.Lstat(to)
	if os.IsNotExist(err) {
		return os.Rename(from, to)
	}
	if err != nil {
		return err
	}
	if src.IsDir() && dst.IsDir() {
		children, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, c := range children {
			if err := mergeMove(filepath.Join(from, c.Name()), filepath.Join(to, c.Name())); err != nil {
				return err
			}
		}
		return os.Remove(from)
	}
	if err := os.Remove(to); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(from, to)
}

func fsWriteError(err error) *fsError {
	if isDiskFull(err) {
		return &fsError{code: "resource_exhausted", err: err}
	}
	return fsInternal(err)
}

// fsPath turns a path a client sends into an absolute path on this
// machine: ~ is the home directory, and a relative path is the block's
// working directory. The second result says the path ended with a
// separator, so it must be a directory.
func resolveFSPath(raw, workingDir string) (string, bool, *apiError) {
	trailing := strings.HasSuffix(raw, "/") || runtime.GOOS == "windows" && strings.HasSuffix(raw, "\\")
	var p string
	switch {
	case raw == "":
		p = workingDir
	case raw == "~" || strings.HasPrefix(raw, "~/") || runtime.GOOS == "windows" && strings.HasPrefix(raw, `~\`):
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false, errInternal("finding the home directory: %v", err)
		}
		rest := strings.TrimPrefix(strings.TrimPrefix(raw, "~"), "/")
		if runtime.GOOS == "windows" {
			rest = strings.TrimPrefix(rest, `\`)
		}
		p = filepath.Join(home, rest)
	case runtime.GOOS == "windows" && strings.HasPrefix(raw, "/") && len(raw) >= 3 && raw[2] == ':':
		p = filepath.FromSlash(raw[1:])
	case runtime.GOOS == "windows" && strings.HasPrefix(raw, `\`) && !strings.HasPrefix(raw, `\\`):
		drive := filepath.VolumeName(workingDir)
		p = drive + raw
	default:
		p = raw
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(workingDir, p)
	}
	return filepath.Clean(p), trailing, nil
}

// freeSpace returns the bytes free on the filesystem of path.
func freeSpaceOf(path string) (uint64, error) { return freeSpace(path) }
