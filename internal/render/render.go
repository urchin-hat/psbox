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
	return Translation{}, fmt.Errorf("%s: %w", invocation.Rule.Name, ErrUnsupported)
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
