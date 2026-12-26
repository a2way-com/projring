# projring

*One Projectsfile for every project: what you have, where it lives, and whether
it is in sync.*

`projring` tracks your projects in a single manifest, `~/Projectsfile` (or
`$PROJECTSFILE`), and computes their live git state. Projects live under
`~/Projects` (or `$PROJECTS_DIR`) unless an entry says otherwise.

Each entry records a path, the git remote, tags, a note and optionally local-only
branches. Status is derived, not stored, and covers every local branch except
those listed in `local-only-branches`:

| State | Meaning |
|---|---|
| `In sync` | every checked branch matches its remote-tracking branch |
| `Not in sync` | some checked branch is ahead, behind, gone, or has no upstream |
| `WIP` | there is uncommitted work (tracked or untracked) |
| `Missing` | the project directory is gone |
| `No git` | the directory is not a git repository |

`WIP` wins over `Not in sync`: uncommitted work is the more urgent fact.

## Install

First install [`relget`](https://github.com/a2way-com/relget) (its README has
the bootstrap line), then:

```bash
relget install github.com/a2way-com/projring
```

To build from source: `go build -o projring .`

Shell completions:

```bash
projring completions bash > ~/.local/share/bash-completion/completions/projring
projring completions zsh  > ~/.zsh/completions/_projring
projring completions fish > ~/.config/fish/completions/projring.fish
```

## Commands

| Command | Description |
|---|---|
| `projring list [--json]` | Show the manifest |
| `projring status [project...] [--json] [--fetch] [-v]` | Live git state of each project |
| `projring add PATH [--name N] [--tags a,b] [--note S] [--remote URL]` | Track a project, inferring the remote |
| `projring remove project...` | Forget projects |
| `projring discover [--dir DIR] [--dry-run]` | Add directories found under the root |
| `projring check [--json]` | List entries whose path is gone (exit 1 if any) |
| `projring clean [--save]` | Drop duplicates and missing entries |
| `projring sync` | `discover` + `clean --save` |
| `projring edit` | Open the manifest in `$VISUAL`/`$EDITOR` |
| `projring path project` | Print a project's directory |
| `projring open project` | Open a project's directory |
| `projring version` | Print the version |
| `projring completions bash\|zsh\|fish` | Print a completion script |

`status --fetch` fetches from the remotes first, so ahead/behind counts are
current instead of what the last fetch left behind.

## Manifest format

```ini
[projring]
path = ~/Projects/projring
remote = git@github.com:a2way-com/projring.git
tags = go, cli
note = One Projectsfile for every project
local-only-branches = dev

[hermes]
path = ~/Projects/Hermes
tags = agent, go
```

- `[name]`: one section per project, named after it; the name is the key.
- `path`: where the project lives; defaults to `~/Projects/<name>`.
- `remote`, `tags`, `note`, `local-only-branches`: optional rich fields.
  `local-only-branches` is a comma-separated list of local branch names that
  `status` ignores when checking sync, such as unpublished `dev` branches.
- `#` starts a comment; inline comments after a value are ignored.

## Environment

- `PROJECTSFILE` — manifest path, default `~/Projectsfile`.
- `PROJECTS_DIR` — default project root, default `~/Projects`.

## Typical run

```bash
projring discover   # take stock of everything under ~/Projects
projring status     # what is dirty or out of sync
projring check      # entries whose path no longer exists
```

## License

MIT.
