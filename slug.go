package markdown

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

type slugHistory map[string]int

func (h slugHistory) claim(slug string, reserved []string) string {
	next, used := h[slug]
	if !used && !slices.Contains(reserved, slug) {
		h[slug] = 1
		return slug
	}
	for n := max(1, next); ; n++ {
		candidate := slug + "-" + strconv.Itoa(n)
		if h[candidate] == 0 && !slices.Contains(reserved, candidate) {
			h[slug] = n + 1
			h[candidate] = 1
			return candidate
		}
	}
}

// SlugNormalizer is League's Unicode slug normalizer with concurrency-safe environment history.
type SlugNormalizer struct {
	mu      sync.Mutex
	history slugHistory
}

// NewSlugNormalizer creates an independent League slug history.
func NewSlugNormalizer() *SlugNormalizer { return &SlugNormalizer{} }

// Normalize normalizes text to a slug. For example, "Café & Résumé" becomes "café--résumé".
// Standalone document-scope calls each start a new document.
func (s *SlugNormalizer) Normalize(text string, cfg SlugNormalizerConfig) string {
	return s.inDocument(text, cfg, make(slugHistory))
}

func (s *SlugNormalizer) inDocument(text string, cfg SlugNormalizerConfig, document slugHistory) string {
	var result strings.Builder
	var inSpace, precededByCased bool
	count := 0
	value := strings.Trim(cfg.Prefix+text, phpTrim)
	for i, r := range value {
		if cfg.MaxLength > 0 && count >= cfg.MaxLength {
			break
		}
		lower := unicode.ToLower(r)
		if r == 'Σ' && precededByCased && !followedByCased(value[i+utf8.RuneLen(r):]) {
			lower = 'ς'
		}
		if !caseIgnorable(r) {
			precededByCased = isCased(r)
		}
		if unicode.IsSpace(r) {
			if !inSpace {
				result.WriteByte('-')
				count++
			}
			inSpace = true
			continue
		}
		inSpace = false
		if unicode.In(r, unicode.L, unicode.Nd, unicode.Nl, unicode.M) || r == '-' {
			result.WriteRune(lower)
			count++
			if r == 'İ' && (cfg.MaxLength == 0 || count < cfg.MaxLength) {
				result.WriteRune('\u0307')
				count++
			}
		}
	}
	slug := result.String()
	switch cfg.Unique {
	case SlugUniqueNone:
		return slug
	case SlugUniqueEnvironment:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.history == nil {
			s.history = make(slugHistory)
		}
		return s.history.claim(slug, cfg.Reserved)
	default:
		return document.claim(slug, cfg.Reserved)
	}
}

func isCased(r rune) bool {
	return unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt, unicode.Other_Uppercase, unicode.Other_Lowercase)
}

func caseIgnorable(r rune) bool {
	// Case_Ignorable is these general categories plus the Word_Break
	// classes MidLetter, MidNumLet and Single_Quote.
	switch r {
	case '\'', '.', ':', '\u00b7', '\u0387', '\u055f', '\u05f4', '\u2018', '\u2019',
		'\u2024', '\u2027', '\ufe13', '\ufe52', '\ufe55', '\uff07', '\uff0e', '\uff1a':
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

func followedByCased(value string) bool {
	for _, r := range value {
		if !caseIgnorable(r) {
			return isCased(r)
		}
	}
	return false
}
