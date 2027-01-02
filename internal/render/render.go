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

const lsOutputHelpers = `$colorOutput = -not [Console]::IsOutputRedirected -and $env:TERM -ne 'dumb' -and [string]::IsNullOrEmpty($env:NO_COLOR)
$useColumns = -not [Console]::IsOutputRedirected
$terminalWidth = if ($useColumns) { [Console]::WindowWidth } else { 0 }
function Format-PsboxName([object] $Entry) {
    if (-not $colorOutput) { return $Entry.Name }
    $color = if ($Entry.LinkType) { '36' } elseif ($Entry.PSIsContainer) { '34' } elseif ($Entry.Mode -match 'x' -or $Entry.Extension -in @('.exe', '.com', '.bat', '.cmd')) { '32' } else { '' }
    if (-not $color) { return $Entry.Name }
    return ('{0}[{1}m{2}{0}[0m' -f [char]27, $color, $Entry.Name)
}
function Write-PsboxListing([object[]] $Entries, [bool] $Columns, [int] $Width) {
    if (-not $Columns -or $Entries.Count -le 1 -or $Width -lt 1) {
        foreach ($entry in $Entries) {
            [Console]::Out.WriteLine((Format-PsboxName $entry))
        }
        return
    }

    $columnCount = $Entries.Count
    $columnWidths = @()
    while ($columnCount -gt 1) {
        $rows = [int] [Math]::Ceiling($Entries.Count / [double] $columnCount)
        $candidateWidths = [int[]]::new($columnCount)
        for ($column = 0; $column -lt $columnCount; $column++) {
            for ($row = 0; $row -lt $rows; $row++) {
                $index = $column * $rows + $row
                if ($index -lt $Entries.Count) {
                    $candidateWidths[$column] = [Math]::Max($candidateWidths[$column], ([string] $Entries[$index].Name).Length)
                }
            }
        }
        $requiredWidth = 2 * ($columnCount - 1)
        foreach ($columnWidth in $candidateWidths) {
            $requiredWidth += $columnWidth
        }
        if ($requiredWidth -le $Width) {
            $columnWidths = $candidateWidths
            break
        }
        $columnCount--
    }

    if ($columnCount -eq 1) {
        $rows = $Entries.Count
        $columnWidths = @((($Entries | ForEach-Object { ([string] $_.Name).Length } | Measure-Object -Maximum).Maximum))
    }
    for ($row = 0; $row -lt $rows; $row++) {
        for ($column = 0; $column -lt $columnCount; $column++) {
            $index = $column * $rows + $row
            if ($index -ge $Entries.Count) {
                continue
            }
            $entry = $Entries[$index]
            [Console]::Out.Write((Format-PsboxName $entry))
            if ($index + $rows -lt $Entries.Count) {
                $padding = $columnWidths[$column] - ([string] $entry.Name).Length + 2
                [Console]::Out.Write(' ' * $padding)
            }
        }
        [Console]::Out.WriteLine()
    }
}
`

func renderLs(invocation parser.Invocation) (Translation, error) {
	var showAll, detailed, human bool
	for _, option := range invocation.Options {
		switch option.Name {
		case "-a":
			showAll = true
		case "-l":
			detailed = true
		case "-h":
			human = true
		}
	}
	paths := invocation.Operands
	if len(paths) == 0 {
		paths = []string{"."}
	}
	var source strings.Builder
	source.WriteString(lsOutputHelpers)
	source.WriteString("$paths = ")
	source.WriteString(StringArray(paths))
	source.WriteString("\nforeach ($path in $paths) {\n")
	source.WriteString("    $isDirectory = Microsoft.PowerShell.Management\\Test-Path -LiteralPath $path -PathType Container\n")
	source.WriteString("    if ($isDirectory) {\n")
	if len(paths) > 1 {
		source.WriteString("        [Console]::Out.WriteLine($path + ':')\n")
	}
	source.WriteString("        $items = @(Microsoft.PowerShell.Management\\Get-ChildItem -LiteralPath $path -Force -ErrorAction Stop)\n")
	if showAll {
		source.WriteString("        $directory = Microsoft.PowerShell.Management\\Get-Item -LiteralPath $path -ErrorAction Stop\n")
		source.WriteString("        $parent = if ($directory.Parent) { Microsoft.PowerShell.Management\\Get-Item -LiteralPath $directory.Parent.FullName -ErrorAction Stop } else { $directory }\n")
		source.WriteString("        $dotItems = @(\n")
		source.WriteString("            [pscustomobject]@{ Name = '.'; PSIsContainer = $true; Mode = $directory.Mode; LastWriteTime = $directory.LastWriteTime; Length = 0; LinkType = $directory.LinkType; Extension = '' }\n")
		source.WriteString("            [pscustomobject]@{ Name = '..'; PSIsContainer = $true; Mode = $parent.Mode; LastWriteTime = $parent.LastWriteTime; Length = 0; LinkType = $parent.LinkType; Extension = '' }\n")
		source.WriteString("        )\n")
		source.WriteString("        $items = @($dotItems) + @($items)\n")
	}
	if !showAll {
		source.WriteString("        $items = @($items | Where-Object { -not $_.Name.StartsWith('.') })\n")
	}
	source.WriteString("        $items = @($items | Microsoft.PowerShell.Utility\\Sort-Object -Property Name -CaseSensitive)\n")
	source.WriteString("    } else {\n")
	source.WriteString("        $items = @(Microsoft.PowerShell.Management\\Get-Item -LiteralPath $path -ErrorAction Stop)\n")
	source.WriteString("    }\n")
	if !detailed {
		source.WriteString("    Write-PsboxListing -Entries $items -Columns $useColumns -Width $terminalWidth\n")
	} else {
		source.WriteString("    foreach ($item in $items) {\n")
		source.WriteString("        $displayName = Format-PsboxName $item\n")
		if human {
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
			source.WriteString("        [Console]::Out.WriteLine(('{0,-20} {1,-19} {2,8} {3}' -f $item.Mode, $item.LastWriteTime.ToString('yyyy-MM-dd HH:mm'), $size, $displayName))\n")
		} else {
			source.WriteString("        [Console]::Out.WriteLine(('{0,-20} {1,-19} {2,12} {3}' -f $item.Mode, $item.LastWriteTime.ToString('yyyy-MM-dd HH:mm'), $item.Length, $displayName))\n")
		}
		source.WriteString("    }\n")
	}
	source.WriteString("}\n")
	return Translation{
		Source:    source.String(),
		InputMode: "none",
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
