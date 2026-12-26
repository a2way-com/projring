package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func initRepo(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	work := filepath.Join(base, "work")
	gitRun(t, base, "init", "--bare", "-b", "main", remote)
	gitRun(t, base, "init", "-b", "main", work)
	gitRun(t, work, "config", "user.email", "test@example.com")
	gitRun(t, work, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(work, "file.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, work, "add", ".")
	gitRun(t, work, "commit", "-m", "one")
	gitRun(t, work, "remote", "add", "origin", remote)
	gitRun(t, work, "push", "-u", "origin", "main")
	return work
}

func TestInspect(t *testing.T) {
	work := initRepo(t)
	if got := Inspect("work", work, false); got.State != InSync {
		t.Fatalf("clean repo: state = %s, want %s (%+v)", got.State, InSync, got)
	}
	if err := os.WriteFile(filepath.Join(work, "file.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Inspect("work", work, false); got.State != WIP {
		t.Fatalf("dirty repo: state = %s, want %s", got.State, WIP)
	}
	gitRun(t, work, "add", ".")
	gitRun(t, work, "commit", "-m", "two")
	if got := Inspect("work", work, false); got.State != NotInSync {
		t.Fatalf("ahead repo: state = %s, want %s", got.State, NotInSync)
	}
	gitRun(t, work, "push")
	if got := Inspect("work", work, false); got.State != InSync {
		t.Fatalf("pushed repo: state = %s, want %s", got.State, InSync)
	}
	gitRun(t, work, "branch", "feature")
	if got := Inspect("work", work, false); got.State != NotInSync {
		t.Fatalf("branch without upstream: state = %s, want %s", got.State, NotInSync)
	}
}

func TestInspectLocalOnlyBranches(t *testing.T) {
	work := initRepo(t)
	gitRun(t, work, "branch", "dev")
	if got := Inspect("work", work, false); got.State != NotInSync {
		t.Fatalf("branch without upstream: state = %s, want %s", got.State, NotInSync)
	}
	got := Inspect("work", work, false, "dev")
	if got.State != InSync {
		t.Fatalf("ignored local-only branch: state = %s, want %s (%+v)", got.State, InSync, got)
	}
	var found bool
	for _, b := range got.Branches {
		if b.Name == "dev" {
			found = true
			if !b.LocalOnly {
				t.Errorf("dev branch localOnly = false, want true")
			}
			if !b.Synced() {
				t.Errorf("local-only branch Synced() = false, want true")
			}
		}
	}
	if !found {
		t.Fatalf("dev branch missing from %+v", got.Branches)
	}
	gitRun(t, work, "branch", "feature")
	if got := Inspect("work", work, false, "dev"); got.State != NotInSync {
		t.Fatalf("non-ignored branch without upstream: state = %s, want %s", got.State, NotInSync)
	}
}

func TestInspectMissing(t *testing.T) {
	st := Inspect("gone", filepath.Join(t.TempDir(), "nope"), false)
	if st.State != Missing {
		t.Fatalf("state = %s, want %s", st.State, Missing)
	}
}

func TestInspectNoGit(t *testing.T) {
	st := Inspect("plain", t.TempDir(), false)
	if st.State != NoGit {
		t.Fatalf("state = %s, want %s", st.State, NoGit)
	}
}

func TestParseTrack(t *testing.T) {
	cases := []struct {
		track         string
		ahead, behind int
		gone          bool
	}{
		{"", 0, 0, false},
		{"[ahead 2]", 2, 0, false},
		{"[behind 3]", 0, 3, false},
		{"[ahead 2, behind 1]", 2, 1, false},
		{"[gone]", 0, 0, true},
	}
	for _, c := range cases {
		var b Branch
		parseTrack(&b, c.track)
		if b.Ahead != c.ahead || b.Behind != c.behind || b.Gone != c.gone {
			t.Errorf("parseTrack(%q) = ahead %d, behind %d, gone %v; want %d, %d, %v",
				c.track, b.Ahead, b.Behind, b.Gone, c.ahead, c.behind, c.gone)
		}
	}
}

func TestExpandTildify(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, want := Expand("~/Projects"), filepath.Join(home, "Projects"); got != want {
		t.Errorf("Expand(~/Projects) = %q, want %q", got, want)
	}
	if got, want := Tildify(filepath.Join(home, "Projects", "x")), "~/Projects/x"; got != want {
		t.Errorf("Tildify = %q, want %q", got, want)
	}
	if got := Tildify("/elsewhere/x"); got != "/elsewhere/x" {
		t.Errorf("Tildify(/elsewhere/x) = %q", got)
	}
}
