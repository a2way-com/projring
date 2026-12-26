// Package cli implements the projring command line.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/a2way-com/projring/internal/manifest"
	"github.com/a2way-com/projring/internal/project"
)

// Version is the released version. Override it at build time with:
//
//	go build -ldflags "-X github.com/a2way-com/projring/internal/cli.Version=1.2.3"
var Version = "dev"

const usage = `projring - one manifest (~/Projectsfile), every project.

  projring list       show the manifest
  projring status     live git state: In sync, Not in sync, WIP
  projring add        track a project: projring add PATH
  projring remove     forget one project
  projring discover   add projects found under ~/Projects
  projring check      list entries whose path is gone
  projring clean      drop duplicates and missing entries
  projring sync       discover and clean in one go
  projring edit       open the manifest in $EDITOR
  projring path       print a project's directory
  projring open       open a project's directory
  projring version    print the version
  projring completions bash|zsh|fish

Flags: --json (list, status, check), --fetch (status), --verbose (status),
       --dry-run (discover), --save (clean), --dir DIR (discover),
       --name/--tags/--note/--remote (add).

Environment: PROJECTSFILE (default ~/Projectsfile), PROJECTS_DIR (default ~/Projects).`

type app struct {
	out      io.Writer
	errOut   io.Writer
	filePath string
	file     *manifest.File
}

type listJSON struct {
	Name              string   `json:"name"`
	Path              string   `json:"path"`
	Remote            string   `json:"remote,omitempty"`
	Tags              []string `json:"tags,omitempty"`
	Note              string   `json:"note,omitempty"`
	LocalOnlyBranches []string `json:"localOnlyBranches,omitempty"`
}

type missingJSON struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Run executes one projring invocation and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	cmd := args[0]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, usage)
		return 0
	case "version", "-v", "--version":
		fmt.Fprintf(stdout, "projring %s\n", Version)
		return 0
	case "completions":
		return completions(args[1:], stdout, stderr)
	case "list", "status", "add", "remove", "discover", "check", "clean",
		"sync", "edit", "path", "open":
	default:
		fmt.Fprintln(stdout, usage)
		return 0
	}

	path, err := manifestPath()
	if err != nil {
		fmt.Fprintf(stderr, "projring: %v\n", err)
		return 1
	}
	created, err := manifest.Ensure(path)
	if err != nil {
		fmt.Fprintf(stderr, "projring: %v\n", err)
		return 1
	}
	if created {
		fmt.Fprintf(stderr, "projring: created %s\n", path)
	}
	if needsLock(cmd, args[1:]) {
		unlock, err := manifest.Lock(path)
		if err != nil {
			fmt.Fprintf(stderr, "projring: %v\n", err)
			return 1
		}
		defer unlock()
	}
	f, err := manifest.Load(path)
	if err != nil {
		fmt.Fprintf(stderr, "projring: %v\n", err)
		return 1
	}
	a := &app{out: stdout, errOut: stderr, filePath: path, file: f}

	switch cmd {
	case "list":
		return a.list(args[1:])
	case "status":
		return a.status(args[1:])
	case "add":
		return a.add(args[1:])
	case "remove":
		return a.remove(args[1:])
	case "discover":
		return a.discover(args[1:])
	case "check":
		return a.check(args[1:])
	case "clean":
		return a.clean(args[1:])
	case "sync":
		return a.sync(args[1:])
	case "edit":
		return a.edit()
	case "path":
		return a.path(args[1:])
	case "open":
		return a.open(args[1:])
	}
	return 0
}

func manifestPath() (string, error) {
	if p := os.Getenv("PROJECTSFILE"); p != "" {
		return project.Expand(p), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, manifest.DefaultName), nil
}

// needsLock reports whether a command may write the manifest.
func needsLock(cmd string, args []string) bool {
	switch cmd {
	case "add", "remove", "discover", "sync", "edit":
		return true
	case "clean":
		for _, a := range args {
			if a == "--save" {
				return true
			}
		}
	}
	return false
}

// extractFlag removes one flag from args.
func extractFlag(args []string, flag string) ([]string, bool) {
	rest := make([]string, 0, len(args))
	found := false
	for _, a := range args {
		if a == flag {
			found = true
			continue
		}
		rest = append(rest, a)
	}
	return rest, found
}

// extractOption removes one option and its value from args.
func extractOption(args []string, name string) ([]string, string) {
	rest := make([]string, 0, len(args))
	value := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == name:
			if i+1 < len(args) {
				value = args[i+1]
				i++
			}
		case strings.HasPrefix(a, name+"="):
			value = strings.TrimPrefix(a, name+"=")
		default:
			rest = append(rest, a)
		}
	}
	return rest, value
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// dir is the project's directory: its path, or the default under the root.
func (a *app) dir(p manifest.Project) string {
	path := p.Path
	if path == "" {
		path = filepath.Join(project.Root(), p.Name)
	}
	path = filepath.Clean(project.Expand(path))
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func (a *app) printJSON(v any) int {
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		a.warn("json", err)
		return 1
	}
	return 0
}

func (a *app) warn(what string, err error) {
	fmt.Fprintf(a.errOut, "projring: %s: %v\n", what, err)
}

func (a *app) list(args []string) int {
	_, asJSON := extractFlag(args, "--json")
	projects := a.file.Projects()
	items := make([]listJSON, 0, len(projects))
	for _, p := range projects {
		items = append(items, listJSON{
			Name:              p.Name,
			Path:              a.dir(p),
			Remote:            p.Remote,
			Tags:              p.Tags,
			Note:              p.Note,
			LocalOnlyBranches: p.LocalOnlyBranches,
		})
	}
	if asJSON {
		return a.printJSON(struct {
			Projects []listJSON `json:"projects"`
		}{items})
	}
	for _, p := range items {
		fmt.Fprintf(a.out, "%s  %s", p.Name, p.Path)
		if len(p.Tags) > 0 {
			fmt.Fprintf(a.out, "  [%s]", strings.Join(p.Tags, ", "))
		}
		if p.Note != "" {
			fmt.Fprintf(a.out, "  %s", p.Note)
		}
		fmt.Fprintln(a.out)
	}
	return 0
}

func (a *app) status(args []string) int {
	args, asJSON := extractFlag(args, "--json")
	args, fetch := extractFlag(args, "--fetch")
	args, verbose := extractFlag(args, "--verbose")
	if !verbose {
		args, verbose = extractFlag(args, "-v")
	}
	want := map[string]bool{}
	for _, n := range args {
		want[n] = true
	}
	found := map[string]bool{}
	statuses := make([]project.Status, 0, len(want))
	for _, p := range a.file.Projects() {
		if len(want) > 0 && !want[p.Name] {
			continue
		}
		found[p.Name] = true
		statuses = append(statuses, project.Inspect(p.Name, a.dir(p), fetch, p.LocalOnlyBranches...))
	}
	if asJSON {
		if rc := a.printJSON(struct {
			Projects []project.Status `json:"projects"`
		}{statuses}); rc != 0 {
			return rc
		}
	} else {
		for _, s := range statuses {
			fmt.Fprintf(a.out, "%-12s %s  %s\n", s.State.Label(), s.Name, s.Path)
			if !verbose {
				continue
			}
			for _, b := range s.Branches {
				fmt.Fprintf(a.out, "  %-20s %s\n", b.Name, b.String())
			}
			if s.Detail != "" {
				fmt.Fprintf(a.out, "  %s\n", s.Detail)
			}
		}
	}
	code := 0
	for _, n := range args {
		if !found[n] {
			fmt.Fprintf(a.errOut, "projring: not tracked: %s\n", n)
			code = 1
		}
	}
	return code
}

func (a *app) add(args []string) int {
	args, name := extractOption(args, "--name")
	args, tags := extractOption(args, "--tags")
	args, note := extractOption(args, "--note")
	args, remote := extractOption(args, "--remote")
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "projring: add needs a path, e.g. projring add ~/Projects/foo")
		return 1
	}
	target := project.Expand(args[0])
	if !isDir(target) {
		alt := filepath.Join(project.Root(), args[0])
		if isDir(alt) {
			target = alt
		} else {
			a.warn(target, fmt.Errorf("not a directory"))
			return 1
		}
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		a.warn(target, err)
		return 1
	}
	abs = filepath.Clean(abs)
	if name == "" {
		name = filepath.Base(abs)
	}
	if !manifest.ValidName(name) {
		a.warn("name", fmt.Errorf("%q cannot be a section name", name))
		return 1
	}
	for _, p := range a.file.Projects() {
		if p.Name == name {
			fmt.Fprintf(a.out, "%s is already tracked\n", name)
			return 0
		}
		if filepath.Clean(a.dir(p)) == abs {
			fmt.Fprintf(a.out, "%s is already tracked as %s\n", abs, p.Name)
			return 0
		}
	}
	if remote == "" {
		remote = project.Origin(abs)
	}
	p := manifest.Project{
		Name:   name,
		Path:   project.Tildify(abs),
		Remote: remote,
		Tags:   manifest.SplitTags(tags),
		Note:   note,
	}
	a.file.Add(p)
	if err := a.file.Save(a.filePath); err != nil {
		a.warn(a.filePath, err)
		return 1
	}
	fmt.Fprintf(a.out, "added %s (%s)\n", name, p.Path)
	return 0
}

func (a *app) remove(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "projring: remove needs a project name")
		return 1
	}
	changed := false
	for _, name := range args {
		if a.file.Remove(name) == 0 {
			fmt.Fprintf(a.errOut, "projring: not tracked: %s\n", name)
			continue
		}
		changed = true
		fmt.Fprintf(a.out, "removed %s\n", name)
	}
	if !changed {
		return 1
	}
	if err := a.file.Save(a.filePath); err != nil {
		a.warn(a.filePath, err)
		return 1
	}
	return 0
}

func (a *app) discover(args []string) int {
	args, dir := extractOption(args, "--dir")
	_, dry := extractFlag(args, "--dry-run")
	root := project.Root()
	if dir != "" {
		root = project.Expand(dir)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		a.warn(root, err)
		return 1
	}
	tracked := map[string]bool{}
	names := map[string]bool{}
	for _, p := range a.file.Projects() {
		tracked[filepath.Clean(a.dir(p))] = true
		names[p.Name] = true
	}
	changed := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		path := filepath.Join(root, e.Name())
		if !isDir(path) {
			continue
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			a.warn(path, err)
			continue
		}
		abs = filepath.Clean(abs)
		if tracked[abs] {
			continue
		}
		if !manifest.ValidName(e.Name()) {
			fmt.Fprintf(a.errOut, "projring: skipping %s (name is not a valid section)\n", path)
			continue
		}
		if names[e.Name()] {
			fmt.Fprintf(a.errOut, "projring: skipping %s (name already tracked)\n", path)
			continue
		}
		p := manifest.Project{
			Name:   e.Name(),
			Path:   project.Tildify(abs),
			Remote: project.Origin(abs),
		}
		if dry {
			fmt.Fprintf(a.out, "would add %s (%s)\n", p.Name, p.Path)
			continue
		}
		a.file.Add(p)
		names[p.Name] = true
		tracked[abs] = true
		changed = true
		fmt.Fprintf(a.out, "added %s (%s)\n", p.Name, p.Path)
	}
	if changed {
		if err := a.file.Save(a.filePath); err != nil {
			a.warn(a.filePath, err)
			return 1
		}
	}
	return 0
}

func (a *app) check(args []string) int {
	_, asJSON := extractFlag(args, "--json")
	missing := []missingJSON{}
	for _, p := range a.file.Projects() {
		path := a.dir(p)
		if isDir(path) {
			continue
		}
		missing = append(missing, missingJSON{Name: p.Name, Path: path})
		if !asJSON {
			fmt.Fprintf(a.out, "missing  %s  %s\n", p.Name, path)
		}
	}
	if asJSON {
		code := 0
		if len(missing) > 0 {
			code = 1
		}
		if rc := a.printJSON(struct {
			Missing []missingJSON `json:"missing"`
			OK      bool          `json:"ok"`
		}{missing, len(missing) == 0}); rc != 0 {
			return rc
		}
		return code
	}
	if len(missing) == 0 {
		fmt.Fprintf(a.out, "everything in %s exists\n", a.filePath)
		return 0
	}
	return 1
}

func (a *app) clean(args []string) int {
	_, save := extractFlag(args, "--save")
	seen := map[string]bool{}
	a.file.RemoveSections(func(p manifest.Project) bool {
		path := a.dir(p)
		if seen[path] {
			fmt.Fprintf(a.out, "duplicate  %s  %s\n", p.Name, path)
			return true
		}
		seen[path] = true
		if !isDir(path) {
			fmt.Fprintf(a.out, "missing    %s  %s\n", p.Name, path)
			return true
		}
		return false
	})
	if !save {
		fmt.Fprintln(a.out, "(dry run: projring clean --save to apply)")
		return 0
	}
	if err := a.file.Save(a.filePath); err != nil {
		a.warn(a.filePath, err)
		return 1
	}
	fmt.Fprintf(a.out, "cleaned %s\n", a.filePath)
	return 0
}

func (a *app) sync(args []string) int {
	if code := a.discover(args); code != 0 {
		return code
	}
	return a.clean([]string{"--save"})
}

func (a *app) edit() int {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		fmt.Fprintln(a.errOut, "projring: set $EDITOR or $VISUAL")
		return 1
	}
	fields := strings.Fields(editor)
	cmd := exec.Command(fields[0], append(fields[1:], a.filePath)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		a.warn("editor", err)
		return 1
	}
	return 0
}

func (a *app) path(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "projring: path needs a project name")
		return 1
	}
	p, ok := a.file.Project(args[0])
	if !ok {
		fmt.Fprintf(a.errOut, "projring: not tracked: %s\n", args[0])
		return 1
	}
	fmt.Fprintln(a.out, a.dir(p))
	return 0
}

func (a *app) open(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(a.errOut, "projring: open needs a project name")
		return 1
	}
	p, ok := a.file.Project(args[0])
	if !ok {
		fmt.Fprintf(a.errOut, "projring: not tracked: %s\n", args[0])
		return 1
	}
	dir := a.dir(p)
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	if err := exec.Command(opener, dir).Start(); err != nil {
		fmt.Fprintln(a.out, dir)
		a.warn("open", err)
		return 1
	}
	return 0
}
