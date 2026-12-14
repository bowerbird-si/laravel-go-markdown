package markdown

import (
	"encoding/hex"
	"errors"
	"html"
	"strings"
	"testing"
)

func FuzzConvert(f *testing.F) {
	f.Add("# Heading\n\n[x](javascript:alert(1))", uint8(0))
	f.Add("|a|b|\n|-|-|\n||", uint8(1))
	f.Add("^[inline] [^x] <b>x</b>\n\n[^x]: note", uint8(2))
	f.Add(strings.Repeat("> ", 520)+"x", uint8(3))
	f.Add("- [x] yes\n- [ ]\n\n> ~~x~~", uint8(4))
	var converters []*Converter
	for _, mode := range []HTMLInput{HTMLStrip, HTMLEscape, HTMLAllow} {
		cfg := DefaultConfig()
		cfg.HTMLInput, cfg.MaxInputBytes = mode, 32<<10
		env := NewEnvironment(cfg).AddExtension(ExtensionGithubFlavoredMarkdown).
			AddExtension(ExtensionFootnote).AddExtension(ExtensionHeadingPermalink).AddExtension(ExtensionSmartPunct)
		converters = append(converters, configured(f, env))
		cfg.MaxNestingLevel = 2
		cfg.CommonMark.UnorderedListMarkers = []rune{'~', '+'}
		converters = append(converters, configured(f, NewEnvironment(cfg).AddExtension(ExtensionTable)))
	}
	f.Fuzz(func(t *testing.T, input string, index uint8) {
		converter := converters[int(index)%len(converters)]
		result, err := converter.Convert(input)
		switch {
		case err == nil:
			if result.Document().Root().Kind() != NodeDocument || result.Content() != result.String() {
				t.Fatal("invalid conversion result")
			}
			if cfg := converter.env.config; (cfg.HTMLInput == HTMLStrip || cfg.HTMLInput == HTMLEscape) && !cfg.AllowUnsafeLinks {
				scanSafeHTML(t, result.Content())
			}
		case errors.Is(err, ErrInputTooLarge), errors.Is(err, ErrOutputTooLarge), errors.Is(err, ErrNestingLimitExceeded):
		default:
			t.Fatal(err)
		}
	})
}

func FuzzDirectiveAdjust(f *testing.F) {
	f.Add("  foo\rbar\r\n  ")
	f.Add("\x00\x0bfoo\r\x00\x0b")
	f.Add("\n\tone\n\tmore\n\t")
	f.Fuzz(func(t *testing.T, input string) {
		out := AdjustDirectiveIndentation(input)
		if out != input && (len(out) > len(input) || strings.ContainsRune(out, '\r')) {
			t.Fatalf("unexpected adjusted indentation %q", out)
		}
	})
}

func FuzzUnsafeLink(f *testing.F) {
	f.Add("javascript", uint8(9))
	f.Add("vBsCrIpT", uint8(0x7f))
	f.Add("data", uint8(0))
	f.Add("https://example.test/a%zz[b]%2f", uint8(10))
	f.Fuzz(func(t *testing.T, scheme string, control uint8) {
		for _, value := range []string{scheme, decodeEntitiesForURL(scheme)} {
			if !unsafeLink(value) && disallowedNormalizedURL(value) {
				t.Fatalf("unsafe scheme accepted: %q", value)
			}
		}
		if control > 0x20 && control != 0x7f {
			return
		}
		const hex = "0123456789ABCDEF"
		encoded := "%" + string([]byte{hex[control>>4], hex[control&15]})
		for _, dangerous := range []string{"javascript", "vbscript", "file", "data"} {
			obfuscated := dangerous[:1] + encoded + dangerous[1:] + ":text/html,x"
			if !unsafeLink(obfuscated) {
				t.Fatalf("unsafe scheme accepted: %q", obfuscated)
			}
		}
	})
}

// scanSafeHTML checks the renderer's tag and attribute syntax without relying
// on a browser or adding an HTML parser dependency to the root package.
func scanSafeHTML(t *testing.T, output string) {
	t.Helper()
	for {
		_, tag, found := strings.Cut(output, "<")
		if !found {
			return
		}
		tag, closing := strings.CutPrefix(tag, "/")
		i := 0
		for i < len(tag) && (asciiLetter(tag[i]) || i > 0 && tag[i] >= '0' && tag[i] <= '9') {
			i++
		}
		if i == 0 {
			t.Fatalf("malformed tag in rendered HTML: %q", tag)
		}
		name := strings.ToLower(tag[:i])
		tag = tag[i:]
		if closing {
			if !strings.HasPrefix(tag, ">") {
				t.Fatalf("malformed closing tag %q", name)
			}
			output = tag[1:]
			continue
		}
		switch name {
		case "script", "iframe", "svg", "style", "object", "embed", "textarea", "title", "xmp", "noembed", "noframes", "plaintext", "math":
			t.Fatalf("unexpected raw HTML tag %q", name)
		}
		for {
			attr := strings.TrimLeft(tag, " \t\r\n\f")
			if rest, ok := strings.CutPrefix(attr, ">"); ok {
				output = rest
				break
			}
			if rest, ok := strings.CutPrefix(attr, "/>"); ok {
				output = rest
				break
			}
			if len(attr) == len(tag) {
				t.Fatalf("missing attribute separator in %q", name)
			}
			i := 0
			for i < len(attr) && (asciiLetter(attr[i]) || attr[i] == '-' || i > 0 && attr[i] >= '0' && attr[i] <= '9') {
				i++
			}
			if i == 0 || !strings.HasPrefix(attr[i:], `="`) {
				t.Fatalf("malformed attribute in %q", name)
			}
			key := strings.ToLower(attr[:i])
			value, rest, ok := strings.Cut(attr[i+2:], `"`)
			if !ok {
				t.Fatalf("unclosed attribute %q in %q", key, name)
			}
			if strings.HasPrefix(key, "on") {
				t.Fatalf("unexpected event attribute %q in %q", key, name)
			}
			if (key == "href" || key == "src") && unsafeLink(decodeEntitiesForURL(html.UnescapeString(value))) {
				t.Fatalf("unsafe URL in %s attribute: %q", key, value)
			}
			tag = rest
		}
	}
}

func disallowedNormalizedURL(value string) bool {
	var normalized strings.Builder
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b == '%' && i+2 < len(value) {
			var decoded [1]byte
			if _, err := hex.Decode(decoded[:], []byte(value[i+1:i+3])); err == nil {
				b = decoded[0]
				i += 2
			}
		}
		if b <= 0x20 || b == 0x7f {
			continue
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		normalized.WriteByte(b)
	}
	scheme, payload, found := strings.Cut(normalized.String(), ":")
	if !found {
		return false
	}
	switch scheme {
	case "javascript", "vbscript", "file":
		return true
	case "data":
		end := strings.IndexAny(payload, ";,")
		if end >= 0 {
			switch payload[:end] {
			case "image/png", "image/gif", "image/jpeg", "image/webp":
				return false
			}
		}
		return true
	}
	return false
}
