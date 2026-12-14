package markdown

import "errors"

var (
	// ErrInputTooLarge indicates that Markdown exceeded the configured byte limit.
	ErrInputTooLarge = errors.New("markdown: input exceeds the byte limit")
	// ErrOutputTooLarge indicates that AST expansion or rendered HTML exceeded the configured byte limit.
	ErrOutputTooLarge = errors.New("markdown: output exceeds the byte limit")
	// ErrDelimiterLimitExceeded indicates that a source line exceeded its delimiter budget.
	ErrDelimiterLimitExceeded = errors.New("markdown: line exceeds the delimiter limit")
	// ErrNestingLimitExceeded indicates that parser or renderer nesting exceeded its limit.
	ErrNestingLimitExceeded = errors.New("markdown: exceeds the hard nesting limit")
	// ErrRender classifies errors from the League-style renderer chain.
	ErrRender = errors.New("markdown: rendering failed")
	// ErrConfig classifies invalid Markdown configuration.
	ErrConfig = errors.New("markdown: configuration failed")
	// ErrViewNotFound classifies a missing Markdown view.
	ErrViewNotFound = errors.New("markdown: view not found")
)

// Error classifies conversion and configuration failures while retaining their causes.
// For example, errors.Is(err, ErrRender) detects a renderer failure.
type Error struct {
	// Kind is the category of the failure.
	Kind error
	// Cause is the underlying failure, when available.
	Cause error
}

// Error describes the category and its cause.
func (e *Error) Error() string {
	if e.Cause == nil {
		return e.Kind.Error()
	}
	return e.Kind.Error() + ": " + e.Cause.Error()
}

// Unwrap exposes the category and underlying cause to errors.Is and errors.As.
func (e *Error) Unwrap() []error {
	if e.Cause == nil {
		return []error{e.Kind}
	}
	return []error{e.Kind, e.Cause}
}
