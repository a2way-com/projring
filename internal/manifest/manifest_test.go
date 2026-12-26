package manifest

import (
	"strings"
	"testing"
)

const sample = `# a Projectsfile
[alpha]
path = ~/Projects/alpha
remote = git@example.com:a/alpha.git
tags = go, cli
note = first project # inline comments are dropped
local-only-branches = dev, wip

[beta]
path = ~/Projects/beta

[gamma]
note = no path, so it defaults
`

func TestParseProjects(t *testing.T) {
	f, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	projects := f.Projects()
	if len(projects) != 3 {
		t.Fatalf("got %d projects, want 3", len(projects))
	}
	alpha := projects[0]
	if alpha.Name != "alpha" {
		t.Errorf("name = %q", alpha.Name)
	}
	if alpha.Path != "~/Projects/alpha" {
		t.Errorf("path = %q", alpha.Path)
	}
	if alpha.Remote != "git@example.com:a/alpha.git" {
		t.Errorf("remote = %q", alpha.Remote)
	}
	if alpha.Note != "first project" {
		t.Errorf("note = %q", alpha.Note)
	}
	if got := strings.Join(alpha.Tags, ","); got != "go,cli" {
		t.Errorf("tags = %q", got)
	}
	if got := strings.Join(alpha.LocalOnlyBranches, ","); got != "dev,wip" {
		t.Errorf("local-only-branches = %q", got)
	}
	if projects[2].Path != "" {
		t.Errorf("gamma path = %q, want empty", projects[2].Path)
	}
}

func TestProjectByName(t *testing.T) {
	f, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := f.Project("beta"); !ok || p.Path != "~/Projects/beta" {
		t.Fatalf("Project(beta) = %+v, %v", p, ok)
	}
	if _, ok := f.Project("nope"); ok {
		t.Fatal("Project(nope) found something")
	}
}

func TestAddRemove(t *testing.T) {
	f, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	f.Add(Project{
		Name:              "delta",
		Path:              "~/Projects/delta",
		Tags:              []string{"x", "y"},
		LocalOnlyBranches: []string{"dev"},
	})
	if len(f.Projects()) != 4 {
		t.Fatalf("after add: %d projects, want 4", len(f.Projects()))
	}
	if n := f.Remove("beta"); n != 1 {
		t.Fatalf("Remove(beta) = %d, want 1", n)
	}
	if _, ok := f.Project("beta"); ok {
		t.Fatal("beta still present after Remove")
	}
	reparsed, err := Parse(strings.NewReader(f.String()))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reparsed.Projects()); got != 3 {
		t.Fatalf("round trip: %d projects, want 3", got)
	}
	if p, ok := reparsed.Project("delta"); !ok || strings.Join(p.Tags, ",") != "x,y" {
		t.Fatalf("round trip delta = %+v, %v", p, ok)
	}
	if p, ok := reparsed.Project("delta"); !ok || strings.Join(p.LocalOnlyBranches, ",") != "dev" {
		t.Fatalf("round trip delta local-only-branches = %+v, %v", p, ok)
	}
}

func TestRemoveSections(t *testing.T) {
	f, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	f.Add(Project{Name: "alpha", Path: "~/elsewhere/alpha"})
	seen := map[string]bool{}
	removed := f.RemoveSections(func(p Project) bool {
		if seen[p.Name] {
			return true
		}
		seen[p.Name] = true
		return false
	})
	if len(removed) != 1 || removed[0].Name != "alpha" {
		t.Fatalf("removed = %+v, want the second alpha", removed)
	}
	if got := len(f.Projects()); got != 3 {
		t.Fatalf("after dedupe: %d projects, want 3", got)
	}
	if p, ok := f.Project("alpha"); !ok || p.Path != "~/Projects/alpha" {
		t.Fatalf("kept alpha = %+v, %v", p, ok)
	}
}

func TestTemplateHasNoProjects(t *testing.T) {
	f, err := Parse(strings.NewReader(Template))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(f.Projects()); got != 0 {
		t.Fatalf("template parses to %d projects, want 0", got)
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"alpha", "a-b_c.d"} {
		if !ValidName(name) {
			t.Errorf("ValidName(%q) = false", name)
		}
	}
	for _, name := range []string{"", "a[b", "a]b", "a\nb"} {
		if ValidName(name) {
			t.Errorf("ValidName(%q) = true", name)
		}
	}
}
