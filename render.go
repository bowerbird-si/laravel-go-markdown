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
	limit int
}

// Environment returns a copy of the active League environment.
func (c *RenderContext) Environment() *Environment { return c.state.env.Clone() }

// RenderChildren renders the children in document order with League block separators.
func (c *RenderContext) RenderChildren(node *Node) (string, error) {
	out := renderBuffer{remaining: c.limit}
	for i, child := range node.children {
		if i != 0 && child.block {
			out.WriteString(c.state.env.config.Renderer.BlockSeparator)
		}
		if err := c.state.write(&out, child, 0, child.attrs); err != nil {
			return "", err
		}
	}
	return out.String(), out.err
}

// RenderDefault delegates the current node to the remaining League renderers.
func (c *RenderContext) RenderDefault(node *Node) (string, error) {
	start, attrs := 0, node.attrs
	if node == c.node {
		start, attrs = c.next, c.attrs
	}
	out := renderBuffer{remaining: c.limit}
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
	out := renderBuffer{remaining: c.limit}
	err := c.state.write(&out, node, c.next, attrs)
	return out.String(), err
}

// Temporary renderer fragments are bounded by the parent's remaining capacity.
// Only the bytes the callback actually returns are added to the parent buffer.
type renderBuffer struct {
	strings.Builder
	remaining int
	err       error
}

func (b *renderBuffer) reserve(size int) error {
	if b.err != nil {
		return b.err
	}
	if b.remaining != Unlimited {
		if size > b.remaining {
			b.err = &Error{Kind: ErrOutputTooLarge}
			return b.err
		}
		b.remaining -= size
	}
	return nil
}

func (b *renderBuffer) WriteString(value string) (int, error) {
	if err := b.reserve(len(value)); err != nil {
		return 0, err
	}
	return b.Builder.WriteString(value)
}

func (b *renderBuffer) Write(value []byte) (int, error) {
	if err := b.reserve(len(value)); err != nil {
		return 0, err
	}
	return b.Builder.Write(value)
}

func (b *renderBuffer) WriteByte(value byte) error {
	if err := b.reserve(1); err != nil {
		return err
	}
	return b.Builder.WriteByte(value)
}

func (b *renderBuffer) writeParts(parts ...string) {
	for _, part := range parts {
		if _, err := b.WriteString(part); err != nil {
			return
		}
	}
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
	out := renderBuffer{remaining: env.config.MaxOutputBytes}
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

func (s *renderState) dispatch(n *Node, start int, attrs map[string]string, limit int) (string, bool, error) {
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
		html, handled, err := r.renderer.Render(n, &RenderContext{state: s, node: n, next: i + 1, attrs: attrs, limit: limit})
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
	node                       *Node
	next                       int
	sectionEnd, after, postfix string
	tag, outerTag              string
}

func (f renderFrame) close(out *renderBuffer, inner string) {
	if f.sectionEnd != "" {
		out.writeParts(inner, f.sectionEnd)
	}
	out.writeParts(f.after, f.postfix)
	if f.tag != "" {
		out.writeParts("</", f.tag, ">")
	}
	if f.outerTag != "" {
		out.writeParts("</", f.outerTag, ">")
	}
}

func (s *renderState) write(out *renderBuffer, root *Node, start int, attrs map[string]string) error {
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
	for len(stack) != 0 && out.err == nil {
		top := &stack[len(stack)-1]
		if top.next == len(top.node.children) {
			top.close(out, inner)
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
				s.openFootnotes(out)
				top.after = "</ol></div>"
			} else if i > 0 && child.block {
				out.WriteString(sep)
			}
		case NodeTable:
			switch i {
			case 0:
				out.writeParts("<thead>", inner)
				if len(top.node.children) == 1 {
					top.sectionEnd = "</thead>"
				}
			case 1:
				out.writeParts(inner, "</thead>", sep, "<tbody>", inner)
				top.sectionEnd = "</tbody>"
			default:
				out.WriteString(sep)
			}
		default:
			if i > 0 && child.block {
				out.WriteString(sep)
			}
		}
		if out.err != nil {
			return out.err
		}
		var postfix string
		if top.node.kind == NodeFootnote && i == len(top.node.children)-1 && child.kind == NodeParagraph {
			var err error
			postfix, err = s.backlinks(top.node, out.remaining)
			if err != nil {
				return err
			}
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
	return out.err
}

func (s *renderState) enter(out *renderBuffer, n *Node, start int, attrs map[string]string, postfix string) (renderFrame, error) {
	if out.err != nil {
		return renderFrame{}, out.err
	}
	html, handled, err := s.dispatch(n, start, attrs, out.remaining)
	if err != nil {
		return renderFrame{}, err
	}
	if handled {
		if before, ok := strings.CutSuffix(html, "</p>"); ok && postfix != "" {
			out.writeParts(before, postfix, "</p>")
		} else {
			out.writeParts(html, postfix)
		}
		return renderFrame{}, out.err
	}
	cfg := &s.env.config
	inner := cfg.Renderer.InnerSeparator
	el := func(tag string) *HTMLElement { return elementWithAttrs(tag, "", attrs) }
	wrap := func(element *HTMLElement, before, after string) (renderFrame, error) {
		element.writeOpening(out)
		out.WriteString(before)
		return renderFrame{node: n, after: after, postfix: postfix, tag: element.tag}, out.err
	}
	switch n.kind {
	case NodeDocument:
		return renderFrame{node: n}, nil
	case NodeParagraph:
		if n.tight {
			return renderFrame{node: n, postfix: postfix}, nil
		}
		return wrap(el("p"), "", "")
	case NodeHeading:
		return s.heading(out, n, el("h"+strconv.Itoa(n.level)), wrap)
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
		if n.title != "" {
			language := n.title
			if !strings.HasPrefix(language, "language-") {
				language = "language-" + language
			}
			code.SetAttribute("class", language)
		}
		out.WriteString("<pre>")
		code.writeOpening(out)
		textEscaper.WriteString(out, n.literal)
		out.WriteString("</code></pre>")
	case NodeHTMLBlock, NodeHTMLInline:
		s.raw(out, n.literal)
	case NodeText:
		textEscaper.WriteString(out, n.literal)
	case NodeCode:
		code := el("code")
		code.writeOpening(out)
		textEscaper.WriteString(out, n.literal)
		out.WriteString("</code>")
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
			link.setAttribute("href", n.destination, true)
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
			src = n.destination
		}
		image.setAttribute("src", src, true).SetAttribute("alt", n.plainText(true))
		if n.title != "" {
			image.SetAttribute("title", n.title)
		}
		image.writeOpening(out)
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
		s.footnoteReference(out, n)
	case NodeFootnote:
		f := cfg.Footnote
		li := el("li").SetAttribute("class", f.FootnoteClass).
			SetAttribute("id", f.FootnoteIDPrefix+n.noteLabel).SetAttribute("role", "doc-endnote")
		var links string
		if len(n.children) == 0 || n.children[len(n.children)-1].kind != NodeParagraph {
			links, err = s.backlinks(n, out.remaining)
			if err != nil {
				return renderFrame{}, err
			}
		}
		return wrap(li, "", links)
	}
	out.WriteString(postfix)
	return renderFrame{}, out.err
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

func (s *renderState) raw(out *renderBuffer, value string) {
	switch s.env.config.HTMLInput {
	case HTMLEscape:
		rawEscaper.WriteString(out, value)
	case HTMLAllow:
		filterTags(out, value, s.filter)
	}
}

func filterTags(out *renderBuffer, value string, tags map[string]bool) {
	if len(tags) == 0 {
		out.WriteString(value)
		return
	}
	last := 0
	for i := 0; i < len(value) && out.err == nil; i++ {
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
			out.writeParts(value[last:i], "&lt;")
			last = i + 1
		}
		i = end - 1
	}
	out.WriteString(value[last:])
}

type wrapElement func(element *HTMLElement, before, after string) (renderFrame, error)

func (s *renderState) openTable(out *renderBuffer, table *HTMLElement, wrap wrapElement) (renderFrame, error) {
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
	frame.outerTag = cfg.Wrap.Tag
	return frame, err
}

func prefixed(prefix, slug string) string {
	if prefix == "" {
		return slug
	}
	return prefix + "-" + slug
}

func (s *renderState) heading(out *renderBuffer, n *Node, element *HTMLElement, wrap wrapElement) (renderFrame, error) {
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
	link := NewHTMLElement("a", "")
	if !cfg.ApplyIDToHeading {
		link.SetAttribute("id", id)
	}
	link.SetAttribute("href", "#"+prefixed(cfg.FragmentPrefix, slug)).SetAttribute("class", cfg.HTMLClass)
	if cfg.AriaHidden {
		link.SetAttribute("aria-hidden", "true").SetAttribute("tabindex", "-1")
	}
	link.SetAttribute("title", cfg.Title)
	fragment := renderBuffer{remaining: out.remaining}
	link.writeOpening(&fragment)
	symbolEscaper.WriteString(&fragment, cfg.Symbol)
	fragment.WriteString("</a>")
	if fragment.err != nil {
		return renderFrame{}, fragment.err
	}
	if cfg.Insert == PermalinkAfter {
		return wrap(element, "", fragment.String())
	}
	return wrap(element, fragment.String(), "")
}

var symbolEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#039;")

func (s *renderState) openFootnotes(out *renderBuffer) {
	cfg := s.env.config.Footnote
	div := NewHTMLElement("div", "").SetAttribute("class", cfg.ContainerClass).SetAttribute("role", "doc-endnotes")
	div.writeOpening(out)
	if cfg.ContainerAddHR {
		out.WriteString("<hr />")
	}
	out.WriteString("<ol>")
}

func referenceID(prefix, label string, ref int) string {
	if ref <= 1 {
		return prefix + label
	}
	return prefix + label + "__" + strconv.Itoa(ref)
}

func (s *renderState) footnoteReference(out *renderBuffer, n *Node) {
	f := s.env.config.Footnote
	link := NewHTMLElement("a", strconv.Itoa(n.noteNumber)).SetAttribute("class", f.RefClass).
		SetAttribute("href", "#"+f.FootnoteIDPrefix+n.noteLabel).SetAttribute("role", "doc-noteref")
	sup := NewHTMLElement("sup", "").SetAttribute("id", referenceID(f.RefIDPrefix, n.noteLabel, n.noteRef))
	sup.writeOpening(out)
	link.writeTo(out)
	out.WriteString("</sup>")
}

func (s *renderState) backlinks(n *Node, limit int) (string, error) {
	f := s.env.config.Footnote
	out := renderBuffer{remaining: limit}
	for ref := 1; ref <= n.noteRef && out.err == nil; ref++ {
		link := NewHTMLElement("a", "").SetAttribute("class", f.BackrefClass).
			SetAttribute("rev", "footnote").SetAttribute("href", "#"+referenceID(f.RefIDPrefix, n.noteLabel, ref)).
			SetAttribute("role", "doc-backlink")
		out.WriteString("&nbsp;")
		link.writeOpening(&out)
		symbolEscaper.WriteString(&out, f.BackrefSymbol)
		out.WriteString("</a>")
	}
	return out.String(), out.err
}
