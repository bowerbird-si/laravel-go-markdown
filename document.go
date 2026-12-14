package markdown

import (
	"maps"
	"slices"
	"strings"
)

// NodeKind identifies a League-style AST node and its renderer target.
type NodeKind string

const (
	// NodeDocument is the root of a parsed document.
	NodeDocument NodeKind = "Document"
	// NodeBlockQuote is a block quotation.
	NodeBlockQuote NodeKind = "BlockQuote"
	// NodeListBlock is an ordered or unordered list.
	NodeListBlock NodeKind = "ListBlock"
	// NodeListItem is an item in a list.
	NodeListItem NodeKind = "ListItem"
	// NodeTaskListItemMarker is a checkbox in a task paragraph.
	NodeTaskListItemMarker NodeKind = "TaskListItemMarker"
	// NodeParagraph is a block of inline content.
	NodeParagraph NodeKind = "Paragraph"
	// NodeHeading is an ATX or setext heading.
	NodeHeading NodeKind = "Heading"
	// NodeThematicBreak is a thematic break.
	NodeThematicBreak NodeKind = "ThematicBreak"
	// NodeCodeBlock is a fenced or indented code block.
	NodeCodeBlock NodeKind = "CodeBlock"
	// NodeHTMLBlock is raw block HTML.
	NodeHTMLBlock NodeKind = "HTMLBlock"
	// NodeHTMLInline is inline raw HTML.
	NodeHTMLInline NodeKind = "HTMLInline"
	// NodeText is literal text.
	NodeText NodeKind = "Text"
	// NodeCode is a backtick code span.
	NodeCode NodeKind = "Code"
	// NodeSoftBreak is a line break without a hard-break marker.
	NodeSoftBreak NodeKind = "SoftBreak"
	// NodeHardBreak is an explicit hard break.
	NodeHardBreak NodeKind = "HardBreak"
	// NodeEmphasis is italic emphasis.
	NodeEmphasis NodeKind = "Emphasis"
	// NodeStrong is strong emphasis.
	NodeStrong NodeKind = "Strong"
	// NodeStrikethrough is a strikethrough span.
	NodeStrikethrough NodeKind = "Strikethrough"
	// NodeLink is a hyperlink.
	NodeLink NodeKind = "Link"
	// NodeImage is an image.
	NodeImage NodeKind = "Image"
	// NodeTable is a pipe table.
	NodeTable NodeKind = "Table"
	// NodeTableRow is a header or body row.
	NodeTableRow NodeKind = "TableRow"
	// NodeTableCell is a header or body cell.
	NodeTableCell NodeKind = "TableCell"
	// NodeFootnoteReference is a reference to a footnote.
	NodeFootnoteReference NodeKind = "FootnoteReference"
	// NodeFootnote is a footnote definition.
	NodeFootnote NodeKind = "Footnote"
	// NodeOther is an unsupported parser node.
	NodeOther NodeKind = "Other"
)

// Document is an owned, read-only snapshot of a League document.
type Document struct{ root *Node }

// Root returns the document node, corresponding to League's Document.
func (d *Document) Root() *Node { return d.root }

// Blocks returns a copy of the document's direct child blocks.
func (d *Document) Blocks() []*Node { return d.root.Children() }

// Node is an immutable League-style block or inline node.
// For example, FirstChild can inspect the first paragraph in a list item.
type Node struct {
	kind                                   NodeKind
	children                               []*Node
	attrs                                  map[string]string
	literal, destination, title, alignment string
	level, start                           int
	ordered, tight, checked, header, block bool
	noteNumber, noteRef                    int
	noteLabel                              string
	unsafe                                 bool
}

// Kind identifies the League renderer target.
func (n *Node) Kind() NodeKind { return n.kind }

// Attributes returns a copy of the League-style HTML attributes on the node.
func (n *Node) Attributes() map[string]string { return maps.Clone(n.attrs) }

// FirstChild returns the first child, or nil.
func (n *Node) FirstChild() *Node {
	if len(n.children) == 0 {
		return nil
	}
	return n.children[0]
}

// Children returns the children in source order in a separate slice.
func (n *Node) Children() []*Node { return slices.Clone(n.children) }

// HeadingLevel returns the heading level, or zero for other nodes.
func (n *Node) HeadingLevel() int { return n.level }

// Literal returns text, code or raw HTML carried directly by the node.
func (n *Node) Literal() string { return n.literal }

// Checked reports whether a task marker is checked.
func (n *Node) Checked() bool { return n.kind == NodeTaskListItemMarker && n.checked }

// Text returns the plain text of the node and its descendants.
func (n *Node) Text() string { return n.plainText(false) }

func (n *Node) plainText(includeHTML bool) string {
	type frame struct {
		node *Node
		next int
	}
	var out strings.Builder
	stack := []frame{{node: n}}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		if top.next == 0 {
			switch top.node.kind {
			case NodeText, NodeCode, NodeCodeBlock:
				out.WriteString(top.node.literal)
			case NodeHTMLInline, NodeHTMLBlock:
				if includeHTML {
					out.WriteString(top.node.literal)
				}
			case NodeHardBreak, NodeSoftBreak:
				out.WriteByte('\n')
			}
		}
		if top.next == len(top.node.children) {
			stack = stack[:len(stack)-1]
			continue
		}
		child := top.node.children[top.next]
		top.next++
		stack = append(stack, frame{node: child})
	}
	return out.String()
}
