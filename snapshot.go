package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

func snapshot(root ast.Node, source []byte, limit int, indent map[int]int) (*Document, error) {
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
		case *extast.FootnoteBacklink:
			continue
		case *ast.Paragraph, *ast.TextBlock:
			if !raw.HasChildren() {
				continue
			}
		}
		node := snapshotNode(raw, source, len(parent.children))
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
	if err := attachFootnotes(doc.root, named, refs, limit); err != nil {
		return nil, err
	}
	return doc, nil
}

func snapshotNode(raw ast.Node, source []byte, column int) *Node {
	node := &Node{kind: NodeOther, block: raw.Type() == ast.TypeBlock}
	for _, attr := range raw.Attributes() {
		if node.attrs == nil {
			node.attrs = make(map[string]string)
		}
		switch v := attr.Value.(type) {
		case []byte:
			node.attrs[string(attr.Name)] = string(v)
		case string:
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
		node.kind, node.literal = NodeCodeBlock, codeLiteral(n.Lines(), source)
	case *ast.FencedCodeBlock:
		node.kind, node.literal = NodeCodeBlock, codeLiteral(n.Lines(), source)
		if n.Info != nil {
			info := strings.Fields(string(n.Info.Segment.Value(source)))
			if len(info) != 0 {
				node.title = decodeMarkdown(info[0])
			}
		}
	case *ast.HTMLBlock:
		node.kind = NodeHTMLBlock
		node.literal = string(n.Lines().Value(source))
		if n.HasClosure() {
			node.literal += string(n.ClosureLine.Value(source))
		}
		node.literal = cleanNull(strings.TrimSuffix(node.literal, "\n"))
	case *ast.RawHTML:
		node.kind, node.literal = NodeHTMLInline, cleanNull(string(n.Segments.Value(source)))
	case *ast.Text:
		node.kind = NodeText
		node.literal = string(n.Segment.Value(source))
		if !n.IsRaw() {
			node.literal = decodeMarkdown(node.literal)
		}
		node.literal = cleanNull(node.literal)
	case *ast.String:
		node.kind, node.literal = NodeText, string(n.Value)
		if !n.IsRaw() {
			node.literal = decodeMarkdown(node.literal)
		}
		node.literal = cleanNull(node.literal)
	case *ast.CodeSpan:
		node.kind = NodeCode
		var literal strings.Builder
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			part := string(c.(*ast.Text).Segment.Value(source))
			if strings.HasSuffix(part, "\n") {
				part = strings.TrimSuffix(part, "\n") + " "
			}
			literal.WriteString(part)
		}
		node.literal = cleanNull(literal.String())
	case *ast.Emphasis:
		node.kind = NodeEmphasis
		if n.Level == 2 {
			node.kind = NodeStrong
		}
	case *ast.Link:
		node.kind = NodeLink
		node.setLink(n.Destination, n.Title)
	case *ast.Image:
		node.kind = NodeImage
		node.setLink(n.Destination, n.Title)
	case *ast.AutoLink:
		node.kind = NodeLink
		node.destination = string(n.URL(source))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(node.destination, "mailto:") {
			node.destination = "mailto:" + node.destination
		}
		node.unsafe = unsafeLink(node.destination)
		node.destination = cleanNull(node.destination)
		node.children = []*Node{{kind: NodeText, literal: cleanNull(string(n.Label(source)))}}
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
		if table, ok := n.Parent().Parent().(*extast.Table); ok {
			alignment := n.Alignment
			if n.Lines().Len() == 0 { // Goldmark leaves synthesized cells unaligned.
				if column < len(table.Alignments) {
					alignment = table.Alignments[column]
				}
			}
			if alignment != extast.AlignNone {
				node.alignment = alignment.String()
			}
		}
	case *extast.FootnoteLink:
		node.kind, node.noteNumber = NodeFootnoteReference, n.Index
	case *extast.Footnote:
		node.kind, node.noteNumber = NodeFootnote, n.Index
		node.noteLabel = strings.ToLower(cleanNull(string(n.Ref)))
	case *inlineFootnote:
		node.kind, node.literal = NodeFootnoteReference, cleanNull(n.literal)
	}
	return node
}

func codeLiteral(lines *text.Segments, source []byte) string {
	literal := cleanNull(string(lines.Value(source)))
	if literal != "" && !strings.HasSuffix(literal, "\n") {
		literal += "\n"
	}
	return literal
}

func (n *Node) setLink(destination, title []byte) {
	raw := string(destination)
	decoded := decodeMarkdown(raw)
	n.unsafe = unsafeLink(decoded) || unsafeLink(decodeEntitiesForURL(raw))
	n.destination = cleanNull(decoded)
	n.title = cleanNull(decodeMarkdown(string(title)))
}

func attachFootnotes(root *Node, named map[int]*Node, refs []*Node, limit int) error {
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
			note = &Node{kind: NodeFootnote, block: true, noteLabel: labels.claim(label, nil), children: []*Node{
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
