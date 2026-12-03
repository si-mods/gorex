// Package procmem reads the resident memory of a process and of the
// processes under it, from the system: the session server reports it for
// the program in each session (docs/DSK-019-developer-mode.md).
package procmem

import "errors"

// MaxTree is the most processes Tree reads: a program that starts more
// is reported with Truncated.
const MaxTree = 256

// TreeInfo is the resident memory of a process and of the processes under
// it. The sum counts the pages processes share once for each of them: it
// is resident memory, not what the tree would free if it ended.
type TreeInfo struct {
	// RSS is the first process's resident memory, in bytes: the root's
	// for Tree; for GroupTree the group leader's, or that of the first
	// member found once the leader ended. TreeRSS is that of every
	// process counted.
	RSS     uint64
	TreeRSS uint64
	// Processes is how many processes TreeRSS counts.
	Processes int
	// Truncated tells that the walk met more than MaxTree processes, and
	// TreeRSS counts only those among the first.
	Truncated bool
}

// Tree reads the resident memory of root and of the processes under it,
// at most MaxTree of them. A process that ends during the walk, or that
// this process may not read, is skipped; root itself is an error.
func Tree(root int) (TreeInfo, error) {
	procs, truncated, _, err := walk(root, MaxTree)
	if err != nil {
		return TreeInfo{}, err
	}
	rss, err := RSS(root)
	if err != nil {
		return TreeInfo{}, err
	}
	t := TreeInfo{RSS: rss, TreeRSS: rss, Processes: 1, Truncated: truncated}
	for _, p := range procs[1:] {
		if n, err := RSS(p.pid); err == nil {
			t.TreeRSS += n
			t.Processes++
		}
	}
	return t, nil
}

// GroupTree reads the resident memory of the processes under root, at
// most MaxTree of them, that are in process group pgid, and of every
// process under those: a shell's foreground job, each process of a
// pipeline among them, also after the group's leader ended. A process is
// counted once. It is an error when no process of the group is found, and
// on a system without process groups (Windows).
func GroupTree(root, pgid int) (TreeInfo, error) {
	procs, truncated, _, err := walk(root, MaxTree)
	if err != nil {
		return TreeInfo{}, err
	}
	t := TreeInfo{Truncated: truncated}
	counted := map[int]bool{}
	for _, p := range procs {
		// Breadth first, a parent comes before its children.
		if !counted[p.parent] {
			if g, err := processGroup(p.pid); err != nil || g != pgid {
				continue
			}
		}
		n, err := RSS(p.pid)
		if err != nil {
			continue
		}
		counted[p.pid] = true
		if t.Processes == 0 || p.pid == pgid {
			t.RSS = n
		}
		t.TreeRSS += n
		t.Processes++
	}
	if t.Processes == 0 {
		return TreeInfo{}, errNoGroup
	}
	return t, nil
}

// Descendants returns root and the processes under it, breadth first, at
// most limit of them; truncated tells that there were more, and partial
// that the children of a process under root could not be listed, other
// than because it ended. Such a process is kept without them. Root's
// listing failing is an error, and so is a system that lists none.
func Descendants(root, limit int) (pids []int, truncated, partial bool, err error) {
	procs, truncated, partial, err := walk(root, limit)
	pids = make([]int, len(procs))
	for i, p := range procs {
		pids[i] = p.pid
	}
	return pids, truncated, partial, err
}

// proc is a process the walk found, and its parent: 0 for the root.
type proc struct{ pid, parent int }

// walk is Descendants, with each process's parent.
func walk(root, limit int) (procs []proc, truncated, partial bool, err error) {
	if root <= 0 {
		return nil, false, false, errBadPID
	}
	list, err := lister()
	if err != nil {
		return []proc{{pid: root}}, false, false, err
	}
	seen := map[int]bool{root: true}
	procs = []proc{{pid: root}}
	for i := 0; i < len(procs); i++ {
		kids, err := list(procs[i].pid)
		if err != nil {
			if i == 0 {
				return procs, false, false, err
			}
			if !errors.Is(err, errGone) {
				partial = true
			}
			continue
		}
		for _, c := range kids {
			if c <= 0 || seen[c] {
				continue
			}
			if len(procs) >= limit {
				return procs, true, partial, nil
			}
			seen[c] = true
			procs = append(procs, proc{pid: c, parent: procs[i].pid})
		}
	}
	return procs, false, partial, nil
}

var (
	errBadPID  = errors.New("procmem: no such process id")
	errGone    = errors.New("procmem: the process ended")
	errNoGroup = errors.New("procmem: no process of the group")
)
