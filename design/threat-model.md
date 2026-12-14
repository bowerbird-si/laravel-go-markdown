# Markdown core threat model

The root package converts Markdown strings to HTML using Goldmark. It does not evaluate templates, access the filesystem or fetch URLs. The security boundary covers Markdown supplied to the converter and to the directive indentation helper. Configuration and renderer callbacks belong to the application and are trusted.

## HTML and URLs

- The default `HTMLStrip` mode suppresses raw block and inline HTML. Stripped blocks still occupy their position in the stream of block separators to match League. `HTMLEscape` shows raw markup as text by escaping ampersands and angle brackets. The renderer escapes text and quotes in generated attributes, including image alt text.
- The default `AllowUnsafeLinks: false` blocks `javascript:`, `vbscript:`, `file:`, and non-raster `data:` URLs. The check folds ASCII case and ignores ASCII controls through space and DEL in the scheme, including entity-decoded and percent-encoded controls. The data URL exception requires `image/png`, `image/gif`, `image/jpeg`, or `image/webp` followed immediately by a semicolon or comma. Blocked links omit `href` and blocked images have an empty `src`.
- `HTMLAllow` and `AllowUnsafeLinks: true` explicitly relax their respective controls. The GFM raw tag filter can escape configured tags in `HTMLAllow` mode. It leaves attributes and other tags untouched, so applications that accept raw HTML from untrusted authors need a separate sanitizer.
- HTML is intended for an HTML body. Hosts embedding output into a script, attribute, CSS, or a template source must apply the escaping appropriate to that context. Allowed links and images may navigate or make browser requests to third parties.

## Resource limits

- `MaxInputBytes` rejects oversized input before Markdown parsing or directive indentation adjustment. `MaxDelimitersPerLine` can cap potential emphasis, strikethrough, and quote delimiters in a physical line. Both budgets default to unlimited. A service that accepts untrusted input can set these limits and bound request concurrency.
- Parser block callbacks reject excessive depth before Goldmark walks the block tree. The effective hard depth is the lower of `MaxParseDepth` and 512. The owned AST and built-in HTML renderer use iterative traversal. The table extension's recursive pass runs only after a depth check. Synchronous renderer callback re-entry is capped at 32 calls.
- Table rows are checked against the missing-cell budget before Goldmark fills them. The budget limits synthesized cells, with explicit cells and table width still depending on input size. The limits do not guarantee a fixed CPU or memory cost for arbitrary input. Environment-scoped slug uniqueness retains allocated slugs for the lifetime of the environment. Custom callbacks can allocate, block or emit arbitrary HTML.

## PHP parity and parser behavior

- `unsafe-default` blocks the URL under Go defaults. Explicitly enabling unsafe links reproduces the PHP fixture. `unsafe-entity` and `unsafe-controls` reject the obfuscated schemes accepted by the PHP fixtures.
- `delimiter-budget-exceeded` reports a typed error before parsing. The PHP fixture partially interprets delimiters after encountering the budget.
- Goldmark's block grammar determines continuation, indentation, and precedence. The soft nesting limit suppresses new block openings when possible, and Goldmark handles the remaining text using its normal continuation rules. Additional list markers are supported for ASCII punctuation. Unicode list markers and a disabled emphasis mode's more complex mixed delimiter runs are outside the verified PHP fixture coverage.
- Named footnotes use Goldmark's definition and reference parser. Go supplies the League-style container, IDs, and backlinks. The inline note parser consumes a balanced single-line body and preserves its formatting markers as literal text, as in the synchronized PHP fixture.

## Future view and compiler boundary

A view adapter would add trusted template execution and file I/O. It must keep untrusted Markdown out of Blade source evaluation, preserve deferred layout placeholders through directive handling, and confine source and cache paths to the configured roots. A compiler should reject symlink escapes, publish cache files atomically, and account for renderer configuration and slug scope when caching HTML. These controls belong to the adapter because the core accepts strings and returns HTML.
