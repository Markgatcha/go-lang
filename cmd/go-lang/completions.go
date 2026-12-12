package main

import (
	"fmt"
	"strings"
)

// completionsScript returns a shell completion script for the go-lang
// CLI for the given shell ("bash", "zsh", or "fish", case-insensitive).
// It returns an error for any other shell.
//
// The scripts complete flag names, the built-in demo names for -demo,
// the supported shells for -completions, and file paths for -file/-html/-replay.
// Usage (once main wires the -completions flag):
//
//	go run ./cmd/go-lang -completions bash > go-lang.bash
//	go run ./cmd/go-lang -completions zsh > _go-lang
//	go run ./cmd/go-lang -completions fish > go-lang.fish
func completionsScript(shell string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "bash":
		return bashCompletion, nil
	case "zsh":
		return zshCompletion, nil
	case "fish":
		return fishCompletion, nil
	default:
		return "", fmt.Errorf("go-lang: unsupported shell %q (want bash, zsh, or fish)", shell)
	}
}

const bashCompletion = `# bash completion for go-lang
# Print with: go run ./cmd/go-lang -completions bash
_go_lang_complete() {
    local cur prev flags demos shells
    flags="-color --color -completions --completions -delay-ms --delay-ms -demo --demo -file --file -h --help -help -html --html -inspect --inspect -json --json -list --list -live --live -max-lines --max-lines -no-color --no-color -once --once -replay --replay -sse --sse -stdin --stdin -tools --tools -tour --tour -trace --trace -ui --ui -width --width"
    demos="signup dashboard repos live liveboard gallery solar showcase lander"
    shells="bash zsh fish"
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"

    # -flag=value form: complete only the value part.
    if [[ "$cur" == -*"="* ]]; then
        local flagname="${cur%%=*}"
        local value="${cur#*=}"
        case "$flagname" in
            -demo|--demo)
                COMPREPLY=( $(compgen -P "${flagname}=" -W "$demos" -- "$value") )
                ;;
            -completions|--completions)
                COMPREPLY=( $(compgen -P "${flagname}=" -W "$shells" -- "$value") )
                ;;
            -file|--file|-html|--html|-replay|--replay)
                COMPREPLY=( $(compgen -P "${flagname}=" -f -- "$value") )
                ;;
            *)
                COMPREPLY=()
                ;;
        esac
        return 0
    fi

    # Previous word is a flag that takes a value.
    case "$prev" in
        -demo|--demo)
            COMPREPLY=( $(compgen -W "$demos" -- "$cur") )
            return 0
            ;;
        -completions|--completions)
            COMPREPLY=( $(compgen -W "$shells" -- "$cur") )
            return 0
            ;;
        -file|--file|-html|--html|-replay|--replay)
            COMPREPLY=( $(compgen -f -- "$cur") )
            return 0
            ;;
        -width|--width|-delay-ms|--delay-ms|-max-lines|--max-lines|-live|--live|-sse|--sse)
            COMPREPLY=()
            return 0
            ;;
    esac

    if [[ "$cur" == -* ]]; then
        COMPREPLY=( $(compgen -W "$flags" -- "$cur") )
        return 0
    fi

    COMPREPLY=( $(compgen -f -- "$cur") )
    return 0
}
complete -F _go_lang_complete go-lang
`

const zshCompletion = `#compdef go-lang
# zsh completion for go-lang
# Print with: go run ./cmd/go-lang -completions zsh > _go-lang
# (install _go-lang somewhere on $fpath, e.g. a directory in $FPATH)

_go_lang() {
    _arguments \
        '-completions[print shell completion script and exit]:shell:(bash zsh fish)' \
        '--completions[print shell completion script and exit]:shell:(bash zsh fish)' \
        '-demo[built-in demo]:demo:(signup dashboard repos live liveboard gallery solar showcase lander)' \
        '--demo[built-in demo]:demo:(signup dashboard repos live liveboard gallery solar showcase lander)' \
        '-file[OpenUI Lang source file]:file:_files -g "*.lang"' \
        '--file[OpenUI Lang source file]:file:_files -g "*.lang"' \
        '-html[write standalone HTML rendering to path (or - for stdout)]:html:_files' \
        '--html[write standalone HTML rendering to path (or - for stdout)]:html:_files' \
        '-replay[export an offline stream player]:html:_files' \
        '--replay[export an offline stream player]:html:_files' \
        '-width[terminal width in columns (0 = auto: COLUMNS env or 72)]:width:' \
        '--width[terminal width in columns (0 = auto: COLUMNS env or 72)]:width:' \
        '-delay-ms[delay between streamed chunks (animated mode)]:milliseconds:' \
        '--delay-ms[delay between streamed chunks (animated mode)]:milliseconds:' \
        '-max-lines[truncate rendered output to N lines (0 = unlimited)]:lines:' \
        '--max-lines[truncate rendered output to N lines (0 = unlimited)]:lines:' \
        '-live[fetch live JSON from URL for every Query tool in the source (stdlib HTTP, no API key)]:url:' \
        '--live[fetch live JSON from URL for every Query tool in the source (stdlib HTTP, no API key)]:url:' \
        '-sse[stream an OpenUI program from an SSE endpoint URL (gateway-style), rendering as it arrives]:url:' \
        '--sse[stream an OpenUI program from an SSE endpoint URL (gateway-style), rendering as it arrives]:url:' \
        '-stdin[stream-render from stdin]' \
        '--stdin[stream-render from stdin]' \
        '-once[render one static frame (no animation)]' \
        '--once[render one static frame (no animation)]' \
        '-no-color[disable ANSI colors]' \
        '--no-color[disable ANSI colors]' \
        '-color[force color even when NO_COLOR is set or TERM=dumb]' \
        '--color[force color even when NO_COLOR is set or TERM=dumb]' \
        '-inspect[print parse inspection after rendering]' \
        '--inspect[print parse inspection after rendering]' \
        '-list[list built-in demos and example files]' \
        '--list[list built-in demos and example files]' \
        '-tour[cycle focus through interactive elements (accessibility tour)]' \
        '--tour[cycle focus through interactive elements (accessibility tour)]' \
        '-json[print the result as JSON after rendering]' \
        '--json[print the result as JSON after rendering]' \
        '-tools[register built-in live tools (github_repos, open_meteo, xkcd_latest)]' \
        '--tools[register built-in live tools (github_repos, open_meteo, xkcd_latest)]' \
        '-ui[interactive full-screen mode: focus cycling, typing into inputs, button activation, mouse clicks]' \
        '--ui[interactive full-screen mode: focus cycling, typing into inputs, button activation, mouse clicks]' \
        '-trace[write per-chunk parser diagnostics (statements, root, errors+hints) to stderr while streaming]' \
        '--trace[write per-chunk parser diagnostics (statements, root, errors+hints) to stderr while streaming]' \
        '-h[show help]' \
        '--help[show help]' \
        '*:file:_files'
}

_go_lang "$@"
`

const fishCompletion = `# fish completion for go-lang
# Print with: go run ./cmd/go-lang -completions fish > go-lang.fish
# Fish completes the --flag forms below; Go's flag package also accepts
# the single-dash forms: -completions -demo -file -stdin -once -width
# -no-color -color -delay-ms -inspect -list -max-lines -tour -html -json
# -live -tools -sse -ui -trace -replay

complete -c go-lang -s h -l help -f -d 'show help'
complete -c go-lang -l completions -r -f -a 'bash zsh fish' -d 'print shell completion script and exit'
complete -c go-lang -l demo -r -f -a 'signup dashboard repos live liveboard gallery solar showcase lander' -d 'built-in demo'
complete -c go-lang -l file -r -d 'OpenUI Lang source file'
complete -c go-lang -l html -r -d 'write standalone HTML rendering to path (or - for stdout)'
complete -c go-lang -l replay -r -d 'export an offline stream player (or - for stdout)'
complete -c go-lang -l width -r -f -d 'terminal width in columns (0 = auto: COLUMNS env or 72)'
complete -c go-lang -l delay-ms -r -f -d 'delay between streamed chunks (animated mode)'
complete -c go-lang -l max-lines -r -f -d 'truncate rendered output to N lines (0 = unlimited)'
complete -c go-lang -l live -r -f -d 'fetch live JSON from URL for every Query tool in the source (stdlib HTTP, no API key)'
complete -c go-lang -l sse -r -f -d 'stream an OpenUI program from an SSE endpoint URL (gateway-style), rendering as it arrives'
complete -c go-lang -l stdin -d 'stream-render from stdin'
complete -c go-lang -l once -d 'render one static frame (no animation)'
complete -c go-lang -l no-color -d 'disable ANSI colors'
complete -c go-lang -l color -d 'force color even when NO_COLOR is set or TERM=dumb'
complete -c go-lang -l inspect -d 'print parse inspection after rendering'
complete -c go-lang -l list -d 'list built-in demos and example files'
complete -c go-lang -l tour -d 'cycle focus through interactive elements (accessibility tour)'
complete -c go-lang -l json -d 'print the result as JSON after rendering'
complete -c go-lang -l tools -d 'register built-in live tools (github_repos, open_meteo, xkcd_latest)'
complete -c go-lang -l ui -d 'interactive full-screen mode: focus cycling, typing into inputs, button activation, mouse clicks'
complete -c go-lang -l trace -d 'write per-chunk parser diagnostics (statements, root, errors+hints) to stderr while streaming'
`
