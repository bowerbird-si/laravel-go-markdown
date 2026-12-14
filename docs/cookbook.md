# Cookbook

Tested recipes for inspecting parsed Markdown documents, enforcing resource caps, registering custom node renderers, compiling `.md` views, and wiring Goblade in Laravel for Go.

Every Go recipe on this page is backed by compiled tests in [`cookbook_test.go`](../cookbook_test.go), [`contracts_test.go`](../contracts_test.go), [`laravelmarkdown/laravelmarkdown_test.go`](../laravelmarkdown/laravelmarkdown_test.go), and [`blademarkdown/blademarkdown_test.go`](../blademarkdown/blademarkdown_test.go).

## Inspect a parsed document without re-parsing {#inspect-document}

**Goal:** Convert CommonMark to HTML and extract heading metadata from the owned read-only AST in one pass.

```go
result, err := markdown.ConvertDefault("# A *heading*\n\nBody")
if err != nil {
	return err
}

blocks := result.Document().Blocks()
heading := blocks[0]
fmt.Println(heading.Kind(), heading.HeadingLevel(), heading.Text())
fmt.Print(result.Content())
// Output:
// Heading 1 A heading
// <h1>A <em>heading</em></h1>
// <p>Body</p>
```

The returned `*markdown.Document` is decoupled from the converter and from caller edits to the slice returned by `Blocks()`.

## Enforce byte, AST depth, and delimiter caps {#resource-limits}

**Goal:** Bound untrusted Markdown input by UTF-8 byte length, hard AST depth, soft block nesting, and per-line delimiters.

```go
cfg := markdown.DefaultConfig()
cfg.MaxInputBytes = 100
cfg.MaxParseDepth = 8
cfg.MaxNestingLevel = 1
cfg.MaxDelimitersPerLine = 6

converter, err := markdown.NewConverter(markdown.NewEnvironment(cfg))
if err != nil {
	return err
}

// Exceeds MaxParseDepth -> markdown.ErrNestingLimitExceeded.
_, err = converter.Convert(strings.Repeat("> ", 20))
// errors.Is(err, markdown.ErrNestingLimitExceeded) == true

// Exceeds MaxInputBytes (51 two-byte UTF-8 runes = 102 bytes) -> markdown.ErrInputTooLarge.
_, err = converter.Convert(strings.Repeat("é", 51))
// errors.Is(err, markdown.ErrInputTooLarge) == true

// Soft nesting flattens the inner quote to literal text.
res, err := converter.Convert("> > x")
// res.Content() == "<blockquote>\n<p>&gt; x</p>\n</blockquote>\n"
```

Keep `MaxParseDepth` finite (the internal hard ceiling is `512`) and pair it with `MaxInputBytes` on public endpoints.

## Register custom priority-ordered node renderers {#custom-renderers}

**Goal:** Override strikethrough to emit `<s>` and add `class="task-list-item"` to task list items without affecting nested ordinary lists.

```go
cfg := markdown.DefaultConfig()
env := markdown.NewEnvironment(cfg).
	AddExtension(markdown.ExtensionStrikethrough).
	AddExtension(markdown.ExtensionTaskList)

env.AddRenderer(markdown.NodeStrikethrough, markdown.NodeRendererFunc(
	func(node *markdown.Node, ctx *markdown.RenderContext) (string, bool, error) {
		body, err := ctx.RenderChildren(node)
		if err != nil {
			return "", false, err
		}
		return markdown.NewHTMLElement("s", body).String(), true, nil
	},
), 10)

env.AddRenderer(markdown.NodeListItem, markdown.NodeRendererFunc(
	func(node *markdown.Node, ctx *markdown.RenderContext) (string, bool, error) {
		if p := node.FirstChild(); p != nil && p.Kind() == markdown.NodeParagraph {
			if m := p.FirstChild(); m != nil && m.Kind() == markdown.NodeTaskListItemMarker {
				html, err := ctx.RenderDefaultWithAttribute(node, "class", "task-list-item")
				return html, true, err
			}
		}
		return "", false, nil
	},
), 10)

converter, err := markdown.NewConverter(env)
if err != nil {
	return err
}
res, err := converter.Convert("~~old~~\n\n- [x] done\n- plain")
```

Returning `"", false, nil` falls through to the next renderer. `RenderDefaultWithAttribute` decorates only the current node.

## Compile and cache plain `.md` views {#compile-md-views}

**Goal:** Compile Markdown files beneath a configured view root into hash-named HTML cache files with automatic mtime and content invalidation.

```go
converter := markdown.NewDefaultConverter()
compiler := laravelmarkdown.NewCommonMarkCompiler(
	converter,
	[]string{"/srv/app/resources/views"},
	"/srv/app/storage/framework/views/markdown",
)

html, err := compiler.Compile("docs/guide.md")
if err != nil {
	return err
}
```

On Unix, the compiler walks every directory component with `O_DIRECTORY|O_NOFOLLOW`, rejects symlinked roots, sources, or cache ancestors, writes cache entries atomically, and bypasses disk caching automatically when custom renderers or environment-scoped slug uniqueness are configured.

## Wire Laravel for Go with Goblade compound views {#laravel-goblade-route}

**Goal:** Share one application-configured Markdown converter across routes, `@markdown` blocks, `{{ markdown(text) }}`, and `.md.blade.html` views.

```go
appOptions := laravel.Options{
	Packages: []laravel.Package{
		laravelmarkdown.New(func(cfg *laravelmarkdown.Config) {
			cfg.MaxInputBytes = 128 * 1024
			cfg.Config.Extensions = append(cfg.Config.Extensions, markdown.ExtensionSmartPunct)
		}),
		blade.Package(
			blade.WithPrependedLoader(blademarkdown.DirLoader(viewsDir)),
			blademarkdown.LaravelOptions(nil),
		),
	},
	Routes: laravel.Routes{
		Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/article", func(r *web.Request) *web.Response {
				return blademarkdown.View(r.Context(), "article.md.blade.html", map[string]any{
					"title": "Bar & Oak",
				})
			})
		},
	},
}
```

Save `article.md.blade.html` inside `viewsDir`:

```blade
# {{ title }}

Welcome to our **guide**.
```

## Next steps

- [Getting started](getting-started.md) — install the module and run the quick start.
- [Configuration](configuration.md) — reference for `markdown.Config` and `MARKDOWN_*` env vars.
- [Migrating from PHP](migrating-from-php.md) — map `graham-campbell/markdown` APIs and differences.
- [Security and limits](security.md) — review trust boundaries and safe defaults.
