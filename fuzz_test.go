package markdown

import (
	"errors"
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
		result, err := converters[int(index)%len(converters)].Convert(input)
		switch {
		case err == nil:
			if result.Document().Root().Kind() != NodeDocument || result.Content() != result.String() {
				t.Fatal("invalid conversion result")
			}
		case errors.Is(err, ErrInputTooLarge), errors.Is(err, ErrNestingLimitExceeded):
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
		_ = unsafeLink(decodeEntitiesForURL(scheme))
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
