package markdown

import "strings"

const phpTrim = " \t\n\r\x00\x0b"

// CommonMarkDirective renders a directive body using PHP's CommonMarkDirective whitespace rules.
type CommonMarkDirective struct {
	converter *Converter
}

// NewCommonMarkDirective shares a converter, or uses NewDefaultConverter when nil.
func NewCommonMarkDirective(converter *Converter) *CommonMarkDirective {
	if converter == nil {
		converter = NewDefaultConverter()
	}
	return &CommonMarkDirective{converter: converter}
}

// Render adjusts directive indentation then returns the converted HTML.
func (d *CommonMarkDirective) Render(markdown string) (string, error) {
	if err := checkInputBytes(markdown, d.converter.env.config.MaxInputBytes); err != nil {
		return "", err
	}
	result, err := d.converter.Convert(AdjustDirectiveIndentation(markdown))
	if err != nil {
		return "", err
	}
	return result.Content(), nil
}

// AdjustDirectiveIndentation removes a common directive indent and normalizes line endings.
// An inconsistent nonblank line preserves the original input, including its line endings.
func AdjustDirectiveIndentation(markdown string) string {
	normalized := normalizeNewlines(markdown)
	indent := normalized[strings.LastIndexByte(normalized, '\n')+1:]
	if indent == "" || strings.Trim(indent, phpTrim) != "" {
		return normalized
	}
	lines := strings.Split(normalized, "\n")
	for i, line := range lines {
		if stripped, ok := strings.CutPrefix(line, indent); ok {
			lines[i] = stripped
		} else if strings.Trim(line, phpTrim) != "" {
			return markdown
		}
	}
	return strings.Join(lines, "\n")
}

func normalizeNewlines(input string) string {
	return strings.ReplaceAll(strings.ReplaceAll(input, "\r\n", "\n"), "\r", "\n")
}
