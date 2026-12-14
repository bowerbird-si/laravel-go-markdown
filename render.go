package markdown

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// NodeRenderer is League's node renderer interface. Return handled=false to defer to the next renderer.
type NodeRenderer interface {
	// Render returns HTML, or defers to the next League renderer with handled=false.
	Render(node *Node, ctx *RenderContext) (html string, handled bool, err error)
}

// NodeRendererFunc adapts a function to League's NodeRenderer interface.
type NodeRendererFunc func(node *Node, ctx *RenderContext) (string, bool, error)

// Render calls f to implement the League renderer interface.
func (f NodeRendererFunc) Render(node *Node, ctx *RenderContext) (string, bool, error) {
	return f(node, ctx)
}

// RenderContext gives a League-style callback access to child rendering and the remaining priority chain.
// Use it only during the Render call.
type RenderContext struct {
	state *renderState
	node  *Node
	next  int
	attrs map[string]string
}

// Environment returns a copy of the active League environment.
func (c *RenderContext) Environment() *Environment { return c.state.env.Clone() }

// RenderChildren renders the children in document order with League block separators.
func (c *RenderContext) RenderChildren(node *Node) (string, error) {
	var out strings.Builder
	for i, child := range node.children {
		if i != 0 && child.block {
			out.WriteString(c.state.env.config.Renderer.BlockSeparator)
		}
		if err := c.state.write(&out, child, 0, child.attrs); err != nil {
			return "", err
		}
	}
	return out.String(), nil
}

// RenderDefault delegates the current node to the remaining League renderers.
func (c *RenderContext) RenderDefault(node *Node) (string, error) {
	start, attrs := 0, node.attrs
	if node == c.node {
		start, attrs = c.next, c.attrs
	}
	var out strings.Builder
	err := c.state.write(&out, node, start, attrs)
	return out.String(), err
}

// RenderDefaultWithAttribute sets an attribute on the current node before delegating.
// For example, a list-item renderer can decorate one task item with class="task-list-item".
func (c *RenderContext) RenderDefaultWithAttribute(node *Node, name, value string) (string, error) {
	if node != c.node {
		return "", &Error{Kind: ErrRender, Cause: fmt.Errorf("cannot decorate another renderer's node")}
	}
	attrs := maps.Clone(c.attrs)
	if attrs == nil {
		attrs = make(map[string]string)
	}
	attrs[name] = value
	var out strings.Builder
	err := c.state.write(&out, node, c.next, attrs)
	return out.String(), err
}

type renderState struct {
	env           *Environment
	slugs         slugHistory
	filter        map[string]bool
	callbackDepth int
}

func render(document *Document, env *Environment) (string, error) {
	state := renderState{env: env, slugs: make(slugHistory)}
	if env.HasExtension(ExtensionDisallowedRawHTML) {
		state.filter = make(map[string]bool)
		for _, name := range env.config.DisallowedRawHTML.DisallowedTags {
			if name != "" {
				state.filter[strings.ToLower(name)] = true
			}
		}
	}
	var out strings.Builder
	err := state.write(&out, document.root, 0, nil)
	return out.String(), err
}

func rendererExtension(kind NodeKind) Extension {
	switch kind {
	case NodeTable, NodeTableCell, NodeTableRow:
		return ExtensionTable
	case NodeFootnote, NodeFootnoteReference:
		return ExtensionFootnote
	case NodeTaskListItemMarker:
		return ExtensionTaskList
	case NodeStrikethrough:
		return ExtensionStrikethrough
	case NodeOther:
		return ""
	default:
		return ExtensionCommonMarkCore
	}
}

func (s *renderState) dispatch(n *Node, start int, attrs map[string]string) (string, bool, error) {
	builtin := s.env.HasExtension(rendererExtension(n.kind))
	priority := 0
	if (n.kind == NodeHTMLBlock || n.kind == NodeHTMLInline) && s.filter != nil {
		builtin, priority = true, 50
	}
	chain := s.env.renderers[n.kind]
	for i := start; i < len(chain); i++ {
		r := chain[i]
		if builtin && r.priority < priority {
			break
		}
		if s.callbackDepth >= 32 {
			return "", false, &Error{Kind: ErrNestingLimitExceeded}
		}
		s.callbackDepth++
		html, handled, err := r.renderer.Render(n, &RenderContext{state: s, node: n, next: i + 1, attrs: attrs})
		s.callbackDepth--
		if err != nil {
			var typed *Error
			if errors.As(err, &typed) {
				return "", false, err
			}
			return "", false, &Error{Kind: ErrRender, Cause: err}
		}
		if handled {
			return html, true, nil
		}
	}
	if !builtin {
		return "", false, &Error{Kind: ErrRender, Cause: fmt.Errorf("no matching renderer for %s", n.kind)}
	}
	return "", false, nil
}

type renderFrame struct {
	node   *Node
	next   int
	suffix string
}

func (s *renderState) write(out *strings.Builder, root *Node, start int, attrs map[string]string) error {
	frame, err := s.enter(out, root, start, attrs, "")
	if err != nil {
		return err
	}
	if frame.node == nil {
		return nil
	}

	sep := s.env.config.Renderer.BlockSeparator
	inner := s.env.config.Renderer.InnerSeparator
	stack := []renderFrame{frame}
	for len(stack) != 0 {
		top := &stack[len(stack)-1]
		if top.next == len(top.node.children) {
			out.WriteString(top.suffix)
			stack = stack[:len(stack)-1]
			continue
		}
		i := top.next
		top.next++
		child := top.node.children[i]
		switch top.node.kind {
		case NodeDocument:
			if child.kind == NodeFootnote && (i == 0 || top.node.children[i-1].kind != NodeFootnote) {
				if out.Len() != 0 {
					out.WriteString(sep)
				}
				out.WriteString(s.openFootnotes())
				top.suffix = "</ol></div>"
			} else if i > 0 && child.block {
				out.WriteString(sep)
			}
		case NodeTable:
			switch i {
			case 0:
				out.WriteString("<thead>" + inner)
				if len(top.node.children) == 1 {
					top.suffix = inner + "</thead>" + top.suffix
				}
			case 1:
				out.WriteString(inner + "</thead>" + sep + "<tbody>" + inner)
				top.suffix = inner + "</tbody>" + top.suffix
			default:
				out.WriteString(sep)
			}
		default:
			if i > 0 && child.block {
				out.WriteString(sep)
			}
		}
		var postfix string
		if top.node.kind == NodeFootnote && i == len(top.node.children)-1 && child.kind == NodeParagraph {
			postfix = s.backlinks(top.node)
		}
		frame, err := s.enter(out, child, 0, child.attrs, postfix)
		if err != nil {
			return err
		}
		if frame.node != nil {
			stack = append(stack, frame)
		}
	}
	if root.kind == NodeDocument && out.Len() > 0 {
		out.WriteByte('\n')
	}
	return nil
}

func (s *renderState) enter(out *strings.Builder, n *Node, start int, attrs map[string]string, postfix string) (renderFrame, error) {
	html, handled, err := s.dispatch(n, start, attrs)
	if err != nil {
		return renderFrame{}, err
	}
	if handled {
		if before, ok := strings.CutSuffix(html, "</p>"); ok && postfix != "" {
			html = before + postfix + "</p>"
		} else {
			html += postfix
		}
		out.WriteString(html)
		return renderFrame{}, nil
	}
	cfg := &s.env.config
	inner := cfg.Renderer.InnerSeparator
	el := func(tag string) *HTMLElement { return elementWithAttrs(tag, "", attrs) }
	wrap := func(element *HTMLElement, before, after string) (renderFrame, error) {
		element.writeOpening(out)
		out.WriteString(before)
		return renderFrame{node: n, suffix: after + postfix + "</" + element.tag + ">"}, nil
	}
	switch n.kind {
	case NodeDocument:
		return renderFrame{node: n}, nil
	case NodeParagraph:
		if n.tight {
			return renderFrame{node: n, suffix: postfix}, nil
		}
		return wrap(el("p"), "", "")
	case NodeHeading:
		return s.heading(n, el("h"+strconv.Itoa(n.level)), wrap)
	case NodeThematicBreak:
		out.WriteString("<hr />")
	case NodeBlockQuote:
		if len(n.children) == 0 {
			return wrap(el("blockquote"), inner, "")
		}
		return wrap(el("blockquote"), inner, inner)
	case NodeListBlock:
		tag := "ul"
		if n.ordered {
			tag = "ol"
		}
		element := el(tag)
		if n.ordered && n.start != 1 {
			element.SetAttribute("start", strconv.Itoa(n.start))
		}
		return wrap(element, inner, inner)
	case NodeListItem:
		var before, after string
		if len(n.children) != 0 {
			if first := n.children[0]; first.block && !first.tight {
				before = "\n"
			}
			if last := n.children[len(n.children)-1]; last.block && !last.tight {
				after = "\n"
			}
		}
		return wrap(el("li"), before, after)
	case NodeCodeBlock:
		code := el("code")
		code.body = textEscaper.Replace(n.literal)
		if n.title != "" {
			language := n.title
			if !strings.HasPrefix(language, "language-") {
				language = "language-" + language
			}
			code.SetAttribute("class", language)
		}
		out.WriteString("<pre>" + code.String() + "</pre>")
	case NodeHTMLBlock, NodeHTMLInline:
		out.WriteString(s.raw(n.literal))
	case NodeText:
		out.WriteString(textEscaper.Replace(n.literal))
	case NodeCode:
		code := el("code")
		code.body = textEscaper.Replace(n.literal)
		out.WriteString(code.String())
	case NodeSoftBreak:
		out.WriteString(cfg.Renderer.SoftBreak)
	case NodeHardBreak:
		out.WriteString("<br />\n")
	case NodeEmphasis:
		return wrap(el("em"), "", "")
	case NodeStrong:
		return wrap(el("strong"), "", "")
	case NodeStrikethrough:
		return wrap(el("del"), "", "")
	case NodeLink:
		link := el("a")
		if cfg.AllowUnsafeLinks || !n.unsafe {
			link.SetAttribute("href", escapeURL(n.destination))
		}
		if n.title != "" {
			link.SetAttribute("title", n.title)
		}
		return wrap(link, "", "")
	case NodeImage:
		image := el("img")
		image.void = true
		var src string
		if cfg.AllowUnsafeLinks || !n.unsafe {
			src = escapeURL(n.destination)
		}
		image.SetAttribute("src", src).SetAttribute("alt", n.plainText(true))
		if n.title != "" {
			image.SetAttribute("title", n.title)
		}
		out.WriteString(image.String())
	case NodeTaskListItemMarker:
		out.WriteString("<input")
		if n.checked {
			out.WriteString(` checked=""`)
		}
		out.WriteString(` disabled="" type="checkbox"> `)
	case NodeTable:
		return s.openTable(out, el("table"), wrap)
	case NodeTableRow:
		return wrap(el("tr"), inner, inner)
	case NodeTableCell:
		tag := "td"
		if n.header {
			tag = "th"
		}
		cell := el(tag)
		if n.alignment != "" {
			if attributes, ok := cfg.Table.AlignmentAttributes[n.alignment]; ok {
				setAttributes(cell, attributes)
			} else {
				cell.SetAttribute("align", n.alignment)
			}
		}
		return wrap(cell, "", "")
	case NodeFootnoteReference:
		out.WriteString(s.footnoteReference(n))
	case NodeFootnote:
		f := cfg.Footnote
		li := el("li").SetAttribute("class", f.FootnoteClass).
			SetAttribute("id", f.FootnoteIDPrefix+n.noteLabel).SetAttribute("role", "doc-endnote")
		var links string
		if len(n.children) == 0 || n.children[len(n.children)-1].kind != NodeParagraph {
			links = s.backlinks(n)
		}
		return wrap(li, "", links)
	}
	out.WriteString(postfix)
	return renderFrame{}, nil
}

func setAttributes(element *HTMLElement, attrs map[string]string) {
	for _, name := range slices.Sorted(maps.Keys(attrs)) {
		element.SetAttribute(name, attrs[name])
	}
}

func elementWithAttrs(tag, body string, attrs map[string]string) *HTMLElement {
	element := NewHTMLElement(tag, body)
	setAttributes(element, attrs)
	return element
}

func (s *renderState) raw(value string) string {
	switch s.env.config.HTMLInput {
	case HTMLEscape:
		return rawEscaper.Replace(value)
	case HTMLAllow:
		return filterTags(value, s.filter)
	default:
		return ""
	}
}

func filterTags(value string, tags map[string]bool) string {
	if len(tags) == 0 {
		return value
	}
	var result strings.Builder
	last := 0
	for i := 0; i < len(value); i++ {
		if value[i] != '<' {
			continue
		}
		start := i + 1
		if start < len(value) && value[start] == '/' {
			start++
		}
		end := start
		for end < len(value) && !strings.ContainsRune(" \t\r\n\f\v/>", rune(value[end])) && value[end] != '<' {
			end++
		}
		if (end == len(value) || value[end] != '<') && tags[strings.ToLower(value[start:end])] {
			result.WriteString(value[last:i])
			result.WriteString("&lt;")
			last = i + 1
		}
		i = end - 1
	}
	if last == 0 {
		return value
	}
	result.WriteString(value[last:])
	return result.String()
}

type wrapElement func(element *HTMLElement, before, after string) (renderFrame, error)

func (s *renderState) openTable(out *strings.Builder, table *HTMLElement, wrap wrapElement) (renderFrame, error) {
	cfg := s.env.config.Table
	inner := s.env.config.Renderer.InnerSeparator
	if cfg.Class != "" {
		table.SetAttribute("class", cfg.Class)
	}
	if !cfg.Wrap.Enabled {
		return wrap(table, inner, inner)
	}
	container := elementWithAttrs(cfg.Wrap.Tag, "", cfg.Wrap.Attributes)
	if cfg.Wrap.Class != "" {
		container.SetAttribute("class", cfg.Wrap.Class)
	}
	container.writeOpening(out)
	frame, err := wrap(table, inner, inner)
	frame.suffix += "</" + cfg.Wrap.Tag + ">"
	return frame, err
}

func prefixed(prefix, slug string) string {
	if prefix == "" {
		return slug
	}
	return prefix + "-" + slug
}

func (s *renderState) heading(n *Node, element *HTMLElement, wrap wrapElement) (renderFrame, error) {
	cfg := s.env.config.HeadingPermalink
	if !s.env.HasExtension(ExtensionHeadingPermalink) || n.level < cfg.MinHeadingLevel || n.level > cfg.MaxHeadingLevel {
		return wrap(element, "", "")
	}
	slug := s.env.slugger.inDocument(n.Text(), s.env.config.SlugNormalizer, s.slugs)
	id := prefixed(cfg.IDPrefix, slug)
	if cfg.ApplyIDToHeading {
		element.SetAttribute("id", id)
	}
	if cfg.HeadingClass != "" {
		element.SetAttribute("class", cfg.HeadingClass)
	}
	if cfg.Insert == PermalinkNone {
		return wrap(element, "", "")
	}
	link := NewHTMLElement("a", escapeSymbol(cfg.Symbol))
	if !cfg.ApplyIDToHeading {
		link.SetAttribute("id", id)
	}
	link.SetAttribute("href", "#"+prefixed(cfg.FragmentPrefix, slug)).SetAttribute("class", cfg.HTMLClass)
	if cfg.AriaHidden {
		link.SetAttribute("aria-hidden", "true").SetAttribute("tabindex", "-1")
	}
	link.SetAttribute("title", cfg.Title)
	if cfg.Insert == PermalinkAfter {
		return wrap(element, "", link.String())
	}
	return wrap(element, link.String(), "")
}

func escapeSymbol(value string) string {
	return strings.ReplaceAll(textEscaper.Replace(value), "'", "&#039;")
}

func (s *renderState) openFootnotes() string {
	cfg := s.env.config.Footnote
	div := NewHTMLElement("div", "").SetAttribute("class", cfg.ContainerClass).SetAttribute("role", "doc-endnotes")
	var out strings.Builder
	div.writeOpening(&out)
	if cfg.ContainerAddHR {
		out.WriteString("<hr />")
	}
	out.WriteString("<ol>")
	return out.String()
}

func referenceID(prefix, label string, ref int) string {
	if ref <= 1 {
		return prefix + label
	}
	return prefix + label + "__" + strconv.Itoa(ref)
}

func (s *renderState) footnoteReference(n *Node) string {
	f := s.env.config.Footnote
	link := NewHTMLElement("a", strconv.Itoa(n.noteNumber)).SetAttribute("class", f.RefClass).
		SetAttribute("href", "#"+f.FootnoteIDPrefix+n.noteLabel).SetAttribute("role", "doc-noteref")
	return NewHTMLElement("sup", link.String()).SetAttribute("id", referenceID(f.RefIDPrefix, n.noteLabel, n.noteRef)).String()
}

func (s *renderState) backlinks(n *Node) string {
	f := s.env.config.Footnote
	var out strings.Builder
	for ref := 1; ref <= n.noteRef; ref++ {
		link := NewHTMLElement("a", escapeSymbol(f.BackrefSymbol)).SetAttribute("class", f.BackrefClass).
			SetAttribute("rev", "footnote").SetAttribute("href", "#"+referenceID(f.RefIDPrefix, n.noteLabel, ref)).
			SetAttribute("role", "doc-backlink")
		out.WriteString("&nbsp;")
		out.WriteString(link.String())
	}
	return out.String()
}
