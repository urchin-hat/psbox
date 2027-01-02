package main

const rootHelp = `psbox - Explainable Bash-to-PowerShell commands

Usage:
  psbox <command>
  psbox [--help | -h]

Commands:
  help [command]  Show help for psbox or a command
  ls              List directory contents
  plan            Preview a PowerShell translation (text or JSON)
  explain         Explain a translation and its supported options
  config          Manage user settings
  version         Print the psbox version

Examples:
  psbox version
  psbox help version

Development status:
  ls is implemented. Other Bash command translations are not implemented yet.
`

const helpHelp = `Usage: psbox help [command]

Show help for psbox or an implemented command.
Use --help or -h after a command to show that command's help.
`

const versionHelp = `Usage: psbox version

Print the psbox version.
`

func helpFor(command string) (string, bool) {
	switch command {
	case "ls":
		return lsHelp, true
	case "help":
		return helpHelp, true
	case "plan":
		return planHelp, true
	case "explain":
		return explainHelp, true
	case "config":
		return configHelp, true
	case "version":
		return versionHelp, true
	default:
		return "", false
	}
}

func isHelpFlag(arg string) bool {
	return arg == "--help" || arg == "-h"
}

const configHelp = `Usage: psbox config list
       psbox config set <explain|allow-destructive> <true|false>

List effective values, their sources, and the configuration path.
Set a saved value even when an environment variable overrides it.
Environment: PSBOX_EXPLAIN and PSBOX_ALLOW_DESTRUCTIVE (0 or 1).
Defaults: explain=true, allow-destructive=false.
`

const planHelp = `Usage: psbox plan [--json] [--] <command> [args...]

Preview a PowerShell translation without executing it.
--json emits one schema_version 1 JSON object, including errors.
Options after <command> belong to the target command.
ls supports -a, -l, -la, and -lh. Other command conversions remain unimplemented.
`

const explainHelp = `Usage: psbox explain [--] <command> [args...]

Explain the same plan, supported options, caveats, and guard decisions.
Never execute the target command. PSBOX_EXPLAIN=0 does not hide this output.
ls supports -a, -l, -la, and -lh. Other command conversions remain unimplemented.
`

const lsHelp = `Usage: psbox ls [options] [path...]

List directory contents using stable PowerShell 7.6 or later, but below 8.0.
-a includes dotfiles, . and ..; -l shows details; -h with -l uses human-readable sizes.
Colors are enabled automatically for terminal output. GNU ls options beyond -a, -l, and -h are unsupported.
Use --help or 'psbox help ls' for this help.
`
