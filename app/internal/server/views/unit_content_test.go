package views

import (
	"strings"
	"testing"
)

func TestRenderUnitContentRendersMarkdownAndMarksMath(t *testing.T) {
	rendered := string(RenderUnitContent("# Heading\n\nUse **energy**: $E = mc^2$.\n"))

	for _, expected := range []string{"<h1>Heading</h1>", "<strong>energy</strong>", `<span data-unit-math="inline">E = mc^2</span>`} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("rendered content does not contain %q: %s", expected, rendered)
		}
	}
}

func TestRenderUnitContentPreservesLaTeX(t *testing.T) {
	source := `Take $a_i^*$ and compare it with $\hat a_i$.

The **mean loss** is:

$$L(\theta)=\frac{1}{N}\sum_{i=1}^{N}\|\hat a_i-a_i^*\|^2.$$

Use \(x < y\) and \[
\begin{aligned}
a &= b \\
c &= d
\end{aligned}
\]
`
	rendered := string(RenderUnitContent(source))
	for _, expected := range []string{
		`<p>Take <span data-unit-math="inline">a_i^*</span> and compare it with <span data-unit-math="inline">\hat a_i</span>.</p>`,
		`<p>The <strong>mean loss</strong> is:</p>`,
		`<div data-unit-math="display">L(\theta)=\frac{1}{N}\sum_{i=1}^{N}\|\hat a_i-a_i^*\|^2.</div>`,
		`<span data-unit-math="inline">x &lt; y</span>`,
		`<span data-unit-math="display">
\begin{aligned}
a &amp;= b \\
c &amp;= d
\end{aligned}
</span>`,
	} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("rendered content does not contain %q: %s", expected, rendered)
		}
	}
}

func TestRenderUnitContentLeavesNonMathAlone(t *testing.T) {
	source := "Prices run from $5 to $10. Escaped: \\$x\\$. In code: `$y$`.\n\n" +
		"```\n$$z$$\n```\n\nUnclosed: $$u$\n\nValid: $a$$b$."
	rendered := string(RenderUnitContent(source))
	if strings.Count(rendered, "data-unit-math=") != 2 ||
		!strings.Contains(rendered, `<span data-unit-math="inline">a</span><span data-unit-math="inline">b</span>`) {
		t.Fatalf("only the two adjacent formulas should render as math: %s", rendered)
	}
	for _, expected := range []string{"$5 to $10", "$x$", "<code>$y$</code>", "$$z$$", "$$u$"} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("rendered content does not contain %q: %s", expected, rendered)
		}
	}
}

func TestRenderUnitContentPreservesMultilineMatrixEquation(t *testing.T) {
	const equation = `\begin{pmatrix}1&2\\3&4\end{pmatrix}
\begin{pmatrix}5\\6\end{pmatrix}
=
\begin{pmatrix}17\\39\end{pmatrix}.`
	source := "For example,\n\n$$" + equation + "$$\n\nThe first entry is $1\\cdot5+2\\cdot6=17$.\n\nOrder matters\n=\n"
	rendered := string(RenderUnitContent(source))
	for _, expected := range []string{
		`<div data-unit-math="display">` + strings.ReplaceAll(equation, "&", "&amp;") + "</div>",
		`<p>The first entry is <span data-unit-math="inline">1\cdot5+2\cdot6=17</span>.</p>`,
		"<h1>Order matters</h1>",
	} {
		if !strings.Contains(rendered, expected) {
			t.Errorf("rendered content does not contain %q: %s", expected, rendered)
		}
	}
}

func TestRenderUnitContentPreservesDisplayMathInBlockquote(t *testing.T) {
	rendered := string(RenderUnitContent("> \\[a\n> =\n> b\\]\n\nOutside.\n"))
	if !strings.Contains(rendered, "<blockquote>\n<div data-unit-math=\"display\">a\n=\nb</div>") ||
		!strings.Contains(rendered, "<p>Outside.</p>") {
		t.Fatalf("quoted formula or following paragraph rendered incorrectly: %s", rendered)
	}
}

func TestRenderUnitContentRejectsRawHTML(t *testing.T) {
	rendered := string(RenderUnitContent(`<script>alert("xss")</script>

[unsafe](javascript:alert(1))`))

	if strings.Contains(rendered, "<script>") || strings.Contains(rendered, `href="javascript:`) {
		t.Fatalf("unsafe HTML survived Markdown rendering: %s", rendered)
	}
}

func TestRenderUnitContentIsolatesIframes(t *testing.T) {
	rendered := string(RenderUnitContent(`<iframe title="Counter" srcdoc="&lt;style&gt;button{color:red}&lt;/style&gt;&lt;button onclick=&quot;this.textContent='Done'&quot;&gt;Try&lt;/button&gt;"></iframe>`))

	for _, expected := range []string{
		`class="unit-visualization"`,
		`sandbox="allow-scripts"`,
		`title="Counter"`,
		`default-src &#39;none&#39;`,
		`onclick=&#34;this.textContent=&#39;Done&#39;&#34;`,
	} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("visualization does not contain %q: %s", expected, rendered)
		}
	}
	if strings.Contains(rendered, "<button") {
		t.Fatalf("visualization escaped its iframe: %s", rendered)
	}
}

func TestRenderUnitContentAllowsYouTubeEmbed(t *testing.T) {
	rendered := string(RenderUnitContent(`<iframe title="A useful explanation" src="https://www.youtube-nocookie.com/embed/aircAruvnKk"></iframe>`))

	for _, expected := range []string{
		`class="unit-visualization unit-visualization--video"`,
		`src="https://www.youtube-nocookie.com/embed/aircAruvnKk"`,
		`sandbox="allow-scripts allow-same-origin allow-presentation"`,
		`allowfullscreen`,
	} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("YouTube embed does not contain %q: %s", expected, rendered)
		}
	}
}

func TestRenderUnitContentRejectsUnsupportedIframeSource(t *testing.T) {
	rendered := string(RenderUnitContent(`<iframe src="https://example.com"></iframe>`))

	if strings.Contains(rendered, "https://example.com") || !strings.Contains(rendered, "source is not supported") {
		t.Fatalf("external iframe was not rejected: %s", rendered)
	}
}
