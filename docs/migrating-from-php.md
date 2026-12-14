# Migrating from PHP

Map `graham-campbell/markdown` facade calls, configuration keys, Blade directives, and view engines to `laravel-go-markdown`, and review every deliberate difference.

## Before and after

PHP (`graham-campbell/markdown`):

```php
// Controller or service
$html = Markdown::convert('# Heading')->getContent();

// Blade view
@markdown($summary)
@markdown
    ## Terms
    Read the **whole document**.
@endmarkdown
```

Go (`laravel-go-markdown`):

```go
// Route handler or service
res, err := laravelmarkdown.Convert(r.Context(), "# Heading")
if err != nil {
	return web.Fail(err)
}
html := res.Content()
```

```blade
{{-- Goblade view (.blade.html) --}}
{{ markdown(summary) }}
@markdown
    ## Terms

    Read the **whole document**.
@endmarkdown
```

## API and directive mapping

| PHP (`graham-campbell/markdown`) | Go (`laravel-go-markdown`) |
| --- | --- |
| `Markdown::convert($text)->getContent()` | `laravelmarkdown.Convert(ctx, text)` -> `res.Content()` |
| `$result->getDocument()` | `res.Document()` |
| `config('markdown')` | `MARKDOWN_*` env vars and `laravelmarkdown.New(func(cfg *laravelmarkdown.Config) { ... })` |
| `CommonMarkDirective::render($text)` | `markdown.NewCommonMarkDirective(converter).Render(text)` |
| `@markdown ... @endmarkdown` | `@markdown ... @endmarkdown` via `blademarkdown.Options` / `blademarkdown.LaravelOptions` |
| `@markdown($text)` | `{{ markdown(text) }}` in Goblade (or `{{ markdown .Text }}` in Go `html/template`) |
| `CommonMarkCompiler` | `laravelmarkdown.NewCommonMarkCompiler(converter, roots, compiledDir)` |
| `BladeCommonMarkEngine` | `blademarkdown.NewEngine(bladeEnv, converter, ...)` / `blademarkdown.View(ctx, name, data)` |
| `$environment->addRenderer(..., 10)` | `env.AddRenderer(kind, renderer, 10)` |

## Configuration mapping

| PHP `config/markdown.php` | Go setting and default |
| --- | --- |
| `views` | `Config.Views` (`true`). Setting `false` keeps `From`, `Convert`, `DirectiveFrom`, and `CompilerFrom` bound while disabling template and Blade view helpers. |
| `extensions` | `Config.Extensions` (`ExtensionCommonMarkCore`, `ExtensionTable`). Add GFM, footnotes, smart punctuation, or heading permalinks explicitly. |
| `renderer` | `Config.Renderer` (`\n` for `BlockSeparator`, `InnerSeparator`, and `SoftBreak`). |
| `commonmark` | `Config.CommonMark` (all emphasis markers enabled; `-`, `+`, `*` list markers). |
| `html_input` | `Config.HTMLInput` (`markdown.HTMLStrip` by default; `HTMLEscape` and `HTMLAllow` supported). |
| `allow_unsafe_links` | `Config.AllowUnsafeLinks` (`false` by default in Go; set `true` only on trusted input). |
| `slug_normalizer` | `Config.SlugNormalizer` (255 runes before suffixing, `SlugUniqueDocument`, optional `Prefix` and `Reserved`). |
| `max_nesting_level` | `Config.MaxNestingLevel` (`markdown.Unlimited` soft cap; Go also enforces `MaxParseDepth` default 256 / ceiling 512). |
| `max_delimiters_per_line` | `Config.MaxDelimitersPerLine` (`markdown.Unlimited`; finite budgets return `markdown.ErrDelimiterLimitExceeded` before parsing). |
| `table.max_autocompleted_cells` | `Config.Table.MaxAutocompletedCells` (`10000` per table). |

## Deliberate differences

Every diverged row in [`parity.toml`](../parity.toml) is listed below:

- **Unsafe links disabled by default (`config.allow-unsafe-links`).** `DefaultConfig()` sets `AllowUnsafeLinks: false` alongside `HTMLStrip` so rendered HTML is safe by default. Set `AllowUnsafeLinks: true` only when converting trusted documents that must match PHP's permissive default.
- **Obfuscated URL scheme blocking (`config.obfuscated-unsafe-links`).** When `AllowUnsafeLinks` is `false`, Go also blocks schemes obscured by leading spaces or embedded raw, entity-decoded, or percent-encoded ASCII control characters.
- **Delimiter budget fails fast (`config.max-delimiters-per-line`).** When `MaxDelimitersPerLine` is finite, Go counts potential delimiter bytes (`*`, `_`, `~`, `'`, `"`) per physical line and returns `markdown.ErrDelimiterLimitExceeded` before parsing rather than rendering surplus delimiters as literal text.
- **CommonMark delimiters and custom bullets (`config.commonmark`).** Custom unordered list markers accept ASCII punctuation (not alphanumeric runes), and disabled emphasis on longer mixed runs (such as `***x***` with `EnableEm: false`) stays literal rather than splitting into `*<strong>x</strong>*`.
- **Soft nesting on suppressed footnotes (`config.max-nesting-level`).** Soft nesting suppresses block starts including pipe tables and footnote definitions at the configured depth (including `0`); suppressed `[^id]: ...` lines remain paragraph text instead of being consumed silently.
- **Table autocompletion edge cases (`config.table-autocompletion-budget`).** Header and body deficits are charged before missing cells are allocated; padded headers at non-zero budgets and zero-cell pipe rows (`||`) follow Goldmark's table parser rather than PHP's paragraph fallback or empty-cell rendering.
- **Anonymous inline footnotes (`extensions.inline-footnote`).** `^[...]` supports single-line and multi-line bodies while retaining escaped closing brackets (`\]`) as literal text and balancing nested `[...]` brackets; League closes at the first `]`.
- **Plain `.md` view resolution (`service-provider`).** `go.laravel.com` v0.3.0 does not expose a custom-suffix view-engine hook on `view.Render`. `laravelmarkdown` binds `Converter`, `CommonMarkDirective`, `CommonMarkCompiler`, and the Go `html/template` `markdown` helper, while plain `.md` views render through `laravelmarkdown.CommonMarkCompiler` or `blademarkdown.View`.
- **Inline Blade syntax (`directive.inline`).** Goblade v0.8.0 stores inline and block directives in one namespace keyed by name, so `@markdown` cannot be both block and inline. Use `{{ markdown(expr) }}` for inline expressions and `@markdown ... @endmarkdown` for blocks.
- **Deferred `@parent` (`directive.deferred-parent`).** Goblade v0.8.0 stores deferred `@parent` offsets separately from block text, so rewriting a `@markdown ... @endmarkdown` body drops `@parent`. Place `@parent` outside the Markdown block to inherit the parent section.
- **PHP template views (`views.php-markdown-engine`).** Laravel for Go does not execute `.md.php` files. Convert them to plain `.md` views or `.md.blade.html` / `.md.blade.php` Goblade views.
- **Config publishing and Lumen (`service-provider.publish-lumen`).** Configure the package with `MARKDOWN_*` environment variables and `laravelmarkdown.New(...)` callbacks; there is no Artisan `vendor:publish` command or Lumen hook.

## Next steps

- [Getting started](getting-started.md) — install the module and register `laravelmarkdown`.
- [Blade integration](blade.md) — wire Goblade directives and compound views.
- [Security and limits](security.md) — review safe defaults and filesystem confinement.
- [Troubleshooting](troubleshooting.md) — look up sentinel errors and migration pitfalls.
