# Troubleshooting

Look up every `markdown` sentinel error and resolve common failures with Goblade directives, compound views, symlinks, environment variables, and resource limits.

## Error reference

Conversion, configuration, and view compilation return `*markdown.Error` wrapping one of these sentinel errors for `errors.Is`:

| Sentinel | Message prefix | Cause | Fix |
| --- | --- | --- | --- |
| `markdown.ErrInputTooLarge` | `markdown: input exceeds the byte limit` | UTF-8 input or disk file length exceeded `MaxInputBytes`. | Reject oversized payloads upstream or raise `MaxInputBytes`. |
| `markdown.ErrOutputTooLarge` | `markdown: output exceeds the byte limit` | Cumulative AST expansion or rendered HTML exceeded `MaxOutputBytes` (default 10 MiB). | Reduce reference amplification, raise `MaxOutputBytes`, or set `markdown.Unlimited` for trusted large documents. |
| `markdown.ErrDelimiterLimitExceeded` | `markdown: line exceeds the delimiter limit` | A physical source line exceeded `MaxDelimitersPerLine` potential delimiter bytes (`*`, `_`, `~`, `'`, `"`). | Raise `MaxDelimitersPerLine`, leave it `markdown.Unlimited`, or reject adversarial input. |
| `markdown.ErrNestingLimitExceeded` | `markdown: exceeds the hard nesting limit` | AST depth exceeded `min(MaxParseDepth, 512)`, or custom `NodeRenderer` callbacks nested past 32 levels. | Reject deeply nested input, tune `MaxParseDepth`, or flatten custom renderer recursion. |
| `markdown.ErrRender` | `markdown: rendering failed` | Missing `ExtensionCommonMarkCore`, invalid `Table.Wrap.Tag`, or custom renderer failure. | Include `ExtensionCommonMarkCore` and inspect the wrapped cause. |
| `markdown.ErrConfig` | `markdown: configuration failed` | Invalid `Config`, malformed `MARKDOWN_*` env variable, unregistered `laravelmarkdown` package, or Blade calls when `Views` is `false`. | Fix the invalid setting, register `laravelmarkdown.New()`, or enable `Views`. |
| `markdown.ErrViewNotFound` | `markdown: view not found` | Missing view, unsupported suffix (such as `.md.php`), `..` traversal, or symlinked view root/file. | Verify the view path, suffix (`.md`, `.md.blade.html`, `.md.blade.php`), and remove symlinks. |

## `@markdown(summary)` fails to parse in Goblade

**Symptom:** Calling `@markdown(summary)` inline in a `.blade.html` template produces a Blade syntax or compile error.

**Cause:** Goblade v0.8.0 registers directives in a single namespace keyed by name, so `@markdown` cannot be registered as both a block directive and an inline directive.

**Fix:** Use `{{ markdown(summary) }}` for inline Markdown strings and `@markdown ... @endmarkdown` for multi-line blocks.

## `@parent` inside `@markdown ... @endmarkdown` produces no parent content

**Symptom:** Extending a Blade section with `@markdown @parent @endmarkdown` omits the parent section's content.

**Cause:** Goblade v0.8.0 stores deferred `@parent` offsets separately from a block directive's rendered text, so rewriting the block body drops the deferred placeholder.

**Fix:** Place `@parent` outside `@markdown ... @endmarkdown`:

```blade
@section('body')
    @parent
    @markdown
        Additional **child** notes.
    @endmarkdown
@endsection
```

## Application startup fails with `markdown: configuration failed`

**Symptom:** `laravel.New` returns an error mentioning `MARKDOWN_*` variables or invalid configuration.

**Cause:** `laravelmarkdown.New()` validates every `MARKDOWN_*` environment variable strictly and fails closed on typos or out-of-range numbers (for example `MARKDOWN_HTML_INPUT=raw` or `MARKDOWN_MAX_PARSE_DEPTH=0`).

**Fix:** Check the allowed values in [Configuration](configuration.md#environment-variables-laravelmarkdown).

## `ErrViewNotFound` or symlink errors when compiling `.md` views

**Symptom:** A `.md` file exists on disk, yet `CommonMarkCompiler.Compile` or `blademarkdown.DirLoader` fails.

**Cause:** On Unix, disk loaders and `CommonMarkCompiler` walk every directory component with `O_DIRECTORY|O_NOFOLLOW` and open files with `O_NOFOLLOW|O_NONBLOCK`. Symlinks in view roots, source files, cache directories, or cache ancestors are rejected. On non-Unix platforms, disk operations fail closed.

**Fix:** Store views and `CompiledDirectory` inside regular directories without symlinks, or use `CompileFS` / `blademarkdown.FSLoader` with an embedded `fs.FS` (`embed.FS`).

## `.md.php` views return `markdown.ErrViewNotFound`

**Symptom:** Migrated PHP views ending in `.md.php` fail to render.

**Cause:** Laravel for Go does not execute PHP template files.

**Fix:** Rename static Markdown files to `.md` or convert template-backed files to `.md.blade.html` or `.md.blade.php` using Goblade syntax.

## Memory grows with `SlugUniqueEnvironment`

**Symptom:** Process memory increases over time when `ExtensionHeadingPermalink` is enabled with `SlugUniqueEnvironment`.

**Cause:** Environment-scoped slug uniqueness retains every allocated slug for the lifetime of the `Environment`.

**Fix:** Keep the default `SlugUniqueDocument` scope for long-running web services.

## Next steps

- [Getting started](getting-started.md) — install the module and register `laravelmarkdown`.
- [Blade integration](blade.md) — set up Goblade directives and compound views.
- [Security and limits](security.md) — review safe defaults, URL rules, and resource bounds.
