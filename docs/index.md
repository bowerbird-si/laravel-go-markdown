# laravel-go-markdown

Go port of [`graham-campbell/markdown`](https://github.com/GrahamCampbell/Laravel-Markdown): CommonMark rendering with optional Goblade integration for Laravel for Go.

The root `markdown` package converts CommonMark to HTML using [Goldmark](https://github.com/yuin/goldmark) (MIT) with zero framework dependencies, stripping raw HTML and blocking unsafe URL schemes by default. Subpackages add Laravel for Go configuration and compiled `.md` views (`laravelmarkdown`) plus optional [Goblade](https://oss.bowerbird.si/goblade/) directives and `.md.blade.*` compound views (`blademarkdown`).

## Start here

| If you want to… | Read |
| --- | --- |
| Install the module, convert Markdown, and register `laravelmarkdown` | [Getting started](getting-started.md) |
| Configure `MARKDOWN_*` settings, extensions, slugs, and limits | [Configuration](configuration.md) |
| Use `@markdown` blocks, `{{ markdown(...) }}`, and `.md.blade.*` views | [Blade integration](blade.md) |
| Copy tested recipes for documents, custom renderers, and routes | [Cookbook](cookbook.md) |
| Map `graham-campbell/markdown` calls, directives, and config to Go | [Migrating from PHP](migrating-from-php.md) |
| Review safe defaults, URL filtering, resource caps, and confinement | [Security and limits](security.md) |
| Look up sentinel errors and resolve Blade, symlink, or limit failures | [Troubleshooting](troubleshooting.md) |

See the [README](../README.md#differences-from-php) for the summary of every deliberate difference from PHP and [NOTICE](../NOTICE) for third-party licence notices.

Community package, not affiliated with Laravel.
