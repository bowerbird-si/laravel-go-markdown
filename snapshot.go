package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

type outputLimitExceeded struct{}

type snapshotBudget struct{ remaining int }

func (b *snapshotBudget) charge(size int) {
	if b.remaining == Unlimited {
		return
	}
	if size > b.remaining {
		panic(outputLimitExceeded{})
	}
	b.remaining -= size
}

func (b *snapshotBudget) chargeDelta(before, after int) {
	if after > before {
		b.charge(after - before)
	}
}

func (b *snapshotBudget) chargeSegment(segment text.Segment, source []byte) {
	b.charge(segment.Len())
	if segment.ForceNewline && segment.Stop > segment.Start && source[segment.Stop-1] != '\n' {
		b.charge(1)
	}
}

func (b *snapshotBudget) segment(segment text.Segment, source []byte) []byte {
	b.chargeSegment(segment, source)
	return segment.Value(source)
}

func (b *snapshotBudget) segments(segments *text.Segments, source []byte) []byte {
	for i := 0; i < segments.Len(); i++ {
		b.chargeSegment(segments.At(i), source)
	}
	return segments.Value(source)
}

func (b *snapshotBudget) clean(value string) string {
	nulls := strings.Count(value, "\x00")
	// Each NUL becomes a three-byte UTF-8 replacement character.
	b.charge(nulls)
	b.charge(nulls)
	return cleanNull(value)
}

func snapshot(root ast.Node, source []byte, limit, outputLimit int, indent map[int]int) (*Document, error) {
	budget := snapshotBudget{remaining: outputLimit}
	doc := &Document{root: &Node{kind: NodeDocument, block: true}}
	type frame struct {
		node  *Node
		next  ast.Node
		depth int
	}
	stack := []frame{{node: doc.root, next: root.FirstChild()}}
	named := make(map[int]*Node)
	var refs []*Node
	for len(stack) != 0 {
		top := &stack[len(stack)-1]
		if top.next == nil {
			stack = stack[:len(stack)-1]
			continue
		}
		raw := top.next
		top.next = raw.NextSibling()
		depth := top.depth + 1
		if depth > limit {
			return nil, &Error{Kind: ErrNestingLimitExceeded}
		}
		parent := top.node
		switch n := raw.(type) {
		case *extast.FootnoteList:
			stack = append(stack, frame{parent, n.FirstChild(), top.depth})
			continue
		case *ast.Paragraph, *ast.TextBlock:
			if !raw.HasChildren() {
				continue
			}
		}
		node := budget.node(raw, source)
		if len(node.children) != 0 && depth >= limit {
			return nil, &Error{Kind: ErrNestingLimitExceeded}
		}
		if node.kind == NodeFootnote {
			named[node.noteNumber] = node
		} else {
			parent.children = append(parent.children, node)
		}
		if node.kind == NodeFootnoteReference {
			refs = append(refs, node)
		}
		if t, ok := raw.(*ast.Text); ok {
			if spaces := indent[t.Segment.Start]; spaces != 0 {
				budget.charge(spaces)
				node.literal = strings.Repeat(" ", spaces) + node.literal
			}
			switch {
			case t.HardLineBreak():
				parent.children = append(parent.children, &Node{kind: NodeHardBreak})
			case t.SoftLineBreak():
				parent.children = append(parent.children, &Node{kind: NodeSoftBreak})
			}
		}
		if raw.HasChildren() && node.kind != NodeCode {
			stack = append(stack, frame{node, raw.FirstChild(), depth})
		}
	}
	if err := budget.attachFootnotes(doc.root, named, refs, limit); err != nil {
		return nil, err
	}
	return doc, nil
}

func (b *snapshotBudget) node(raw ast.Node, source []byte) *Node {
	node := &Node{kind: NodeOther, block: raw.Type() == ast.TypeBlock}
	for _, attr := range raw.Attributes() {
		if node.attrs == nil {
			node.attrs = make(map[string]string)
		}
		switch v := attr.Value.(type) {
		case []byte:
			b.charge(len(attr.Name))
			b.charge(len(v))
			node.attrs[string(attr.Name)] = string(v)
		case string:
			b.charge(len(attr.Name))
			b.charge(len(v))
			node.attrs[string(attr.Name)] = v
		}
	}
	switch n := raw.(type) {
	case *ast.Blockquote:
		node.kind = NodeBlockQuote
	case *ast.List:
		node.kind, node.ordered, node.start = NodeListBlock, n.IsOrdered(), n.Start
	case *ast.ListItem:
		node.kind = NodeListItem
	case *ast.Paragraph:
		node.kind = NodeParagraph
	case *ast.TextBlock:
		node.kind, node.tight = NodeParagraph, true
	case *ast.Heading:
		node.kind, node.level = NodeHeading, n.Level
	case *ast.ThematicBreak:
		node.kind = NodeThematicBreak
	case *ast.CodeBlock:
		node.kind, node.literal = NodeCodeBlock, b.codeLiteral(n.Lines(), source)
	case *ast.FencedCodeBlock:
		node.kind, node.literal = NodeCodeBlock, b.codeLiteral(n.Lines(), source)
		if n.Info != nil {
			info := strings.Fields(string(b.segment(n.Info.Segment, source)))
			if len(info) != 0 {
				decoded := decodeMarkdown(info[0])
				b.chargeDelta(len(info[0]), len(decoded))
				node.title = decoded
			}
		}
	case *ast.HTMLBlock:
		node.kind = NodeHTMLBlock
		node.literal = string(b.segments(n.Lines(), source))
		if n.HasClosure() {
			node.literal += string(b.segment(n.ClosureLine, source))
		}
		node.literal = b.clean(strings.TrimSuffix(node.literal, "\n"))
	case *ast.RawHTML:
		node.kind, node.literal = NodeHTMLInline, b.clean(string(b.segments(n.Segments, source)))
	case *ast.Text:
		node.kind = NodeText
		node.literal = string(b.segment(n.Segment, source))
		if !n.IsRaw() {
			before := len(node.literal)
			node.literal = decodeMarkdown(node.literal)
			b.chargeDelta(before, len(node.literal))
		}
		node.literal = b.clean(node.literal)
	case *ast.String:
		b.charge(len(n.Value))
		node.kind, node.literal = NodeText, string(n.Value)
		if !n.IsRaw() {
			before := len(node.literal)
			node.literal = decodeMarkdown(node.literal)
			b.chargeDelta(before, len(node.literal))
		}
		node.literal = b.clean(node.literal)
	case *ast.CodeSpan:
		node.kind = NodeCode
		var literal strings.Builder
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			part := b.segment(c.(*ast.Text).Segment, source)
			if len(part) > 0 && part[len(part)-1] == '\n' {
				literal.Write(part[:len(part)-1])
				literal.WriteByte(' ')
			} else {
				literal.Write(part)
			}
		}
		node.literal = b.clean(literal.String())
	case *ast.Emphasis:
		node.kind = NodeEmphasis
		if n.Level == 2 {
			node.kind = NodeStrong
		}
	case *ast.Link:
		node.kind = NodeLink
		b.setLink(node, n.Destination, n.Title)
	case *ast.Image:
		node.kind = NodeImage
		b.setLink(node, n.Destination, n.Title)
	case *ast.AutoLink:
		node.kind = NodeLink
		label := n.Label(source)
		b.charge(len(label))
		b.charge(len(label))
		if n.Protocol != nil {
			b.charge(len(n.Protocol) + len("://"))
		}
		node.destination = string(n.URL(source))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(node.destination, "mailto:") {
			b.charge(len("mailto:"))
			node.destination = "mailto:" + node.destination
		}
		node.unsafe = unsafeLink(node.destination)
		node.destination = b.clean(node.destination)
		node.children = []*Node{{kind: NodeText, literal: b.clean(string(label))}}
	case *extast.Strikethrough:
		node.kind = NodeStrikethrough
	case *extast.TaskCheckBox:
		node.kind, node.checked = NodeTaskListItemMarker, n.IsChecked
	case *extast.Table:
		node.kind = NodeTable
	case *extast.TableHeader:
		node.kind, node.header = NodeTableRow, true
	case *extast.TableRow:
		node.kind = NodeTableRow
	case *extast.TableCell:
		node.kind, node.header = NodeTableCell, n.Parent().Kind() == extast.KindTableHeader
		if n.Alignment != extast.AlignNone {
			node.alignment = n.Alignment.String()
		}
	case *extast.FootnoteLink:
		node.kind, node.noteNumber = NodeFootnoteReference, n.Index
	case *extast.Footnote:
		node.kind, node.noteNumber = NodeFootnote, n.Index
		b.charge(len(n.Ref))
		cleaned := b.clean(string(n.Ref))
		lowered := strings.ToLower(cleaned)
		b.chargeDelta(len(cleaned), len(lowered))
		node.noteLabel = lowered
	case *inlineFootnote:
		b.charge(len(n.literal))
		node.kind, node.literal = NodeFootnoteReference, b.clean(n.literal)
	}
	return node
}

func (b *snapshotBudget) codeLiteral(lines *text.Segments, source []byte) string {
	literal := b.clean(string(b.segments(lines, source)))
	if literal != "" && !strings.HasSuffix(literal, "\n") {
		b.charge(1)
		literal += "\n"
	}
	return literal
}

func (b *snapshotBudget) setLink(n *Node, destination, title []byte) {
	b.charge(len(destination))
	b.charge(len(title))
	raw := string(destination)
	decoded := decodeMarkdown(raw)
	b.chargeDelta(len(raw), len(decoded))
	n.unsafe = unsafeLink(decoded) || unsafeLink(decodeEntitiesForURL(raw))
	n.destination = b.clean(decoded)
	rawTitle := string(title)
	decodedTitle := decodeMarkdown(rawTitle)
	b.chargeDelta(len(rawTitle), len(decodedTitle))
	n.title = b.clean(decodedTitle)
}

func (b *snapshotBudget) attachFootnotes(root *Node, named map[int]*Node, refs []*Node, limit int) error {
	labels := make(slugHistory, len(named))
	for _, note := range named {
		labels[note.noteLabel] = 1
	}
	var notes []*Node
	for _, ref := range refs {
		note := named[ref.noteNumber]
		if note == nil {
			// A synthesized definition contains a paragraph and a text node.
			if limit < 3 {
				return &Error{Kind: ErrNestingLimitExceeded}
			}
			label := (&SlugNormalizer{}).Normalize(ref.literal, SlugNormalizerConfig{Unique: SlugUniqueNone})
			label = labels.claim(label, nil)
			b.charge(len(label))
			note = &Node{kind: NodeFootnote, block: true, noteLabel: label, children: []*Node{
				{kind: NodeParagraph, block: true, children: []*Node{{kind: NodeText, literal: ref.literal}}},
			}}
		}
		if note.noteRef == 0 {
			notes = append(notes, note)
			note.noteNumber = len(notes)
		}
		note.noteRef++
		ref.noteNumber, ref.noteLabel, ref.noteRef = note.noteNumber, note.noteLabel, note.noteRef
	}
	root.children = append(root.children, notes...)
	return nil
}
