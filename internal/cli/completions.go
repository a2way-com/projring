package cli

import (
	"fmt"
	"io"
)

const bashCompletion = `_projring() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local cmd="${COMP_WORDS[1]}"
  local file="${PROJECTSFILE:-$HOME/Projectsfile}"
  local projects
  projects=$(sed -n 's/^\[\(.*\)\]$/\1/p' "$file" 2>/dev/null)
  case "$cmd" in
    remove|status|path|open)
      COMPREPLY=( $(compgen -W "$projects" -- "$cur") ) ;;
    completions)
      COMPREPLY=( $(compgen -W "bash zsh fish" -- "$cur") ) ;;
    add)
      COMPREPLY=( $(compgen -d -- "$cur") ) ;;
    *)
      COMPREPLY=( $(compgen -W "list status add remove discover check clean sync edit path open version completions help" -- "$cur") ) ;;
  esac
}
complete -F _projring projring
`

const zshCompletion = `#compdef projring
_projring() {
  local -a commands projects
  commands=(list status add remove discover check clean sync edit path open version completions help)
  if (( CURRENT == 2 )); then
    _describe 'command' commands
    return
  fi
  case $words[2] in
    remove|status|path|open)
      projects=(${(f)"$(sed -n 's/^\[\(.*\)\]$/\1/p' ${PROJECTSFILE:-$HOME/Projectsfile} 2>/dev/null)"})
      _describe 'project' projects ;;
    completions) compadd -- bash zsh fish ;;
    add)         _files -/ ;;
  esac
}
_projring "$@"
`

const fishCompletion = `complete -c projring -f
complete -c projring -n "not __fish_seen_subcommand_from list status add remove discover check clean sync edit path open version completions help" -a "list status add remove discover check clean sync edit path open version completions help"
complete -c projring -n "__fish_seen_subcommand_from remove status path open" -a "(sed -n 's/^\[\(.*\)\]$/\1/p' $HOME/Projectsfile 2>/dev/null)"
complete -c projring -n "__fish_seen_subcommand_from completions" -a "bash zsh fish"
complete -c projring -n "__fish_seen_subcommand_from add" -a "(__fish_complete_directories)"
`

// completions prints a shell completion script.
func completions(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "projring: completions bash|zsh|fish")
		return 1
	}
	switch args[0] {
	case "bash":
		fmt.Fprint(out, bashCompletion)
	case "zsh":
		fmt.Fprint(out, zshCompletion)
	case "fish":
		fmt.Fprint(out, fishCompletion)
	default:
		fmt.Fprintf(errOut, "projring: unknown shell %q (bash|zsh|fish)\n", args[0])
		return 1
	}
	return 0
}
