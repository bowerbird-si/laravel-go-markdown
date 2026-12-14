package markdown

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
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
	var inSpace bool
	count := 0
	for _, r := range strings.Trim(cfg.Prefix+text, phpTrim) {
		if cfg.MaxLength > 0 && count >= cfg.MaxLength {
			break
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
			result.WriteRune(unicode.ToLower(r))
			count++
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
