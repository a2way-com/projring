// Package manifest reads and edits the Projectsfile: an INI-like list of
// projects with their path, git remote, tags and note.
package manifest

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// DefaultName is the manifest file name inside the home directory.
const DefaultName = "Projectsfile"

// Template is written when the manifest does not exist yet.
const Template = `# Projectsfile - every project, in one place.
#
#   [name] section, one per project, named after it,
#   keys: path, remote, tags, note, local-only-branches.
#   path defaults to ~/Projects/<name>.
#   # starts a comment.
#
#   projring list       show the manifest
#   projring status     live git state: In sync, Not in sync, WIP
#   projring add        track a project: projring add PATH
#   projring remove     forget one project
#   projring discover   add projects found under ~/Projects
#   projring check      entries whose path is gone
#   projring clean      drop duplicates and missing entries
#   projring sync       discover and clean in one go
#   projring edit       open this file in $EDITOR
#
# [example]
# path = ~/Projects/example
# remote = git@github.com:you/example.git
# tags = go, cli
# note = what it is
# local-only-branches = dev
`

// Project is one manifest entry.
type Project struct {
	Name              string   `json:"name"`
	Path              string   `json:"path,omitempty"`
	Remote            string   `json:"remote,omitempty"`
	Tags              []string `json:"tags,omitempty"`
	Note              string   `json:"note,omitempty"`
	LocalOnlyBranches []string `json:"localOnlyBranches,omitempty"`
}

// Kind describes what a line of the manifest is.
type Kind int

const (
	Blank Kind = iota
	Comment
	Section
	Entry
)

// Line is one physical line, kept so edits preserve comments and layout.
type Line struct {
	Kind    Kind
	Text    string // the line as written
	Key     string // for Entry lines: the key before =
	Value   string // for Entry lines: the value after =, without comments
	Section string // section the line belongs to
}

// File is a parsed manifest.
type File struct {
	Lines []Line
}

var (
	sectionRe       = regexp.MustCompile(`^\[([^\]]+)\]\s*$`)
	inlineCommentRe = regexp.MustCompile(`\s+#.*$`)
)

// Parse reads a manifest.
func Parse(r io.Reader) (*File, error) {
	f := &File{}
	section := ""
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		text := strings.TrimRight(sc.Text(), "\r")
		trimmed := strings.TrimSpace(text)
		switch {
		case trimmed == "":
			f.Lines = append(f.Lines, Line{Kind: Blank, Text: text, Section: section})
		case strings.HasPrefix(trimmed, "#"), strings.HasPrefix(trimmed, ";"):
			f.Lines = append(f.Lines, Line{Kind: Comment, Text: text, Section: section})
		case sectionRe.MatchString(trimmed):
			section = sectionRe.FindStringSubmatch(trimmed)[1]
			f.Lines = append(f.Lines, Line{Kind: Section, Text: text, Section: section})
		default:
			value := strings.TrimSpace(inlineCommentRe.ReplaceAllString(text, ""))
			key, val, found := strings.Cut(value, "=")
			if !found || strings.TrimSpace(key) == "" {
				f.Lines = append(f.Lines, Line{Kind: Comment, Text: text, Section: section})
				continue
			}
			f.Lines = append(f.Lines, Line{
				Kind:    Entry,
				Text:    text,
				Key:     strings.TrimSpace(key),
				Value:   strings.TrimSpace(val),
				Section: section,
			})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return f, nil
}

// Load parses the manifest at path.
func Load(path string) (*File, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return Parse(fh)
}

// Ensure creates the manifest with Template if it does not exist.
// It reports whether the file was created.
func Ensure(path string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, []byte(Template), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// Save writes the manifest atomically.
func (f *File) Save(path string) error {
	var b strings.Builder
	for _, l := range f.Lines {
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".projectsfile-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.WriteString(b.String()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// ValidName reports whether name can be used as a section header.
func ValidName(name string) bool {
	return name != "" && !strings.ContainsAny(name, "[]\n\r")
}

// SplitTags splits a comma-separated tag list.
func SplitTags(s string) []string {
	return splitList(s)
}

func splitList(s string) []string {
	var out []string
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// JoinTags renders a tag list the way the manifest stores it.
func JoinTags(tags []string) string {
	return joinList(tags)
}

func joinList(items []string) string {
	return strings.Join(items, ", ")
}

// Projects returns every section as a project, in file order.
func (f *File) Projects() []Project {
	var out []Project
	index := map[string]int{}
	for _, l := range f.Lines {
		switch l.Kind {
		case Section:
			out = append(out, Project{Name: l.Section})
			index[l.Section] = len(out) - 1
		case Entry:
			i, ok := index[l.Section]
			if !ok {
				continue
			}
			applyLine(&out[i], l)
		}
	}
	return out
}

// Project returns the first project named name.
func (f *File) Project(name string) (Project, bool) {
	for _, p := range f.Projects() {
		if p.Name == name {
			return p, true
		}
	}
	return Project{}, false
}

func applyLine(p *Project, l Line) {
	if l.Kind != Entry {
		return
	}
	switch l.Key {
	case "path":
		p.Path = l.Value
	case "remote":
		p.Remote = l.Value
	case "tags":
		p.Tags = SplitTags(l.Value)
	case "note":
		p.Note = l.Value
	case "local-only-branches":
		p.LocalOnlyBranches = splitList(l.Value)
	}
}

// Add appends a project section with its known fields.
func (f *File) Add(p Project) {
	for len(f.Lines) > 0 && f.Lines[len(f.Lines)-1].Kind == Blank {
		f.Lines = f.Lines[:len(f.Lines)-1]
	}
	f.Lines = append(f.Lines,
		Line{Kind: Blank},
		Line{Kind: Section, Text: "[" + p.Name + "]", Section: p.Name},
	)
	add := func(key, value string) {
		if value == "" {
			return
		}
		f.Lines = append(f.Lines, Line{
			Kind:    Entry,
			Text:    key + " = " + value,
			Key:     key,
			Value:   value,
			Section: p.Name,
		})
	}
	add("path", p.Path)
	add("remote", p.Remote)
	add("tags", JoinTags(p.Tags))
	add("note", p.Note)
	add("local-only-branches", joinList(p.LocalOnlyBranches))
}

// Remove drops every section named name and reports how many were dropped.
func (f *File) Remove(name string) int {
	removed := 0
	out := make([]Line, 0, len(f.Lines))
	for _, l := range f.Lines {
		if l.Kind == Section && l.Section == name {
			removed++
			continue
		}
		if l.Section == name && l.Kind != Section {
			continue
		}
		out = append(out, l)
	}
	f.Lines = collapseBlank(out)
	return removed
}

// RemoveSections calls drop once per section, in file order, and removes the
// sections it returns true for. It reports the removed projects.
func (f *File) RemoveSections(drop func(Project) bool) []Project {
	type block struct {
		lines   []Line
		project Project
	}
	var preamble []Line
	var blocks []block
	for _, l := range f.Lines {
		if l.Kind == Section {
			blocks = append(blocks, block{
				lines:   []Line{l},
				project: Project{Name: l.Section},
			})
			continue
		}
		if len(blocks) == 0 {
			preamble = append(preamble, l)
			continue
		}
		b := &blocks[len(blocks)-1]
		b.lines = append(b.lines, l)
		applyLine(&b.project, l)
	}
	var removed []Project
	out := preamble
	for _, b := range blocks {
		if drop(b.project) {
			removed = append(removed, b.project)
			continue
		}
		out = append(out, b.lines...)
	}
	f.Lines = collapseBlank(out)
	return removed
}

func collapseBlank(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		if l.Kind == Blank && len(out) > 0 && out[len(out)-1].Kind == Blank {
			continue
		}
		out = append(out, l)
	}
	return out
}

// String renders the manifest, mostly for debugging.
func (f *File) String() string {
	var b strings.Builder
	for _, l := range f.Lines {
		fmt.Fprintln(&b, l.Text)
	}
	return b.String()
}
