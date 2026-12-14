package markdown

import (
	"bytes"
	"slices"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const hardParseDepth = 512

// A private panic stops Goldmark before it starts processing an over-deep block tree.
// Parser callbacks do not have an error return.
type parseDepthExceeded struct{}

func newParser(env *Environment) parser.Parser {
	cfg := env.config
	limit := min(cfg.MaxParseDepth, hardParseDepth)
	blocks := parser.DefaultBlockParsers()
	for i, entry := range blocks {
		blocks[i].Value = blockPolicy{
			BlockParser: entry.Value.(parser.BlockParser),
			priority:    entry.Priority, hard: limit, soft: cfg.MaxNestingLevel,
			bullets: cfg.CommonMark.UnorderedListMarkers,
		}
	}
	inlines := parser.DefaultInlineParsers()
	inlines[len(inlines)-1].Value = emphasisPolicy{cfg.CommonMark}
	paragraphs := parser.DefaultParagraphTransformers()
	if env.HasExtension(ExtensionFootnote) && cfg.MaxNestingLevel != Unlimited {
		paragraphs[0].Value = footnoteReferencePolicy{cfg.MaxNestingLevel}
	}
	p := parser.NewParser(
		parser.WithBlockParsers(blocks...),
		parser.WithInlineParsers(inlines...),
		parser.WithParagraphTransformers(paragraphs...),
	)
	markdown := goldmark.New(goldmark.WithParser(p))
	for _, item := range []struct {
		extension Extension
		goldmark  goldmark.Extender
	}{
		{ExtensionStrikethrough, extension.Strikethrough},
		{ExtensionAutolink, extension.Linkify},
		{ExtensionSmartPunct, extension.NewTypographer(extension.WithTypographicSubstitutions(map[extension.TypographicPunctuation][]byte{
			extension.LeftAngleQuote: nil, extension.RightAngleQuote: nil,
		}))},
	} {
		if env.HasExtension(item.extension) {
			item.goldmark.Extend(markdown)
		}
	}
	if env.HasExtension(ExtensionTable) {
		p.AddOptions(parser.WithParagraphTransformers(util.Prioritized(boundedTable{cfg.Table.MaxAutocompletedCells, cfg.MaxNestingLevel}, 200)),
			parser.WithASTTransformers(
				util.Prioritized(checkGoldmarkDepth{limit}, -1),
				util.Prioritized(tableCodePipes{}, 0),
			))
	}
	if env.HasExtension(ExtensionTaskList) {
		p.AddOptions(parser.WithInlineParsers(util.Prioritized(taskParser{extension.NewTaskCheckBoxParser()}, 0)))
	}
	if env.HasExtension(ExtensionFootnote) {
		p.AddOptions(
			parser.WithBlockParsers(util.Prioritized(blockPolicy{
				BlockParser: footnoteDefinitionParser{extension.NewFootnoteBlockParser()},
				priority:    footnotePriority, hard: limit, soft: cfg.MaxNestingLevel,
			}, footnotePriority)),
			parser.WithInlineParsers(util.Prioritized(namedFootnoteParser{}, 101)),
			parser.WithASTTransformers(util.Prioritized(footnoteOrder{}, 999)),
		)
		if cfg.Footnote.EnableInlineFootnotes {
			p.AddOptions(parser.WithInlineParsers(util.Prioritized(inlineFootnoteParser{cfg.MaxOutputBytes}, 102)))
		}
	}
	return p
}

func checkInputBytes(input string, limit int) error {
	if limit > 0 && len(input) > limit {
		return &Error{Kind: ErrInputTooLarge}
	}
	return nil
}

func (c *Converter) parse(input string) (document *Document, err error) {
	cfg := c.env.config
	if err := checkInputBytes(input, cfg.MaxInputBytes); err != nil {
		return nil, err
	}
	if cfg.MaxDelimitersPerLine != Unlimited {
		count := 0
		for i := 0; i < len(input); i++ {
			switch input[i] {
			case '\n', '\r':
				count = 0
			case '*', '_', '~', '\'', '"':
				count++
				if count > cfg.MaxDelimitersPerLine {
					return nil, &Error{Kind: ErrDelimiterLimitExceeded}
				}
			}
		}
	}
	defer func() {
		if reason := recover(); reason != nil {
			switch reason.(type) {
			case parseDepthExceeded:
				err = &Error{Kind: ErrNestingLimitExceeded}
			case outputLimitExceeded:
				err = &Error{Kind: ErrOutputTooLarge}
			default:
				panic(reason)
			}
		}
	}()
	source := []byte(normalizeNewlines(input))
	pc := parser.NewContext()
	root := c.parser.Parse(text.NewReader(source), parser.WithContext(pc))
	indent, _ := pc.Get(flattenedIndentKey).(map[int]int)
	return snapshot(root, source, min(cfg.MaxParseDepth, hardParseDepth), cfg.MaxOutputBytes, indent)
}

var flattenedIndentKey = parser.NewContextKey()
var customListKey = parser.NewContextKey()

// These priorities select policies for Goldmark's default block parsers.
const (
	setextPriority        = 100
	thematicBreakPriority = 200
	listPriority          = 300
	listItemPriority      = 400
	indentedCodePriority  = 500
	atxHeadingPriority    = 600
	fencedCodePriority    = 700
	blockQuotePriority    = 800
	htmlBlockPriority     = 900
	footnotePriority      = 999
)

type blockPolicy struct {
	parser.BlockParser
	priority, hard, soft int
	bullets              []rune
}

func (b blockPolicy) Trigger() []byte {
	triggers := b.BlockParser.Trigger()
	if b.priority != listPriority && b.priority != listItemPriority {
		return triggers
	}
	triggers = slices.Clone(triggers)
	for _, marker := range b.bullets {
		if marker > ' ' && marker < 0x7f && util.IsPunct(byte(marker)) && !slices.Contains(triggers, byte(marker)) {
			triggers = append(triggers, byte(marker))
		}
	}
	return triggers
}

func blockDepth(parent ast.Node) int {
	depth := 0
	for ancestor := parent; ancestor != nil && ancestor.Kind() != ast.KindDocument; ancestor = ancestor.Parent() {
		depth++
	}
	return depth
}

func (b blockPolicy) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	depth := blockDepth(parent)
	line, segment := reader.PeekLine()
	offset := pc.BlockOffset()
	if depth >= b.soft {
		switch b.priority {
		case blockQuotePriority:
			// A soft limit may hide a run of quotes from the parser. Measure it
			// here too so it cannot bypass a caller's hard parsing budget.
			if offset >= 0 {
				for _, c := range line[offset:] {
					if c == '>' {
						depth++
						if depth > b.hard {
							panic(parseDepthExceeded{})
						}
					} else if c != ' ' && c != '\t' {
						break
					}
				}
			}
			return nil, parser.NoChildren
		case listPriority:
			if offset > 0 && offset+1 < len(line) && parent.Kind() == ast.KindListItem &&
				slices.Contains(b.bullets, rune(line[offset])) && (line[offset+1] == ' ' || line[offset+1] == '\t') {
				// Preserve the residual indentation of flattened list markers.
				indent := pc.ComputeIfAbsent(flattenedIndentKey, func() any { return make(map[int]int) }).(map[int]int)
				indent[segment.Start+offset-segment.Padding] = pc.BlockIndent()
			}
			return nil, parser.NoChildren
		case setextPriority, thematicBreakPriority, indentedCodePriority, atxHeadingPriority, fencedCodePriority, htmlBlockPriority, footnotePriority:
			return nil, parser.NoChildren
		case listItemPriority: // A newly opened list can still receive its first item.
			if parent.HasChildren() {
				return nil, parser.NoChildren
			}
		}
	}
	var marker byte
	if (b.priority == listPriority || b.priority == listItemPriority) && offset >= 0 && offset < len(line) {
		marker = line[offset]
		if !util.IsNumeric(marker) {
			if !slices.Contains(b.bullets, rune(marker)) {
				return nil, parser.NoChildren
			}
			reader = withListMarker(reader, offset, marker)
		}
	}
	node, state := b.BlockParser.Open(parent, reader, pc)
	if node != nil && depth >= b.hard {
		panic(parseDepthExceeded{})
	}
	if list, ok := node.(*ast.List); ok && !list.IsOrdered() && list.Marker != marker {
		custom := pc.ComputeIfAbsent(customListKey, func() any { return make(map[*ast.List]byte) }).(map[*ast.List]byte)
		custom[list] = marker
	}
	return node, state
}

// Goldmark supports three ASCII bullets. For an additional ASCII punctuation
// marker, present it as a dash only to Goldmark's list grammar.
type listReader struct {
	text.Reader
	offset int
	marker byte
}

func withListMarker(reader text.Reader, offset int, marker byte) text.Reader {
	if marker == '-' || marker == '+' || marker == '*' {
		return reader
	}
	return listReader{Reader: reader, offset: offset, marker: marker}
}

func (r listReader) PeekLine() ([]byte, text.Segment) {
	line, segment := r.Reader.PeekLine()
	if r.offset >= 0 && r.offset < len(line) && line[r.offset] == r.marker {
		line = bytes.Clone(line)
		line[r.offset] = '-'
	}
	return line, segment
}

func (b blockPolicy) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	var list *ast.List
	switch n := node.(type) {
	case *ast.List:
		list = n
	case *ast.ListItem:
		list = n.Parent().(*ast.List)
	}
	custom, _ := pc.Get(customListKey).(map[*ast.List]byte)
	marker := custom[list]
	if marker == 0 {
		return b.BlockParser.Continue(node, reader, pc)
	}
	line, _ := reader.PeekLine()
	_, offset := util.IndentWidth(line, reader.LineOffset())
	// Goldmark compares the translated marker with the list's synthetic dash.
	// An ordinary dash at the same indentation starts a separate list.
	if offset < len(line) && line[offset] == '-' && list.LastChild() != nil {
		last := list.LastChild().(*ast.ListItem)
		width, _ := util.IndentWidth(line, reader.LineOffset())
		if width < last.Offset || last.ChildCount() == 0 {
			return parser.Close
		}
	}
	return b.BlockParser.Continue(node, withListMarker(reader, offset, marker), pc)
}

type emphasisPolicy struct{ cfg CommonMarkConfig }

func (p emphasisPolicy) Trigger() []byte { return []byte{'*', '_'} }

func (p emphasisPolicy) Parse(parent ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	cfg := p.cfg
	line, segment := reader.PeekLine()
	length := 1
	for length < len(line) && line[length] == line[0] {
		length++
	}
	enabled := (line[0] == '*' && cfg.UseAsterisk) || (line[0] == '_' && cfg.UseUnderscore)
	if enabled && ((cfg.EnableEm && cfg.EnableStrong) || (length == 1 && cfg.EnableEm) || (length == 2 && cfg.EnableStrong)) {
		return parser.NewEmphasisParser().Parse(parent, reader, pc)
	}
	reader.Advance(length)
	return ast.NewTextSegment(segment.WithStop(segment.Start + length))
}

type taskParser struct{ parser.InlineParser }

func (p taskParser) Parse(parent ast.Node, reader text.Reader, pc parser.Context) ast.Node {
	line, _ := reader.PeekLine()
	if len(line) < 5 || line[0] != '[' || line[2] != ']' ||
		(line[1] != 'x' && line[1] != 'X' && line[1] != ' ') ||
		(line[3] != ' ' && line[3] != '\t') || len(bytes.TrimSpace(line[4:])) == 0 {
		return nil
	}
	return p.InlineParser.Parse(parent, reader, pc)
}
