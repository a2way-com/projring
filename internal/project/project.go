// Package project inspects a project directory and reports its git state.
package project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Root is where projects live by default: $PROJECTS_DIR, or ~/Projects.
func Root() string {
	if dir := os.Getenv("PROJECTS_DIR"); dir != "" {
		return Expand(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "Projects"
	}
	return filepath.Join(home, "Projects")
}

// Expand resolves a leading ~ to the home directory.
func Expand(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

// Tildify shortens a path under the home directory to ~/...
func Tildify(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(os.PathSeparator)) {
		return "~" + path[len(home):]
	}
	return path
}

// State is the overall state of one project.
type State string

const (
	InSync    State = "in-sync"
	NotInSync State = "not-in-sync"
	WIP       State = "wip"
	Missing   State = "missing"
	NoGit     State = "no-git"
)

// Label is the human wording of a state.
func (s State) Label() string {
	switch s {
	case InSync:
		return "In sync"
	case NotInSync:
		return "Not in sync"
	case WIP:
		return "WIP"
	case Missing:
		return "Missing"
	case NoGit:
		return "No git"
	}
	return string(s)
}

// Branch is one local branch and how it compares with its upstream.
type Branch struct {
	Name      string `json:"name"`
	Upstream  string `json:"upstream,omitempty"`
	Ahead     int    `json:"ahead,omitempty"`
	Behind    int    `json:"behind,omitempty"`
	Gone      bool   `json:"gone,omitempty"`
	LocalOnly bool   `json:"localOnly,omitempty"`
}

// Synced reports whether the branch matches its remote-tracking branch.
// Local-only branches are ignored, so they always count as synced.
func (b Branch) Synced() bool {
	if b.LocalOnly {
		return true
	}
	return b.Upstream != "" && !b.Gone && b.Ahead == 0 && b.Behind == 0
}

// String describes the branch in one line.
func (b Branch) String() string {
	if b.LocalOnly {
		return "local-only (ignored)"
	}
	switch {
	case b.Upstream == "":
		return "no upstream"
	case b.Gone:
		return b.Upstream + " (gone)"
	case b.Ahead > 0 && b.Behind > 0:
		return fmt.Sprintf("ahead %d, behind %d of %s", b.Ahead, b.Behind, b.Upstream)
	case b.Ahead > 0:
		return fmt.Sprintf("ahead %d of %s", b.Ahead, b.Upstream)
	case b.Behind > 0:
		return fmt.Sprintf("behind %d of %s", b.Behind, b.Upstream)
	}
	return "in sync with " + b.Upstream
}

// Status is the inspected state of one project.
type Status struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	State    State    `json:"state"`
	Branch   string   `json:"branch,omitempty"`
	Dirty    bool     `json:"dirty,omitempty"`
	Branches []Branch `json:"branches,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

// Inspect looks at the project at path. With fetch it first updates the
// remote-tracking refs, which needs the network. Branch names given in
// localOnly are ignored by the sync check.
func Inspect(name, path string, fetch bool, localOnly ...string) Status {
	st := Status{Name: name, Path: path}
	info, err := os.Stat(path)
	if err != nil {
		st.State = Missing
		st.Detail = "path not found"
		return st
	}
	if !info.IsDir() {
		st.State = Missing
		st.Detail = "not a directory"
		return st
	}
	if _, err := git(path, "rev-parse", "--is-inside-work-tree"); err != nil {
		st.State = NoGit
		st.Detail = "not a git repository"
		return st
	}
	if fetch {
		if _, err := git(path, "fetch", "--all", "--prune"); err != nil {
			st.Detail = "fetch failed"
		}
	}
	if out, err := git(path, "branch", "--show-current"); err == nil {
		st.Branch = strings.TrimSpace(out)
	}
	if out, err := git(path, "status", "--porcelain"); err == nil {
		st.Dirty = strings.TrimSpace(out) != ""
	}
	st.Branches = branches(path, localOnly)
	synced := true
	for _, b := range st.Branches {
		if !b.Synced() {
			synced = false
			break
		}
	}
	switch {
	case st.Dirty:
		st.State = WIP
	case !synced:
		st.State = NotInSync
	default:
		st.State = InSync
	}
	return st
}

// Origin returns the origin remote URL of the git repository at path, if any.
func Origin(path string) string {
	out, err := git(path, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func branches(path string, localOnly []string) []Branch {
	ignored := map[string]bool{}
	for _, name := range localOnly {
		ignored[name] = true
	}
	out, err := git(path, "for-each-ref",
		"--format=%(refname:short)%00%(upstream:short)%00%(upstream:track)",
		"refs/heads")
	if err != nil {
		return nil
	}
	var list []Branch
	for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) < 3 {
			continue
		}
		b := Branch{Name: parts[0], Upstream: parts[1], LocalOnly: ignored[parts[0]]}
		parseTrack(&b, parts[2])
		list = append(list, b)
	}
	return list
}

func parseTrack(b *Branch, track string) {
	track = strings.TrimSpace(track)
	track = strings.TrimSuffix(strings.TrimPrefix(track, "["), "]")
	if track == "" {
		return
	}
	for _, part := range strings.Split(track, ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "gone":
			b.Gone = true
		case strings.HasPrefix(part, "ahead "):
			b.Ahead, _ = strconv.Atoi(strings.TrimPrefix(part, "ahead "))
		case strings.HasPrefix(part, "behind "):
			b.Behind, _ = strconv.Atoi(strings.TrimPrefix(part, "behind "))
		}
	}
}

func git(path string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", path}, args...)...)
	out, err := cmd.Output()
	return string(out), err
}
