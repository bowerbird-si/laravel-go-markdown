# Configuration

Configure Markdown extensions, HTML handling, URL rules, slug normalization, resource caps, and `MARKDOWN_*` environment variables in Go.

## Core settings (`markdown.Config`)

Start from `markdown.DefaultConfig()`, modify the fields you need, and pass the configuration to `markdown.NewEnvironment(cfg)` and `markdown.NewConverter(env)`:

| Field | Default | Purpose |
| --- | --- | --- |
| `Views` | `true` | Enables template helper and Blade view integration when registered in Laravel. |
| `Extensions` | `CommonMarkCore`, `Table` | Built-in syntax and rendering extensions. |
| `HTMLInput` | `markdown.HTMLStrip` | Raw HTML mode: `HTMLStrip`, `HTMLEscape`, or `HTMLAllow`. |
| `AllowUnsafeLinks` | `false` | Blocks `javascript:`, `vbscript:`, `file:`, and non-raster `data:` URLs when `false`. |
| `Renderer` | `\n` separators | `BlockSeparator`, `InnerSeparator`, and `SoftBreak` strings. |
| `CommonMark` | All enabled | `EnableEm`, `EnableStrong`, `UseAsterisk`, `UseUnderscore`, and `UnorderedListMarkers`. |
| `MaxNestingLevel` | `markdown.Unlimited` | Soft block nesting cap; `0` flattens top-level supported blocks into text. |
| `MaxDelimitersPerLine` | `markdown.Unlimited` | Per-line budget of potential delimiter bytes (`*`, `_`, `~`, `'`, `"`). |
| `MaxParseDepth` | `256` (ceiling `512`) | Hard AST depth limit checked before snapshotting and rendering. |
| `MaxInputBytes` | `0` (unlimited) | Byte limit checked before parsing or directive adjustment. |
| `MaxOutputBytes` | `10 MiB` (`DefaultMaxOutputBytes`) | Cumulative expansion and HTML output byte limit (`markdown.Unlimited` disables). |
| `SlugNormalizer` | 255 runes, `Document` | Heading slug normalization (`MaxLength`, `Unique`, `Prefix`, `Reserved`). |
| `HeadingPermalink` | `Before`, `content` prefix | Heading anchor placement, IDs, fragments, class, symbol, and heading range. |
| `Table` | 10,000 missing cells | `MaxAutocompletedCells`, optional wrapper element (`Wrap`), `Class`, and `AlignmentAttributes`. |
| `Footnote` | HR enabled, inline enabled | Footnote container, classes, ID prefixes, and backlink symbol. |
| `DisallowedRawHTML` | 9 GFM tags | Case-insensitive HTML tag names escaped when `HTMLAllow` and `ExtensionDisallowedRawHTML` are active. |

`markdown.NewConverter` validates the configuration and snapshots an immutable copy of settings and renderers so later edits to the caller's `Config` or `Environment` do not mutate a running converter.

## Built-in extensions

Enable extensions via `cfg.Extensions` or `env.AddExtension(ext)`:

| Constant | Config name | What it enables |
| --- | --- | --- |
| `ExtensionCommonMarkCore` | `commonmark_core` | Standard CommonMark 0.31.2 syntax and built-in renderers |
| `ExtensionTable` | `table` | GFM pipe tables with column alignment |
| `ExtensionStrikethrough` | `strikethrough` | Single- and double-tilde strikethrough (`<del>`) |
| `ExtensionTaskList` | `task_list` | GitHub-style task list checkboxes |
| `ExtensionAutolink` | `autolink` | Bare URL and email autolinks |
| `ExtensionDisallowedRawHTML` | `disallowed_raw_html` | Escapes configured raw tags when `HTMLAllow` is set (priority 50) |
| `ExtensionSmartPunct` | `smart_punct` | Curly quotes, en/em dashes, and ellipses |
| `ExtensionGithubFlavoredMarkdown` | `github_flavored_markdown` | Enables `Table`, `Strikethrough`, `TaskList`, `Autolink`, and `DisallowedRawHTML` |
| `ExtensionFootnote` | `footnote` | Named `[^id]` and anonymous inline `^[...]` footnotes |
| `ExtensionHeadingPermalink` | `heading_permalink` | Heading anchors with `SlugNormalizer` IDs |

`markdown.ParseExtension` accepts snake_case names, kebab-case names, and PHP `League\CommonMark\Extension\...` class names.

## Environment variables (`laravelmarkdown`)

`laravelmarkdown.New` reads `MARKDOWN_*` environment variables first, then runs any `func(*laravelmarkdown.Config)` callbacks in order. Malformed environment values fail application startup closed with `markdown.ErrConfig`.

| Variable | Values | Default |
| --- | --- | --- |
| `MARKDOWN_VIEWS` | boolean (`true`, `false`, `1`, `0`) | `true` |
| `MARKDOWN_HTML_INPUT` | `strip`, `escape`, `allow` | `strip` |
| `MARKDOWN_ALLOW_UNSAFE_LINKS` | boolean | `false` |
| `MARKDOWN_MAX_NESTING_LEVEL` | `unlimited` or integer `>= 0` | `unlimited` |
| `MARKDOWN_MAX_DELIMITERS_PER_LINE` | `unlimited` or integer `>= 0` | `unlimited` |
| `MARKDOWN_MAX_PARSE_DEPTH` | integer `> 0` (capped internally at `512`) | `256` |
| `MARKDOWN_MAX_INPUT_BYTES` | integer `>= 0` (`0` = unlimited) | `0` |
| `MARKDOWN_MAX_OUTPUT_BYTES` | `unlimited` or integer `> 0` | `10485760` (10 MiB) |
| `MARKDOWN_EXTENSIONS` | comma-separated extension names | `commonmark_core,table` |
| `MARKDOWN_COMPILED_DIR` | path for compiled `.md` cache files | `<BasePath>/storage/framework/views/markdown` |

## Custom renderers and extensions

Register priority-ordered `markdown.NodeRenderer` hooks on an `*markdown.Environment` (or in `laravelmarkdown.Config.Extensions`):

- Higher numeric priority runs first; ties run in registration order.
- Built-in renderers run at priority `0`; `ExtensionDisallowedRawHTML` runs at priority `50`.
- Return `"", false, nil` to fall through to the next renderer.
- Call `ctx.RenderDefault(node)` or `ctx.RenderDefaultWithAttribute(node, name, value)` to delegate after decorating the current element.
- Re-entrant custom renderer callbacks are capped at depth `32` (`markdown.ErrNestingLimitExceeded`).

## Next steps

- [Blade integration](blade.md) — wire Goblade directives and compound Markdown views.
- [Cookbook](cookbook.md) — copy tested examples for custom renderers, limits, and Laravel routes.
- [Security and limits](security.md) — review safe defaults and resource caps.
