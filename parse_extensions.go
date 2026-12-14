package markdown

import (
	"bytes"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Bound the inline tree before walking code spans in table cells.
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

type boundedTable struct{ budget, nesting int }

type escapedPipeCell struct {
	cell      *extast.TableCell
	positions []int
}

var escapedPipeCellsKey = parser.NewContextKey()

func (t boundedTable) Transform(node *ast.Paragraph, reader text.Reader, pc parser.Context) {
	parent := node.Parent()
	if blockDepth(parent) >= t.nesting {
		return
	}
	lines, source := node.Lines(), reader.Source()
	for i := 1; i < lines.Len(); i++ {
		segment := lines.At(i)
		alignments := tableAlignments(segment.Value(source))
		if len(alignments) == 0 {
			continue
		}
		width := len(alignments)
		header := tableRowSegments(lines.At(i-1), source, width+1, true)
		remaining := t.budget - (width - len(header))
		if len(header) > width || remaining < 0 {
			return
		}
		table := extast.NewTable()
		table.Alignments = alignments
		table.AppendChild(table, extast.NewTableHeader(buildTableRow(header, alignments, source, pc)))
		for j := i + 1; j < lines.Len(); j++ {
			segments := tableRowSegments(lines.At(j), source, width, false)
			remaining -= width - len(segments)
			if remaining < 0 {
				break
			}
			table.AppendChild(table, buildTableRow(segments, alignments, source, pc))
		}
		parent.InsertAfter(parent, node, table)
		lines.SetSliced(0, i-1)
		if lines.Len() == 0 {
			parent.RemoveChild(parent, node)
		} else {
			last := lines.At(i - 2)
			last.Stop-- // Strip the separator before the table from the paragraph.
			lines.Set(i-2, last)
		}
		return
	}
}

func tableAlignments(line []byte) []extast.Alignment {
	if width, _ := util.IndentWidth(line, 0); width > 3 {
		return nil
	}
	allDashes := true
	for _, b := range line {
		allDashes = allDashes && b == '-'
		if !util.IsSpace(b) && b != '|' && b != ':' && b != '-' {
			return nil
		}
	}
	if allDashes {
		return nil
	}
	columns := bytes.Split(line, []byte{'|'})
	if util.IsBlank(columns[0]) {
		columns = columns[1:]
	}
	if len(columns) > 0 && util.IsBlank(columns[len(columns)-1]) {
		columns = columns[:len(columns)-1]
	}
	alignments := make([]extast.Alignment, 0, len(columns))
	for _, column := range columns {
		column = bytes.Trim(column, " \t\n\f\r")
		left, right := false, false
		column, left = bytes.CutPrefix(column, []byte{':'})
		column, right = bytes.CutSuffix(column, []byte{':'})
		if len(column) == 0 || len(bytes.Trim(column, "-")) != 0 {
			return nil
		}
		switch {
		case left && right:
			alignments = append(alignments, extast.AlignCenter)
		case left:
			alignments = append(alignments, extast.AlignLeft)
		case right:
			alignments = append(alignments, extast.AlignRight)
		default:
			alignments = append(alignments, extast.AlignNone)
		}
	}
	return alignments
}

func tableRowSegments(segment text.Segment, source []byte, maxCells int, header bool) []text.Segment {
	segment = segment.TrimLeftSpace(source)
	segment = segment.TrimRightSpace(source)
	line := segment.Value(source)
	if len(line) == 0 {
		return nil
	}
	pos, limit := 0, len(line)
	if line[0] == '|' {
		pos++
	}
	if line[limit-1] == '|' {
		limit--
	}
	var cells []text.Segment
	for pos < limit && len(cells) < maxCells {
		end := pos
		for end < limit && (line[end] != '|' || end > 0 && line[end-1] == '\\') {
			end++
		}
		cell := text.NewSegment(segment.Start+pos, segment.Start+end)
		cell = cell.TrimLeftSpace(source)
		cells = append(cells, cell.TrimRightSpace(source))
		pos = end + 1
	}
	// The shared parity fixture counts the final empty field of a pipe-only
	// body row with an interior separator. A bare "|" or "||" has no cells.
	if !header && len(cells) > 0 && len(cells) < maxCells && len(bytes.Trim(line, "|")) == 0 {
		cells = append(cells, text.NewSegment(segment.Start+limit, segment.Start+limit))
	}
	return cells
}

func buildTableRow(segments []text.Segment, alignments []extast.Alignment, source []byte, pc parser.Context) *extast.TableRow {
	row := extast.NewTableRow(alignments)
	for i, alignment := range alignments {
		cell := extast.NewTableCell()
		cell.Alignment = alignment
		if i < len(segments) {
			segment := segments[i]
			cell.Lines().Append(segment)
			if positions := escapedPipePositions(segment, source); len(positions) > 0 {
				cells, _ := pc.Get(escapedPipeCellsKey).([]escapedPipeCell)
				pc.Set(escapedPipeCellsKey, append(cells, escapedPipeCell{cell, positions}))
			}
		}
		row.AppendChild(row, cell)
	}
	return row
}

func escapedPipePositions(segment text.Segment, source []byte) []int {
	line := source[segment.Start:segment.Stop]
	start := bytes.IndexByte(line, '`')
	if start < 0 {
		return nil
	}
	var positions []int
	for i := start + 1; i < len(line); i++ {
		if line[i] == '|' && line[i-1] == '\\' {
			positions = append(positions, segment.Start+i-1)
		}
	}
	return positions
}

type tableCodePipes struct{}

func (tableCodePipes) Transform(_ *ast.Document, _ text.Reader, pc parser.Context) {
	cells, _ := pc.Get(escapedPipeCellsKey).([]escapedPipeCell)
	pc.Set(escapedPipeCellsKey, nil)
	for _, entry := range cells {
		_ = ast.Walk(entry.cell, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering || node.Kind() != ast.KindCodeSpan {
				return ast.WalkContinue, nil
			}
			for child := node.FirstChild(); child != nil; {
				next := child.NextSibling()
				if part, ok := child.(*ast.Text); ok {
					unescapeTableCode(node, part, entry.positions)
				}
				child = next
			}
			return ast.WalkSkipChildren, nil
		})
	}
}

func unescapeTableCode(parent ast.Node, part *ast.Text, positions []int) {
	segment := part.Segment
	first, _ := slices.BinarySearch(positions, segment.Start)
	if first == len(positions) || positions[first] >= segment.Stop {
		return
	}
	for _, pos := range positions[first:] {
		if pos >= segment.Stop {
			break
		}
		parent.InsertBefore(parent, part, ast.NewRawTextSegment(segment.WithStop(pos)))
		segment = segment.WithStart(pos + 1)
	}
	part.Segment = segment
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

// A disabled footnote definition must not be consumed as an ordinary
// reference-link definition. Preserve it and the subsequent paragraph lines.
type footnoteReferencePolicy struct{ nesting int }

func (p footnoteReferencePolicy) Transform(node *ast.Paragraph, reader text.Reader, pc parser.Context) {
	upstream := parser.LinkReferenceParagraphTransformer
	if blockDepth(node.Parent()) >= p.nesting {
		lines := node.Lines()
		for i := 0; i < lines.Len(); i++ {
			segment := lines.At(i)
			line := bytes.TrimLeft(segment.Value(reader.Source()), " \t")
			if !bytes.HasPrefix(line, []byte("[^")) {
				continue
			}
			close := findBracketClosure(line[2:])
			if close < 1 || close+3 >= len(line) || line[close+3] != ':' || util.IsBlank(line[2:2+close]) {
				continue
			}
			if i > 0 {
				root := ast.NewDocument()
				prefix := ast.NewParagraph()
				root.AppendChild(root, prefix)
				for j := 0; j < i; j++ {
					prefix.Lines().Append(lines.At(j))
				}
				upstream.Transform(prefix, reader, pc)
				prefix.Lines().AppendAll(lines.Sliced(i, lines.Len()))
				node.SetLines(prefix.Lines())
			}
			return
		}
	}
	upstream.Transform(node, reader, pc)
}

type namedFootnotes struct {
	list    *extast.FootnoteList
	byLabel map[string]*extast.Footnote
	ordered []*extast.Footnote
}

var namedFootnotesKey = parser.NewContextKey()

type footnoteDefinitionParser struct{ parser.BlockParser }

func (footnoteDefinitionParser) Close(node ast.Node, _ text.Reader, pc parser.Context) {
	parent := node.Parent()
	notes, _ := pc.Get(namedFootnotesKey).(*namedFootnotes)
	if notes == nil {
		notes = &namedFootnotes{list: extast.NewFootnoteList(), byLabel: make(map[string]*extast.Footnote)}
		pc.Set(namedFootnotesKey, notes)
		root := parent
		for root.Parent() != nil {
			root = root.Parent()
		}
		root.AppendChild(root, notes.list)
	}
	note := node.(*extast.Footnote)
	label := string(note.Ref)
	if _, exists := notes.byLabel[label]; !exists {
		notes.byLabel[label] = note
	}
	parent.RemoveChild(parent, note)
	notes.list.AppendChild(notes.list, note)
}

type namedFootnoteParser struct{}

func (namedFootnoteParser) Trigger() []byte { return []byte{'!', '['} }

func (namedFootnoteParser) Parse(parent ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	notes, _ := pc.Get(namedFootnotesKey).(*namedFootnotes)
	if notes == nil {
		return nil
	}
	line, segment := reader.PeekLine()
	prefix := 0
	if len(line) > 0 && line[0] == '!' {
		prefix++
	}
	if !bytes.HasPrefix(line[prefix:], []byte("[^")) {
		return nil
	}
	start := prefix + 2
	close := findBracketClosure(line[start:])
	if close < 0 {
		return nil
	}
	note := notes.byLabel[string(line[start:start+close])]
	if note == nil {
		return nil
	}
	if note.Index < 0 {
		notes.ordered = append(notes.ordered, note)
		note.Index = len(notes.ordered)
	}
	reader.Advance(start + close + 1)
	if prefix != 0 {
		parent.AppendChild(parent, ast.NewTextSegment(segment.WithStop(segment.Start+1)))
	}
	return extast.NewFootnoteLink(note.Index)
}

func findBracketClosure(bs []byte) int {
	for i := 0; i < len(bs); i++ {
		switch bs[i] {
		case '\\':
			if i+1 < len(bs) && util.IsPunct(bs[i+1]) {
				i++
			}
		case ']':
			return i
		case '[':
			return -1
		}
	}
	return -1
}

type footnoteOrder struct{}

func (footnoteOrder) Transform(root *ast.Document, _ text.Reader, pc parser.Context) {
	notes, _ := pc.Get(namedFootnotesKey).(*namedFootnotes)
	if notes == nil {
		return
	}
	pc.Set(namedFootnotesKey, nil)
	notes.list.Parent().RemoveChild(notes.list.Parent(), notes.list)
	// Assignment already records reference order. Snapshot renders the
	// backlinks, so there is no need to allocate Goldmark backlink nodes.
	if len(notes.ordered) > 0 {
		list := extast.NewFootnoteList()
		for _, note := range notes.ordered {
			list.AppendChild(list, note)
		}
		list.Count = len(notes.ordered)
		root.AppendChild(root, list)
	}
}

type inlineFootnoteParser struct{ limit int }

func (inlineFootnoteParser) Trigger() []byte { return []byte{'^'} }

type inlineFootnoteEnd struct {
	line, offset, length int
}

type inlineFootnoteIndex struct {
	block ast.Node
	ends  map[int]inlineFootnoteEnd
}

var inlineFootnoteKey = parser.NewContextKey()

func (p inlineFootnoteParser) Parse(parent ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	line, segment := reader.PeekLine()
	if !bytes.HasPrefix(line, []byte("^[")) || pc.IsInLinkLabel() {
		return nil
	}
	// Index once per block so repeated unmatched openings cannot rescan
	// the remaining paragraph. Offsets account for stripped block prefixes.
	index, _ := pc.Get(inlineFootnoteKey).(inlineFootnoteIndex)
	if index.block != parent {
		index = inlineFootnoteIndex{parent, indexInlineFootnotes(parent.Lines(), reader.Source())}
		pc.Set(inlineFootnoteKey, index)
	}
	end, ok := index.ends[segment.Start+1]
	if !ok || end.length == 0 {
		return nil
	}
	if end.length > p.limit {
		panic(outputLimitExceeded{})
	}
	var literal strings.Builder
	literal.Grow(end.length)
	reader.Advance(2)
	for current, position := reader.Position(); ; current, position = reader.Position() {
		line, _ := reader.PeekLine()
		if current == end.line {
			size := end.offset - position.Start + position.Padding
			literal.Write(line[:size])
			reader.Advance(size + 1)
			return &inlineFootnote{literal: literal.String()}
		}
		literal.Write(line)
		reader.AdvanceLine()
	}
}

func indexInlineFootnotes(lines *text.Segments, source []byte) map[int]inlineFootnoteEnd {
	type opening struct {
		offset, logical int
		anonymous       bool
	}
	var stack []opening
	ends := make(map[int]inlineFootnoteEnd)
	logical := 0
	for i := 0; i < lines.Len(); i++ {
		segment := lines.At(i)
		line := source[segment.Start:segment.Stop]
		logical += segment.Padding
		for j := 0; j < len(line); j++ {
			switch line[j] {
			case '\\':
				if j+1 < len(line) && (line[j+1] == '[' || line[j+1] == ']' || line[j+1] == '\\') {
					j++
				}
			case '[':
				stack = append(stack, opening{segment.Start + j, logical + j, j > 0 && line[j-1] == '^'})
			case ']':
				if len(stack) > 0 {
					open := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					if open.anonymous {
						ends[open.offset] = inlineFootnoteEnd{i, segment.Start + j, logical + j - open.logical - 1}
					}
				}
			}
		}
		logical += len(line)
	}
	return ends
}
