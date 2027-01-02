// Package render generates PowerShell source without executing it.
package render

import (
	"errors"
	"fmt"
	"strings"

	"github.com/urchin-hat/psbox/internal/parser"
)

// ErrUsage marks command-specific argument errors that the common parser cannot
// detect, such as incompatible options.
var ErrUsage = errors.New("invalid command arguments")

// ErrUnsupported distinguishes missing command conversions from internal failures.
var ErrUnsupported = errors.New("command conversion is not implemented")

// Translation contains the complete operation, including conversion to text.
// Source must consist of trusted templates and quoted user data.
type Translation struct {
	Source    string
	InputMode string // "none" or "text"; decided by the command implementation.
	Caveats   []string
}

// Render is the dispatch point for the command implementations in #12–#20.
// Catalog registration alone never enables a conversion.
func Render(invocation parser.Invocation) (Translation, error) {
	if invocation.Rule.Name == "ls" {
		return renderLs(invocation)
	}
	return Translation{}, fmt.Errorf("%s: %w", invocation.Rule.Name, ErrUnsupported)
}

func renderLs(invocation parser.Invocation) (Translation, error) {
	var force, detailed, human bool
	for _, option := range invocation.Options {
		switch option.Name {
		case "-a":
			force = true
		case "-l":
			detailed = true
		case "-h":
			human = true
		}
	}
	if human && !detailed {
		return Translation{}, fmt.Errorf("ls: -h requires -l: %w", ErrUsage)
	}

	paths := invocation.Operands
	if len(paths) == 0 {
		paths = []string{"."}
	}
	var source strings.Builder
	source.WriteString("$paths = ")
	source.WriteString(StringArray(paths))
	source.WriteString("\nforeach ($path in $paths) {\n")
	if len(paths) > 1 {
		source.WriteString("    [Console]::Out.WriteLine($path + ':')\n")
	}
	source.WriteString("    $items = Microsoft.PowerShell.Management\\Get-ChildItem -LiteralPath $path")
	if force {
		source.WriteString(" -Force")
	}
	source.WriteString(" -ErrorAction Stop\n")
	source.WriteString("    foreach ($item in $items) {\n")
	if !detailed {
		source.WriteString("        [Console]::Out.WriteLine($item.Name)\n")
	} else if human {
		source.WriteString("        function Format-PsboxHumanSize([object] $Entry) {\n")
		source.WriteString("            if ($Entry.PSIsContainer) { return '-' }\n")
		source.WriteString("            $bytes = [long] $Entry.Length\n")
		source.WriteString("            $size = [double] $bytes\n")
		source.WriteString("            $units = [string[]] @('B', 'K', 'M', 'G', 'T')\n")
		source.WriteString("            $unit = 0\n")
		source.WriteString("            while ($size -ge 1024 -and $unit -lt 4) { $size = $size / 1024; $unit++ }\n")
		source.WriteString("            if ($unit -eq 0) { return ('{0}B' -f [long] $size) }\n")
		source.WriteString("            return ('{0:0.#}{1}' -f $size, $units[$unit])\n")
		source.WriteString("        }\n")
		source.WriteString("        $size = Format-PsboxHumanSize $item\n")
		source.WriteString("        [Console]::Out.WriteLine(('{0,-20} {1,-19} {2,8} {3}' -f $item.Mode, $item.LastWriteTime.ToString('yyyy-MM-dd HH:mm'), $size, $item.Name))\n")
	} else {
		source.WriteString("        [Console]::Out.WriteLine(('{0,-20} {1,-19} {2,12} {3}' -f $item.Mode, $item.LastWriteTime.ToString('yyyy-MM-dd HH:mm'), $item.Length, $item.Name))\n")
	}
	source.WriteString("    }\n")
	source.WriteString("}\n")
	return Translation{
		Source:    source.String(),
		InputMode: "none",
		Caveats:   append([]string{}, invocation.Rule.Caveats...),
	}, nil
}

// Literal preserves data in a single-quoted PowerShell string. PowerShell also
// recognizes typographic single quotes as quote characters, even inside ASCII
// quotes, so those must be doubled as well.
func Literal(value string) string {
	var source strings.Builder
	source.WriteByte('\'')
	for _, char := range value {
		source.WriteRune(char)
		switch char {
		case '\'', '\u2018', '\u2019', '\u201a', '\u201b':
			source.WriteRune(char)
		}
	}
	source.WriteByte('\'')
	return source.String()
}

// StringArray keeps empty and single-element arrays as arrays, preserving order.
func StringArray(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = Literal(value)
	}
	return "@(" + strings.Join(quoted, ", ") + ")"
}
