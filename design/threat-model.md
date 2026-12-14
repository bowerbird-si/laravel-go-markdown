# Markdown threat model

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

## Plain Markdown views and compiled HTML

- `laravelmarkdown.CommonMarkCompiler` accepts only `.md` sources. It rejects parent traversal before cleaning paths and requires absolute source paths to fall under a configured view root. The root package has no framework dependency, and the Laravel adapter has no Goblade dependency.
- On Unix, the disk adapters open each directory component with `O_DIRECTORY|O_NOFOLLOW` starting at the filesystem root. Each subsequent open or directory creation uses the pinned parent descriptor. This rejects symlinks in view roots, nested source paths, cache paths, and their ancestors. The adapters open source and cache entries with `O_NOFOLLOW|O_NONBLOCK` and check for regular files before reading. This prevents FIFO reads from waiting for a writer. Disk access fails closed on other platforms. The `fs.FS` entry points check the path components and are intended for trusted, stable filesystems such as `embed.FS`. Use the disk entry points for mutable disk trees.
- The compiler validates UTF-8 and reads at most `MaxInputBytes + 1` bytes when a limit is configured. The same read limit applies to cached HTML. HTML that expands beyond that limit is returned directly and omitted from the cache. With a zero limit, reads are unbounded.
- The cache key includes the package version, canonical converter configuration, source path, source content, and mtime. The compiler hashes each field separately before combining it with the others. Custom node renderers, environment-scoped slug uniqueness, and configuration that cannot be encoded as valid UTF-8 bypass the disk cache. Cache misses use an exclusive temporary file created inside the pinned cache directory, close it before atomically renaming it into place, and remove temporary files on failure.
- The application controls the source roots, mount points, and cache directory. It must keep the cache directory writable only by trusted principals, since a regular cache file is treated as trusted HTML. The path checks reject symlinks. Administrators control the provenance of hard links and bind mounts within the configured tree.

## Goblade views and directives

- The application supplies trusted Blade template source. The compound view engine evaluates a `.md.blade.html` or `.md.blade.php` view with the application's Goblade engine, then converts the resulting Markdown. The `.md.blade.php` suffix selects a Goblade template. Plain `.md.php` is rejected. The supplied compound disk loader uses the same no-follow directory walk and a 4 MiB source cap. Other loaders configured for layouts, includes, or components have their own trust boundaries.
- Untrusted strings passed to `{{ markdown(userInput) }}` go directly to the configured Markdown converter and are never evaluated as Blade source. The default converter strips raw HTML and suppresses unsafe links before the helper marks output as trusted HTML. The block directive renders its trusted Blade body first and charges Goblade's work budget for the rendered bytes before converting them.
- Goblade v0.8.0 stores deferred `@parent` offsets outside the block's text. A Markdown block rewrites the text and drops those offsets. Put `@parent` outside the Markdown block to inherit the parent section.
