# Security and limits

Keep raw HTML stripped and unsafe links disabled on user-authored Markdown, configure input byte limits, and keep view roots and compiled caches under application control.

## Safe HTML defaults

`markdown.DefaultConfig()` strips raw HTML (`HTMLInput: markdown.HTMLStrip`) and disables unsafe links (`AllowUnsafeLinks: false`):

- **`HTMLStrip` (default):** suppresses `HTMLBlock` and `HTMLInline` nodes in the document body, while image `alt` text retains inline markup as escaped, inert attribute text (matching CommonMark and PHP fixtures). `HTMLEscape` escapes `<`, `>`, and `&` while preserving quotes. `HTMLAllow` emits raw HTML verbatim and is intended only for trusted input or HTML passed through a dedicated sanitizer before reaching a browser.
- **`ExtensionDisallowedRawHTML`:** escapes the opening `<` of configured tags (`title`, `textarea`, `style`, `xmp`, `iframe`, `noembed`, `noframes`, `script`, `plaintext`) when `HTMLAllow` is active. It is a GFM compatibility filter, not an HTML sanitizer.
- **`AllowUnsafeLinks: false` (default):** blocks `javascript:`, `vbscript:`, `file:`, and `data:` URLs except `data:image/png`, `data:image/gif`, `data:image/jpeg`, and `data:image/webp` immediately followed by `;` or `,`. Scheme inspection folds ASCII case and strips raw, HTML entity-decoded, and percent-encoded ASCII controls (`<= 0x20` and `0x7f`). Blocked links omit `href` (`<a>text</a>`) and blocked images emit `src=""`.
- **Output context:** rendered output is intended for an HTML body. Do not interpolate it unescaped into `<script>`, `<style>`, HTML attribute values, or Blade template source.

## Resource limits

Set explicit bounds for untrusted Markdown:

- **`MaxInputBytes`:** defaults to `0` (unlimited). Set a byte cap (for example `128 * 1024`) on public endpoints. Oversized input fails with `markdown.ErrInputTooLarge` before parsing, directive adjustment, or full disk reads.
- **`MaxOutputBytes`:** defaults to `markdown.DefaultMaxOutputBytes` (10 MiB; set `markdown.Unlimited` to disable). Enforced independently during owned AST expansion (preventing link-reference memory amplification) and during HTML rendering. Exceeding the budget fails with `markdown.ErrOutputTooLarge`.
- **`MaxParseDepth`:** defaults to `256` with an internal hard ceiling of `512` (even if a higher value is configured). Deeply nested block or inline trees fail with `markdown.ErrNestingLimitExceeded` before rendering. Custom `NodeRenderer` callback re-entry is capped at `32`.
- **`MaxNestingLevel`:** soft formatting limit that flattens supported block starts (including tables and footnote definitions) into text. It is not a memory or CPU cap; pair it with `MaxInputBytes`, `MaxOutputBytes`, and `MaxParseDepth`.
- **`MaxDelimitersPerLine`:** defaults to `markdown.Unlimited`. A finite limit counts `*`, `_`, `~`, `'`, and `"` bytes per physical line before parsing and returns `markdown.ErrDelimiterLimitExceeded` when exceeded.
- **`Table.MaxAutocompletedCells`:** defaults to `10000` missing cells per table, charging both header and body row deficits before allocating cells and dropping rows once the budget is exceeded. Escaped-pipe processing and optional named footnote lookup use indexed passes rather than document-wide quadratic rescans.
- **`SlugUniqueEnvironment`:** remembers every allocated heading slug (including suffixed collisions) for the lifetime of the `Environment`. Use the default `SlugUniqueDocument` scope for long-lived services handling user-authored Markdown.

## Filesystem confinement and Blade boundaries

- **`laravelmarkdown.CommonMarkCompiler`:** accepts only `.md` files beneath configured view roots, rejects `..` traversal, and on Unix walks every directory component with `O_DIRECTORY|O_NOFOLLOW` from the filesystem root. Source and cache files are opened with `O_NOFOLLOW|O_NONBLOCK` and checked to be regular files before reading (preventing symlink escapes and blocking FIFO reads). Disk operations fail closed on non-Unix platforms.
- **Atomic cache files:** cache keys hash the package version, canonical converter config, source path, file content, and mtime separately. Cache writes use exclusive temp files (`O_CREATE|O_EXCL|O_NOFOLLOW`) inside the pinned cache directory before renaming into place. Environments with custom renderers or `SlugUniqueEnvironment` bypass the disk cache automatically.
- **Application ownership:** keep view roots and `CompiledDirectory` writable only by trusted application principals. Cached `.md` files are served as trusted HTML.
- **Blade templates:** `.md.blade.html` and `.md.blade.php` templates are trusted application source. Untrusted user strings passed to `{{ markdown(userInput) }}` go straight to the Markdown converter and are never evaluated as Blade syntax.

Report vulnerabilities privately through the [security policy](../SECURITY.md). See the [threat model](../design/threat-model.md) for detailed trust-boundary notes.

## Next steps

- [Configuration](configuration.md) — configure `MaxInputBytes`, `MaxParseDepth`, and `MARKDOWN_*` variables.
- [Troubleshooting](troubleshooting.md) — look up `ErrInputTooLarge`, `ErrNestingLimitExceeded`, and symlink errors.
