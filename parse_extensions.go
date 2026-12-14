package markdown

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// The table extension walks inline ASTs recursively to handle escaped pipes
// inside code spans. Check after parsing inlines and before that traversal.
type checkGoldmarkDepth struct{ limit int }

func (c checkGoldmarkDepth) Transform(root *ast.Document, _ text.Reader, _ parser.Context) {
	depth := 0
	node := ast.Node(root)
	for {
		if child := node.FirstChild(); child != nil {
			depth++
			if depth > c.limit {
				panic(parseDepthExceeded{})
			}
			node = child
			continue
		}
		for node != root && node.NextSibling() == nil {
			node = node.Parent()
			depth--
		}
		if node == root {
			return
		}
		node = node.NextSibling()
	}
}

type boundedTable struct{ budget int }

func (t boundedTable) Transform(node *ast.Paragraph, reader text.Reader, pc parser.Context) {
	lines := node.Lines()
	source := reader.Source()
	upstream := extension.NewTableParagraphTransformer()
	for i := 1; i < lines.Len(); i++ {
		segment := lines.At(i)
		line := segment.Value(source)
		if !tableDelimiter(line) {
			continue
		}
		// Probe only the header pair. Goldmark eagerly fills missing cells
		// across the entire table if handed the whole paragraph.
		probeRoot := ast.NewDocument()
		probe := ast.NewParagraph()
		probeRoot.AppendChild(probeRoot, probe)
		probe.Lines().Append(lines.At(i - 1))
		probe.Lines().Append(lines.At(i))
		upstream.Transform(probe, reader, parser.NewContext())
		table := probeRoot.LastChild()
		if table == probe {
			return
		}
		width := table.FirstChild().ChildCount()
		remaining := t.budget
		for row := i + 1; row < lines.Len(); row++ {
			segment := lines.At(row)
			missing := max(0, width-explicitCells(segment.Value(source)))
			if missing > remaining {
				lines.SetSliced(0, row)
				break
			}
			remaining -= missing
		}
		upstream.Transform(node, reader, pc)
		return
	}
}

func tableDelimiter(line []byte) bool {
	if width, _ := util.IndentWidth(line, 0); width > 3 {
		return false
	}
	for _, b := range line {
		if !util.IsSpace(b) && b != '|' && b != ':' && b != '-' {
			return false
		}
	}
	columns := bytes.Split(line, []byte{'|'})
	start, end := 0, len(columns)
	if util.IsBlank(columns[start]) {
		start++
	}
	if start < end && util.IsBlank(columns[end-1]) {
		end--
	}
	if start == end {
		return false
	}
	for _, column := range columns[start:end] {
		column = bytes.TrimSpace(column)
		column = bytes.TrimPrefix(column, []byte{':'})
		column = bytes.TrimSuffix(column, []byte{':'})
		if len(column) == 0 || len(bytes.Trim(column, "-")) != 0 {
			return false
		}
	}
	return true
}

func explicitCells(line []byte) int {
	line = bytes.TrimSpace(line)
	line = bytes.TrimPrefix(line, []byte{'|'})
	if len(line) > 0 && line[len(line)-1] == '|' && (len(line) < 2 || line[len(line)-2] != '\\') {
		line = line[:len(line)-1]
	}
	count := 1
	for i, b := range line {
		if b == '|' && (i == 0 || line[i-1] != '\\') {
			count++
		}
	}
	return count
}

type inlineFootnote struct {
	ast.BaseInline
	literal string
}

var inlineFootnoteKind = ast.NewNodeKind("InlineFootnote")

func (*inlineFootnote) Kind() ast.NodeKind { return inlineFootnoteKind }

func (n *inlineFootnote) Dump(_ []byte, level int) {
	ast.DumpHelper(n, nil, level, map[string]string{"Text": n.literal}, nil)
}

type inlineFootnoteParser struct{}

func (inlineFootnoteParser) Trigger() []byte { return []byte{'^'} }

func (inlineFootnoteParser) Parse(_ ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	line, _ := reader.PeekLine()
	if !bytes.HasPrefix(line, []byte("^[")) || pc.IsInLinkLabel() {
		return nil
	}
	// League stores the inline note as literal text. Honor escaped brackets
	// and balanced nested brackets when looking for its end.
	depth := 1
	for i := 2; i < len(line); i++ {
		switch line[i] {
		case '\\':
			if i+1 < len(line) && strings.ContainsRune("[]\\", rune(line[i+1])) {
				i++
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				if i == 2 {
					return nil
				}
				reader.Advance(i + 1)
				return &inlineFootnote{literal: string(line[2:i])}
			}
		}
	}
	return nil
}
