# Changelog

All notable changes to this project will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the kit's
versioning rules: while the version is `0.x`, a minor release may break, a patch release will not.

## [Unreleased]

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0) and `github.com/bowerbird-si/goblade` v0.10.0 (was v0.8.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).
- Updated `github.com/bowerbird-si/goblade` to v0.10.0.

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-markdown v0.2.1
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-markdown@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-markdown v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.1] - 2026-12-22

### Fixed

- Preserve trailing escaped pipes (`\|`) at the end of GFM pipe table cells instead of stripping the pipe as a row delimiter, matching PHP `league/commonmark` (closes #5).

### Changed

- Upgraded the package kit to v0.3.31 and added community support links (`SUPPORT.md` and README badge).

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-markdown v0.1.1
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-markdown@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-markdown v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.1] - 2026-12-16

### Changed

- Reworded unsafe-link notes in `parity.toml`, `README.md`, and `design/threat-model.md` to describe Go behaviour neutrally.

## [0.1.0] - 2026-12-14

### Added

- Framework-free `markdown` core package (`github.com/bowerbird-si/laravel-go-markdown`) built on Goldmark (MIT), passing all 652 CommonMark 0.31.2 spec examples and tested against 70 synced PHP 8.4 fixtures from `graham-campbell/markdown` v16.1.0 (`league/commonmark` 2.10.11).
- Safe HTML defaults: strips raw HTML (`HTMLStrip`) and blocks unsafe URL schemes (`AllowUnsafeLinks: false`), including schemes obfuscated with raw, HTML entity-decoded, or percent-encoded ASCII controls.
- Full `Config`, `Environment`, `Converter`, `RenderedContent`, owned read-only `Document` / `Node` AST snapshot, priority-ordered `NodeRenderer` hooks, `HTMLElement`, thread-safe Unicode `SlugNormalizer`, `CommonMarkDirective` indentation helper, and built-in extensions (`CommonMarkCore`, `Table`, `Strikethrough`, `TaskList`, `Autolink`, `DisallowedRawHTML`, `SmartPunct`, `GithubFlavoredMarkdown`, `Footnote`, `HeadingPermalink`).
- Resource bounds: `MaxInputBytes`, `MaxOutputBytes` (10 MiB default enforced independently during AST expansion and HTML rendering), `MaxParseDepth` (default 256, hard ceiling 512), `MaxNestingLevel`, `MaxDelimitersPerLine`, `Table.MaxAutocompletedCells`, indexed escaped-pipe and named-footnote passes, and custom renderer recursion cap (32).
- `laravelmarkdown` adapter for Laravel for Go (`go.laravel.com` v0.3.0) with `MARKDOWN_*` environment configuration, facade helpers, Go `html/template` `markdown` function, and confined Unix `CommonMarkCompiler` with atomic hash-named HTML caching.
- Optional `blademarkdown` adapter for Goblade (`github.com/bowerbird-si/goblade` v0.8.0) adding `@markdown ... @endmarkdown` blocks, `{{ markdown(text) }}`, and `.md.blade.html` / `.md.blade.php` compound views.
- User documentation suite (`docs/`), threat model (`design/threat-model.md`), and Go fuzz targets (`FuzzConvert`, `FuzzDirectiveAdjust`, `FuzzUnsafeLink`).
