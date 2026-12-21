# laravel-go-markdown

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-markdown/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-markdown/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-markdown) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-markdown/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2070%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`graham-campbell/markdown`](https://github.com/GrahamCampbell/Laravel-Markdown): CommonMark Markdown rendering with optional Goblade integration for Laravel for Go. Community package, not affiliated with Laravel.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** alpha (`0.1.0`).

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-markdown
```

```go
package markdown_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-markdown"
)

func Example() {
	result, err := markdown.ConvertDefault("# CommonMark\n\nHello, *Markdown*.")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(result)
	// Output:
	// <h1>CommonMark</h1>
	// <p>Hello, <em>Markdown</em>.</p>
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [graham-campbell/markdown](https://github.com/GrahamCampbell/Laravel-Markdown) 16.1.0 (commit `2f951f7cba4f`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 26 | 14 | 12 | 0 | 70 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-markdown/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- Unsafe links are disabled by default (`AllowUnsafeLinks: false`) alongside raw HTML stripping (`HTMLStrip`). Set `AllowUnsafeLinks: true` to allow them.
- With unsafe links disabled, Go also blocks obfuscated schemes obscured by encoded leading spaces or embedded ASCII control characters.
- A finite `MaxDelimitersPerLine` budget rejects over-budget source lines with `ErrDelimiterLimitExceeded` before parsing instead of leaving surplus delimiters literal.
- Custom unordered list markers accept ASCII punctuation (not alphanumeric runes), and disabled emphasis on longer mixed runs (such as `***x***` with `EnableEm: false`) stays literal rather than splitting into `*<strong>x</strong>*`.
- Soft nesting (`MaxNestingLevel`) suppresses block starts including pipe tables and footnote definitions at the configured depth; suppressed `[^id]: ...` lines stay paragraph text instead of being consumed silently.
- Table autocompletion charges header and body deficits before allocating missing cells; padded headers at non-zero budgets and zero-cell pipe rows (`||`) follow Goldmark's table parser rather than PHP's paragraph fallback or empty-cell rendering.
- Anonymous inline footnotes (`^[...]`) keep escaped closing brackets (`\]`) as literal text and balance nested `[...]` brackets; League closes at the first `]`.
- `go.laravel.com` v0.4.0 has no custom-suffix view-engine hook on `view.Render`. Plain `.md` views render through `laravelmarkdown.CommonMarkCompiler` or `blademarkdown.View` instead of `view.Render`.
- In Goblade templates, use `{{ markdown(text) }}` for inline expressions and `@markdown ... @endmarkdown` for blocks. Place `@parent` outside `@markdown ... @endmarkdown` to inherit a parent section.
- Laravel for Go does not execute `.md.php` templates or provide PHP Artisan config publishing and Lumen integration; `.md`, `.md.blade.html`, and `.md.blade.php` views are supported natively.

## Installation and configuration

See the [guide](docs/index.md) for installing, configuring `MARKDOWN_*` environment variables, compiling `.md` views, and wiring the optional Goblade adapter (`blademarkdown`). Raw HTML is stripped (`HTMLStrip`) and unsafe links are blocked (`AllowUnsafeLinks: false`) by default; use a dedicated HTML sanitizer if you enable `HTMLAllow` on untrusted input.

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-markdown` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
57 tests · 70 PHP fixtures · 3 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-markdown`](https://github.com/bowerbird-si/laravel-rust-markdown): the Rust version of this package.
- [`goblade`](https://github.com/bowerbird-si/goblade) ([docs](https://oss.bowerbird.si/goblade/)): render Blade templates and Markdown directives.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [graham-campbell/markdown](https://github.com/GrahamCampbell/Laravel-Markdown) and built on [Goldmark](https://github.com/yuin/goldmark) (MIT). Licence notices are in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
