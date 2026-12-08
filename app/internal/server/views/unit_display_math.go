package views

import (
	"bytes"
	"html"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var kindUnitDisplayMath = ast.NewNodeKind("UnitDisplayMath")

type unitDisplayMath struct {
	ast.BaseBlock
	source  strings.Builder
	closing string
	closed  bool
}

func (*unitDisplayMath) Kind() ast.NodeKind { return kindUnitDisplayMath }
func (*unitDisplayMath) IsRaw() bool        { return true }

func (math *unitDisplayMath) Dump(source []byte, level int) {
	ast.DumpHelper(math, source, level, nil, nil)
}

type unitDisplayMathParser struct{}

func (unitDisplayMathParser) Trigger() []byte { return []byte{'$', '\\'} }

func (unitDisplayMathParser) Open(_ ast.Node, reader text.Reader, context parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	start := context.BlockOffset()
	if start < 0 {
		return nil, parser.NoChildren
	}
	formula := line[start:]
	var closing string
	switch {
	case bytes.HasPrefix(formula, []byte("$$")):
		closing = "$$"
	case bytes.HasPrefix(formula, []byte(`\[`)):
		closing = `\]`
	default:
		return nil, parser.NoChildren
	}

	formula = formula[2:]
	// Only claim a block if it closes before the next blank line. Otherwise the
	// inline parser or ordinary Markdown should handle the opening delimiter.
	if !hasDisplayMathBlockEnd(formula, reader.Source()[segment.Stop:], closing) {
		return nil, parser.NoChildren
	}
	math := &unitDisplayMath{closing: closing}
	math.appendLine(formula)
	reader.Advance(len(bytes.TrimRight(line, "\r\n")))
	return math, parser.NoChildren
}

func (unitDisplayMathParser) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	math := node.(*unitDisplayMath)
	if math.closed {
		return parser.Close
	}
	line, _ := reader.PeekLine()
	math.appendLine(line)
	reader.Advance(len(bytes.TrimRight(line, "\r\n")))
	return parser.Continue | parser.NoChildren
}

func (unitDisplayMathParser) Close(ast.Node, text.Reader, parser.Context) {}
func (unitDisplayMathParser) CanInterruptParagraph() bool                 { return true }
func (unitDisplayMathParser) CanAcceptIndentedLine() bool                 { return false }

func (math *unitDisplayMath) appendLine(line []byte) {
	if end := displayMathEnd(line, math.closing); end >= 0 {
		math.source.Write(line[:end])
		math.closed = true
		return
	}
	math.source.Write(line)
}

func hasDisplayMathBlockEnd(first, rest []byte, closing string) bool {
	if end := displayMathEnd(first, closing); end >= 0 {
		return len(bytes.TrimSpace(first[:end])) > 0 && util.IsBlank(first[end+len(closing):])
	}
	for len(rest) > 0 {
		line, remaining, _ := bytes.Cut(rest, []byte("\n"))
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 || bytes.HasPrefix(trimmed, []byte(`\[`)) ||
			bytes.HasPrefix(trimmed, []byte("```")) || bytes.HasPrefix(trimmed, []byte("~~~")) {
			return false
		}
		if end := displayMathEnd(line, closing); end >= 0 {
			return util.IsBlank(line[end+len(closing):])
		}
		rest = remaining
	}
	return false
}

func displayMathEnd(line []byte, closing string) int {
	for index := 0; index < len(line); index++ {
		if bytes.HasPrefix(line[index:], []byte(closing)) {
			return index
		}
		if line[index] == '\\' {
			index++
		}
	}
	return -1
}

func renderUnitDisplayMath(writer util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	math := node.(*unitDisplayMath)
	if !math.closed {
		// A containing Markdown block can end before the delimiter found in
		// the source lookahead.
		opening := "$$"
		if math.closing == `\]` {
			opening = `\[`
		}
		_, err := writer.WriteString("<p>" + html.EscapeString(opening+math.source.String()) + "</p>")
		return ast.WalkContinue, err
	}
	return writeUnitMath(writer, "div", "display", math.source.String())
}
