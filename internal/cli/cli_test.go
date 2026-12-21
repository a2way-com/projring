package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a2way-com/projring/internal/manifest"
	"github.com/a2way-com/projring/internal/project"
)

func runCLI(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("PROJECTSFILE", filepath.Join(dir, "Projectsfile"))
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func listProjects(t *testing.T, dir string) []manifest.Project {
	t.Helper()
	code, out, errOut := runCLI(t, dir, "list", "--json")
	if code != 0 {
		t.Fatalf("list exited %d: %s", code, errOut)
	}
	var v struct {
		Projects []manifest.Project `json:"projects"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("list json: %v\n%s", err, out)
	}
	return v.Projects
}

func TestAddListRemove(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "work", "alpha")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runCLI(t, base, "add", proj, "--tags", "go, cli", "--note", "first")
	if code != 0 {
		t.Fatalf("add exited %d: %s", code, errOut)
	}
	if !strings.Contains(out, "added alpha") {
		t.Fatalf("add output = %q", out)
	}
	projects := listProjects(t, base)
	if len(projects) != 1 || projects[0].Name != "alpha" {
		t.Fatalf("projects = %+v", projects)
	}
	if projects[0].Path != proj {
		t.Errorf("path = %q, want %q", projects[0].Path, proj)
	}
	if len(projects[0].Tags) != 2 || projects[0].Tags[0] != "go" || projects[0].Tags[1] != "cli" {
		t.Errorf("tags = %v", projects[0].Tags)
	}
	if projects[0].Note != "first" {
		t.Errorf("note = %q", projects[0].Note)
	}

	code, _, errOut = runCLI(t, base, "remove", "alpha")
	if code != 0 {
		t.Fatalf("remove exited %d: %s", code, errOut)
	}
	if got := listProjects(t, base); len(got) != 0 {
		t.Fatalf("after remove: %+v", got)
	}
}

func TestDiscoverCheckClean(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "Projects")
	for _, name := range []string{"alpha", "beta", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	code, _, errOut := runCLI(t, base, "discover", "--dir", root)
	if code != 0 {
		t.Fatalf("discover exited %d: %s", code, errOut)
	}
	projects := listProjects(t, base)
	if len(projects) != 2 {
		t.Fatalf("discovered %d projects, want 2: %+v", len(projects), projects)
	}

	if err := os.RemoveAll(filepath.Join(root, "beta")); err != nil {
		t.Fatal(err)
	}
	if code, _, _ = runCLI(t, base, "check"); code != 1 {
		t.Fatalf("check exited %d, want 1", code)
	}
	if code, _, errOut = runCLI(t, base, "clean", "--save"); code != 0 {
		t.Fatalf("clean exited %d: %s", code, errOut)
	}
	projects = listProjects(t, base)
	if len(projects) != 1 || projects[0].Name != "alpha" {
		t.Fatalf("after clean: %+v", projects)
	}
}

func TestStatus(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "plain")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runCLI(t, base, "add", proj); code != 0 {
		t.Fatalf("add exited %d: %s", code, errOut)
	}
	code, out, errOut := runCLI(t, base, "status", "--json")
	if code != 0 {
		t.Fatalf("status exited %d: %s", code, errOut)
	}
	var v struct {
		Projects []project.Status `json:"projects"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("status json: %v\n%s", err, out)
	}
	if len(v.Projects) != 1 || v.Projects[0].State != project.NoGit {
		t.Fatalf("status = %+v, want one no-git project", v.Projects)
	}
}
