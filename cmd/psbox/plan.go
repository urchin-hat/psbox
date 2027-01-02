package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/urchin-hat/psbox/internal/catalog"
	"github.com/urchin-hat/psbox/internal/config"
	"github.com/urchin-hat/psbox/internal/parser"
	"github.com/urchin-hat/psbox/internal/render"
)

type planError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type planResult struct {
	SchemaVersion int           `json:"schema_version"`
	OK            bool          `json:"ok"`
	Command       *string       `json:"command"`
	Args          []string      `json:"args"`
	PowerShell    *string       `json:"powershell"`
	InputMode     *string       `json:"input_mode"`
	Explain       *bool         `json:"explain"`
	Risk          *catalog.Risk `json:"risk"`
	RequiresOptIn bool          `json:"requires_opt_in"`
	Blocked       bool          `json:"blocked"`
	Caveats       []string      `json:"caveats"`
	Error         *planError    `json:"error"`
	flags         []catalog.Flag
}

func (p *planResult) fail(code string, err error) {
	p.OK = false
	p.Blocked = true
	p.PowerShell = nil
	p.Error = &planError{Code: code, Message: err.Error()}
}

func (p planResult) exitCode() int {
	if p.Error == nil {
		return 0
	}
	switch p.Error.Code {
	case "usage":
		return 2
	case "destructive_blocked":
		return 3
	default:
		return 1
	}
}

// Dependencies are functions so tests can exercise successful conversions before
// #12–#20 provide them, without enabling synthetic commands in the real CLI.
type planDependencies struct {
	catalog   func() (catalog.Catalog, error)
	settings  func() (config.Settings, error)
	translate func(parser.Invocation) (render.Translation, error)
}

func defaultPlanDependencies() planDependencies {
	return planDependencies{
		catalog: catalog.Load,
		settings: func() (config.Settings, error) {
			path, err := config.Path()
			if err != nil {
				return config.Settings{}, err
			}
			file, err := config.Load(path)
			if err != nil {
				return config.Settings{}, err
			}
			return config.Resolve(file, os.Getenv)
		},
		translate: render.Render,
	}
}

func runPlan(args []string, detailed bool, stdout, stderr io.Writer) int {
	return runPlanWith(args, detailed, stdout, stderr, defaultPlanDependencies())
}

func runPlanWith(args []string, detailed bool, stdout, stderr io.Writer, deps planDependencies) int {
	if len(args) == 1 && isHelpFlag(args[0]) {
		text := planHelp
		if detailed {
			text = explainHelp
		}
		return writeOutput(stdout, stderr, text)
	}
	command, targetArgs, jsonMode, err := parsePlanArgs(args, !detailed)
	result := planResult{SchemaVersion: 1, Command: command, Args: targetArgs, Blocked: true, Caveats: []string{}}
	if err != nil {
		result.fail("usage", err)
	} else {
		result = buildPlan(result, deps)
	}
	return writePlan(result, jsonMode, detailed, stdout, stderr)
}

func parsePlanArgs(args []string, allowJSON bool) (*string, []string, bool, error) {
	jsonMode := false
	var optionError error
	for i, arg := range args {
		if arg == "--" {
			if i+1 == len(args) {
				break
			}
			return &args[i+1], append([]string{}, args[i+2:]...), jsonMode, optionError
		}
		if !strings.HasPrefix(arg, "-") {
			return &args[i], append([]string{}, args[i+1:]...), jsonMode, optionError
		}
		if arg == "--json" && allowJSON && !jsonMode {
			jsonMode = true
			continue
		}
		if optionError == nil {
			optionError = fmt.Errorf("unsupported or repeated CLI option %q", arg)
		}
		// Keep scanning the CLI prefix to recognize JSON even after a bad option.
	}
	if optionError == nil {
		optionError = fmt.Errorf("a target command is required")
	}
	return nil, []string{}, jsonMode, optionError
}

func buildPlan(result planResult, deps planDependencies) planResult {
	rules, err := deps.catalog()
	if err != nil {
		result.fail("internal", err)
		return result
	}
	invocation, err := parser.Parse(rules, *result.Command, result.Args)
	if err != nil {
		result.fail("usage", err)
		return result
	}
	result.Risk = &invocation.Rule.Risk
	result.RequiresOptIn = invocation.RequiresOptIn
	result.Caveats = append(result.Caveats, invocation.Rule.Caveats...)
	result.flags = invocation.Rule.Flags
	settings, err := deps.settings()
	if err != nil {
		result.fail("config", err)
		return result
	}
	result.Explain = &settings.Explain.Value
	translation, err := deps.translate(invocation)
	if err != nil {
		code := "internal"
		if errors.Is(err, render.ErrUnsupported) || errors.Is(err, render.ErrUsage) {
			code = "usage"
		}
		result.fail(code, err)
		return result
	}
	if translation.Source == "" || (translation.InputMode != "none" && translation.InputMode != "text") {
		result.fail("internal", fmt.Errorf("invalid command translation"))
		return result
	}
	result.PowerShell = &translation.Source
	result.InputMode = &translation.InputMode
	result.Caveats = append(result.Caveats, translation.Caveats...)
	result.OK = true
	result.Blocked = result.RequiresOptIn && !settings.AllowDestructive.Value
	if result.Blocked {
		result.Error = &planError{Code: "destructive_blocked", Message: "recursive or forced removal requires explicit opt-in (allow-destructive or PSBOX_ALLOW_DESTRUCTIVE=1)"}
	}
	return result
}

func writePlan(result planResult, jsonMode, detailed bool, stdout, stderr io.Writer) int {
	if jsonMode {
		encoder := json.NewEncoder(stdout)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(result); err != nil {
			fmt.Fprintf(stderr, "psbox: io: %v\n", err)
			return 1
		}
	} else {
		if result.PowerShell != nil {
			var text strings.Builder
			fmt.Fprintf(&text, "# -> %s\nRisk: %s\nInput: %s\nBlocked: %t\n", *result.PowerShell, *result.Risk, *result.InputMode, result.Blocked)
			if detailed {
				text.WriteString("Supported options:")
				if len(result.flags) == 0 {
					text.WriteString(" none")
				}
				for _, flag := range result.flags {
					fmt.Fprintf(&text, " %s", flag.Name)
					if flag.Value != "" {
						fmt.Fprintf(&text, " <%s>", flag.Value)
					}
				}
				text.WriteByte('\n')
			}
			for _, caveat := range result.Caveats {
				fmt.Fprintf(&text, "Caveat: %s\n", caveat)
			}
			if code := writeOutput(stdout, stderr, text.String()); code != 0 {
				return code
			}
		}
		if result.Error != nil {
			if _, err := fmt.Fprintf(stderr, "psbox: %s: %s\n", result.Error.Code, result.Error.Message); err != nil {
				return 1
			}
		}
	}
	return result.exitCode()
}
