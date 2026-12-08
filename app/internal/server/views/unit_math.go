package views

import (
	"bytes"
	"html"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type unitMathExtension struct{}

func (unitMathExtension) Extend(markdown goldmark.Markdown) {
	markdown.Parser().AddOptions(
		parser.WithBlockParsers(util.Prioritized(unitDisplayMathParser{}, 100)),
		parser.WithInlineParsers(util.Prioritized(unitMathParser{}, 100)),
	)
	markdown.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(unitMathRenderer{}, 100),
	))
}

var kindUnitMath = ast.NewNodeKind("UnitMath")

type unitMath struct {
	ast.BaseInline
	source  string
	display bool
}

func (*unitMath) Kind() ast.NodeKind { return kindUnitMath }

func (math *unitMath) Dump(source []byte, level int) {
	ast.DumpHelper(math, source, level, nil, nil)
}

type unitMathParser struct{}

func (unitMathParser) Trigger() []byte { return []byte{'$', '\\'} }

func (unitMathParser) Parse(_ ast.Node, reader text.Reader, _ parser.Context) ast.Node {
	line, _ := reader.PeekLine()
	if len(line) == 0 {
		return nil
	}
	var opening, closing string
	var display bool
	switch {
	case bytes.HasPrefix(line, []byte("$$")):
		opening, closing, display = "$$", "$$", true
	case line[0] == '$':
		opening, closing = "$", "$"
		if len(line) == 1 || util.IsSpace(line[1]) {
			return nil
		}
	case bytes.HasPrefix(line, []byte(`\[`)):
		opening, closing, display = `\[`, `\]`, true
	case bytes.HasPrefix(line, []byte(`\(`)):
		opening, closing = `\(`, `\)`
	default:
		return nil
	}

	var source bytes.Buffer
	startLine, start := reader.Position()
	offset := len(opening)
	for line != nil {
		for index := offset; index < len(line); index++ {
			if bytes.HasPrefix(line[index:], []byte(closing)) {
				end := index + len(closing)
				if closing == "$" && (index == offset || util.IsSpace(line[index-1]) ||
					(end < len(line) && line[end] >= '0' && line[end] <= '9')) {
					return nil
				}
				source.Write(line[offset:index])
				if len(bytes.TrimSpace(source.Bytes())) == 0 {
					return nil
				}
				reader.Advance(end)
				return &unitMath{source: source.String(), display: display}
			}
			if line[index] == '\\' {
				if opening[0] == '\\' && bytes.HasPrefix(line[index:], []byte(opening)) {
					return nil
				}
				index++
				continue
			}
			// A dollar in a Markdown code span cannot close inline math.
			if closing == "$" && line[index] == '`' {
				rest := line[index+1:]
				if end := bytes.IndexByte(rest, '`'); end >= 0 && bytes.IndexByte(rest[:end], '$') >= 0 {
					return nil
				}
			}
		}
		if !display {
			return nil
		}
		source.Write(line[offset:])
		reader.AdvanceLine()
		line, _ = reader.PeekLine()
		offset = 0
	}
	if opening == "$$" {
		// Treat an unmatched double delimiter as one token.
		reader.SetPosition(startLine, start)
		reader.Advance(len(opening))
		return ast.NewTextSegment(start.WithStop(start.Start + len(opening)))
	}
	return nil
}

type unitMathRenderer struct{}

func (unitMathRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindUnitMath, renderUnitMath)
	reg.Register(kindUnitDisplayMath, renderUnitDisplayMath)
}

func renderUnitMath(writer util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		math := node.(*unitMath)
		mode := "inline"
		if math.display {
			mode = "display"
		}
		return writeUnitMath(writer, "span", mode, math.source)
	}
	return ast.WalkContinue, nil
}

func writeUnitMath(writer util.BufWriter, tag, mode, source string) (ast.WalkStatus, error) {
	_, err := writer.WriteString("<" + tag + ` data-unit-math="` + mode + `">` + html.EscapeString(source) + "</" + tag + ">")
	return ast.WalkContinue, err
}
