package markdown

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/util"
)

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
	rawEscaper  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
)

type attribute struct {
	name, value string
	url         bool
}

type htmlWriter interface {
	io.Writer
	io.StringWriter
	io.ByteWriter
}

// HTMLElement is League's HtmlElement helper. The tag, attribute names and body must be trusted.
type HTMLElement struct {
	tag, body string
	attrs     []attribute
	void      bool
}

// NewHTMLElement wraps a pre-rendered body, for example NewHTMLElement("p", "hello").
func NewHTMLElement(tag, body string) *HTMLElement { return &HTMLElement{tag: tag, body: body} }

// NewVoidHTMLElement creates a self-closing League element, for example NewVoidHTMLElement("hr").
func NewVoidHTMLElement(tag string) *HTMLElement { return &HTMLElement{tag: tag, void: true} }

// SetAttribute stores a value to escape during rendering and preserves attribute insertion order.
func (e *HTMLElement) SetAttribute(name, value string) *HTMLElement {
	return e.setAttribute(name, value, false)
}

func (e *HTMLElement) setAttribute(name, value string, url bool) *HTMLElement {
	for i := range e.attrs {
		if e.attrs[i].name == name {
			e.attrs[i] = attribute{name, value, url}
			return e
		}
	}
	e.attrs = append(e.attrs, attribute{name, value, url})
	return e
}

// Attribute gets a named attribute and reports whether it is present.
func (e *HTMLElement) Attribute(name string) (string, bool) {
	for _, a := range e.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

// String renders the League HTML element with escaped attribute values.
func (e *HTMLElement) String() string {
	var out strings.Builder
	e.writeTo(&out)
	return out.String()
}

func (e *HTMLElement) writeTo(out htmlWriter) {
	e.writeOpening(out)
	if !e.void {
		out.WriteString(e.body)
		out.WriteString("</")
		out.WriteString(e.tag)
		out.WriteByte('>')
	}
}

func (e *HTMLElement) writeOpening(out htmlWriter) {
	out.WriteByte('<')
	out.WriteString(e.tag)
	for _, a := range e.attrs {
		out.WriteByte(' ')
		out.WriteString(a.name)
		out.WriteString(`="`)
		var err error
		if a.url {
			err = writeURLAttribute(out, a.value)
		} else {
			_, err = textEscaper.WriteString(out, a.value)
		}
		if err != nil {
			return
		}
		out.WriteByte('"')
	}
	if e.void {
		out.WriteString(" />")
	} else {
		out.WriteByte('>')
	}
}

func validTag(tag string) bool {
	for i := 0; i < len(tag); i++ {
		b := tag[i]
		if !asciiLetter(b) && (i == 0 || !util.IsNumeric(b) && b != '-' && b != ':') {
			return false
		}
	}
	return tag != ""
}

func asciiLetter(b byte) bool { return b|0x20 >= 'a' && b|0x20 <= 'z' }

func cleanNull(value string) string { return strings.ReplaceAll(value, "\x00", "\ufffd") }

func decodeMarkdown(value string) string { return decodeMarkdownText(value, true, false) }

// URL inspection includes raw numeric controls even where HTML text decoding
// substitutes a replacement character for a NUL entity.
func decodeEntitiesForURL(value string) string { return decodeMarkdownText(value, true, true) }

func decodeMarkdownText(value string, escapes, keepNull bool) string {
	if !strings.ContainsAny(value, "&\\") {
		return value
	}
	var result strings.Builder
	for i := 0; i < len(value); i++ {
		switch {
		case escapes && value[i] == '\\' && i+1 < len(value) && util.IsPunct(value[i+1]):
			i++
			result.WriteByte(value[i])
		case value[i] == '&':
			end := strings.IndexByte(value[i+1:min(i+34, len(value))], ';')
			if end >= 0 {
				end += i + 1
				if entity, ok := decodeEntity(value[i+1:end], keepNull); ok {
					result.WriteString(entity)
					i = end
					continue
				}
			}
			result.WriteByte('&')
		default:
			result.WriteByte(value[i])
		}
	}
	return result.String()
}

func decodeEntity(name string, keepNull bool) (string, bool) {
	if digits, ok := strings.CutPrefix(name, "#"); ok {
		base, limit := 10, 7
		if len(digits) > 0 && (digits[0] == 'x' || digits[0] == 'X') {
			digits, base, limit = digits[1:], 16, 6
		}
		if len(digits) == 0 || len(digits) > limit {
			return "", false
		}
		for i := range len(digits) {
			if base == 10 && !util.IsNumeric(digits[i]) || base == 16 && !util.IsHexDecimal(digits[i]) {
				return "", false
			}
		}
		code, err := strconv.ParseUint(digits, base, 32)
		if err != nil {
			return "", false
		}
		if code == 0 && !keepNull || !utf8.ValidRune(rune(code)) {
			return "\ufffd", true
		}
		return string(rune(code)), true
	}
	entity, ok := util.LookUpHTML5EntityByName(name)
	if !ok {
		return "", false
	}
	return string(entity.Characters), true
}

func writeURLAttribute(out io.StringWriter, value string) error {
	const hex = "0123456789ABCDEF"
	start := 0
	for i := 0; i < len(value); i++ {
		b := value[i]
		percent := b == '%' && i+2 < len(value) && util.IsHexDecimal(value[i+1]) && util.IsHexDecimal(value[i+2])
		if percent || util.IsAlphaNumeric(b) || strings.ContainsRune("-_.~:/?#@!$'()*+,;=", rune(b)) {
			continue
		}
		if _, err := out.WriteString(value[start:i]); err != nil {
			return err
		}
		escaped := "&amp;"
		if b != '&' {
			escaped = string([]byte{'%', hex[b>>4], hex[b&15]})
		}
		if _, err := out.WriteString(escaped); err != nil {
			return err
		}
		start = i + 1
	}
	_, err := out.WriteString(value[start:])
	return err
}

func unsafeLink(value string) bool {
	// Inspect only the prospective scheme. Do not normalize the path, query
	// or permitted data payload.
	var scheme [10]byte
	length := 0
	for i := 0; i < len(value); i++ {
		b := value[i]
		encoded := b == '%' && i+2 < len(value) && util.IsHexDecimal(value[i+1]) && util.IsHexDecimal(value[i+2])
		if encoded {
			b = fromHex(value[i+1])<<4 | fromHex(value[i+2])
			i += 2
		}
		switch {
		case b <= 0x20 || b == 0x7f:
			continue
		case b == ':':
			switch string(scheme[:length]) {
			case "javascript", "vbscript", "file":
				return true
			case "data":
				if encoded {
					return true
				}
				return !rasterData(value[i+1:])
			default:
				return false
			}
		case length == len(scheme) || !asciiLetter(b):
			return false
		default:
			scheme[length] = b | 0x20
			length++
		}
	}
	return false
}

func fromHex(b byte) byte {
	if b <= '9' {
		return b - '0'
	}
	return (b | 0x20) - 'a' + 10
}

func rasterData(value string) bool {
	for _, media := range []string{"image/png", "image/gif", "image/jpeg", "image/webp"} {
		if len(value) > len(media) && strings.EqualFold(value[:len(media)], media) &&
			(value[len(media)] == ';' || value[len(media)] == ',') {
			return true
		}
	}
	return false
}
