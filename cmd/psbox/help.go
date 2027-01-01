package main

const rootHelp = `psbox - Explainable Bash-to-PowerShell commands

Usage:
  psbox <command>
  psbox [--help | -h]

Commands:
  help [command]  Show help for psbox or a command
  version         Print the psbox version

Examples:
  psbox version
  psbox help version

Development status:
  Bash command translation and the PowerShell module are not implemented yet.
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
	case "help":
		return helpHelp, true
	case "version":
		return versionHelp, true
	default:
		return "", false
	}
}

func isHelpFlag(arg string) bool {
	return arg == "--help" || arg == "-h"
}
