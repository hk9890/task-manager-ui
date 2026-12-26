package web

import (
	"bytes"
	"html/template"
	"net/url"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extensionast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
)

// issueMarkdown is GitHub Flavored Markdown for text that nobody checked. What
// goldmark leaves out of the page without a sign, it shows as escaped text: an
// agent reads the whole source, so the operator must see it too. One limit is
// left: a character that displaytext keeps and a browser does not draw, such as
// a joiner or a variation selector, stays without a sign.
var issueMarkdown = goldmark.New(
	goldmark.WithExtensions(
		extension.Linkify,
		extension.Strikethrough,
		extension.TaskList,
		// The default is a style attribute, which the policy blocks.
		extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
	),
	goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(longRows{}, 1000))),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(visibleSource{}, 100))),
)

// maxMarkdownBytes is the longest text that is drawn as Markdown. The time of
// goldmark grows with the square of a run of markers such as "![a](", and
// nothing can stop it once it runs. The worst known text of this size takes 1
// to 2 seconds.
const maxMarkdownBytes = 64 << 10

// maxTableCells is the most cells that the lines of a text can make. A short
// row is filled up to the width of the header, so a text below
// maxMarkdownBytes can make more than 100 million cells.
const maxTableCells = 100_000

// maxLinkBytes is the most bytes of addresses and titles that the links of a
// text can draw. Each use of a reference such as "[a]" draws the whole address
// again, so a text below maxMarkdownBytes can draw hundreds of megabytes.
const maxLinkBytes = 1 << 20

// deepNesting is a line that opens 100 quotes and lists in each other. The
// parser visits all of them again for each blank line that follows, so 36 KB
// can take 7 seconds.
var deepNesting = regexp.MustCompile(`(?m)^(?:[ \t]*(?:>|(?:[-+*]|\d{1,9}[.)])[ \t])){100}`)

// plainReason is why source is drawn as plain text, or "" for Markdown.
func plainReason(source string) string {
	switch {
	case len(source) > maxMarkdownBytes:
		return "Shown as plain text, because it is longer than 64 KB."
	case deepNesting.MatchString(source):
		return "Shown as plain text, because a line has 100 or more quotes or lists in each other."
	case mostTableCells(source) > maxTableCells:
		return "Shown as plain text, because its lines can make a table of more than 100,000 cells."
	}
	return ""
}

// mostTableCells is the size of the table with a row for each line and the
// columns of the line with the most "|".
func mostTableCells(source string) int {
	lines, columns := 0, 0
	for line := range strings.Lines(source) {
		lines++
		columns = max(columns, strings.Count(line, "|")+1)
	}
	return lines * columns
}

// linkBytes is the length of all addresses and titles that document draws.
func linkBytes(document ast.Node) int {
	total := 0
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch node := node.(type) {
			case *ast.Link:
				total += len(node.Destination) + len(node.Title)
			case *ast.Image:
				total += len(node.Destination) + len(node.Title)
			}
		}
		return ast.WalkContinue, nil
	})
	return total
}

// renderMarkdown is source as HTML. Nothing in it is HTML of its author.
func renderMarkdown(source string) template.HTML {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	reason := plainReason(source)
	var document ast.Node
	if reason == "" {
		document = issueMarkdown.Parser().Parse(text.NewReader([]byte(source)))
		if linkBytes(document) > maxLinkBytes {
			reason = "Shown as plain text, because its links repeat more than 1 MB of addresses and titles."
		}
	}
	if reason != "" {
		// The source is cleaned and not the output: escaped, it can be six
		// times as long.
		plain := util.EscapeHTML([]byte(cleanLines(source)))
		return template.HTML(`<p class="code-info">` + reason + "</p>\n" + `<pre class="source">` + string(plain) + "</pre>\n")
	}
	var out bytes.Buffer
	// Only the writer can fail, and a buffer does not.
	_ = issueMarkdown.Renderer().Render(&out, []byte(source), document)
	// The output is cleaned and not the source, because a character reference
	// such as &#x202e; becomes its character on the way.
	return template.HTML(cleanLines(out.String()))
}

// cleanLines is displaytext.Lines, but a tab stays: it indents code.
func cleanLines(s string) string {
	parts := strings.Split(s, "\t")
	for i, part := range parts {
		parts[i] = displaytext.Lines(part)
	}
	return strings.Join(parts, "\t")
}

// longRows puts the cells that a table row has beyond the header, which the
// parser drops, into the last cell of the row.
type longRows struct{}

func (longRows) Transform(document *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || node.Kind() != extensionast.KindTableRow {
			return ast.WalkContinue, nil
		}
		last := node.LastChild()
		if last == nil || last.Lines().Len() == 0 {
			return ast.WalkSkipChildren, nil
		}
		rest, _, _ := bytes.Cut(source[last.Lines().At(0).Stop:], []byte("\n"))
		if rest = bytes.Trim(rest, " \t\r|"); len(rest) > 0 {
			extra := ast.NewString(append([]byte(" | "), rest...))
			extra.SetRaw(true)
			last.AppendChild(last, extra)
		}
		return ast.WalkSkipChildren, nil
	})
}

// visibleSource draws the nodes that goldmark hides or makes active.
type visibleSource struct{}

func (visibleSource) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindRawHTML, renderRawHTML)
	reg.Register(ast.KindHTMLBlock, renderHTMLBlock)
	reg.Register(ast.KindLinkReferenceDefinition, renderReferenceDefinition)
	reg.Register(ast.KindFencedCodeBlock, renderFencedCode)
	reg.Register(ast.KindAutoLink, renderAutoLink)
	reg.Register(ast.KindLink, renderLink)
	reg.Register(ast.KindImage, renderImage)
}

func writeEscaped(w util.BufWriter, text []byte) { _, _ = w.Write(util.EscapeHTML(text)) }

func renderRawHTML(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		writeEscaped(w, node.(*ast.RawHTML).Segments.Value(source))
	}
	return ast.WalkSkipChildren, nil
}

func writeSource(w util.BufWriter, text []byte) {
	_, _ = w.WriteString(`<pre class="source">`)
	writeEscaped(w, text)
	_, _ = w.WriteString("</pre>\n")
}

func renderHTMLBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		block := node.(*ast.HTMLBlock)
		html := block.Lines().Value(source)
		if block.HasClosure() {
			html = append(html, block.ClosureLine.Value(source)...)
		}
		writeSource(w, html)
	}
	return ast.WalkContinue, nil
}

// renderReferenceDefinition shows a line such as "[//]: # (text)", which is
// the usual way to write a comment in Markdown.
func renderReferenceDefinition(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		writeSource(w, node.Lines().Value(source))
	}
	return ast.WalkContinue, nil
}

func renderFencedCode(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		if info := node.(*ast.FencedCodeBlock).Info; info != nil {
			_, _ = w.WriteString(`<p class="code-info">`)
			writeEscaped(w, info.Segment.Value(source))
			_, _ = w.WriteString("</p>\n")
		}
		_, _ = w.WriteString("<pre><code>")
		writeEscaped(w, node.Lines().Value(source))
		_, _ = w.WriteString("</code></pre>\n")
	}
	return ast.WalkContinue, nil
}

// linkTarget is destination as the target of a link, or "" when a click must
// not open it: another scheme can run code or start a program, and a relative
// path leads nowhere on this server.
func linkTarget(destination []byte) string {
	target := string(util.URLEscape(destination, true))
	parsed, err := url.Parse(target)
	if err != nil {
		return ""
	}
	switch parsed.Scheme {
	case "http", "https", "mailto":
		return target
	}
	return ""
}

// inLink reports whether node is in a link or in an image, which is drawn as
// a link. HTML has no link in a link.
func inLink(node ast.Node) bool {
	for parent := node.Parent(); parent != nil; parent = parent.Parent() {
		if parent.Kind() == ast.KindLink || parent.Kind() == ast.KindImage {
			return true
		}
	}
	return false
}

func openLink(w util.BufWriter, target string) {
	_, _ = w.WriteString(`<a href="`)
	writeEscaped(w, []byte(target))
	_, _ = w.WriteString(`">`)
}

func renderAutoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	link := node.(*ast.AutoLink)
	destination := link.URL(source)
	if link.AutoLinkType == ast.AutoLinkEmail && !bytes.HasPrefix(bytes.ToLower(destination), []byte("mailto:")) {
		destination = append([]byte("mailto:"), destination...)
	}
	target := linkTarget(destination)
	if inLink(node) {
		target = ""
	}
	if target != "" {
		openLink(w, target)
	}
	writeEscaped(w, link.Label(source))
	if target != "" {
		_, _ = w.WriteString("</a>")
	}
	return ast.WalkContinue, nil
}

func renderLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	link := node.(*ast.Link)
	writeLinkEdge(w, source, node, link.Destination, link.Title, entering)
	return ast.WalkContinue, nil
}

// renderImage draws an image as a link to it: a page loads nothing from the
// network.
func renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	image := node.(*ast.Image)
	if entering {
		_, _ = w.WriteString("Image: ")
	}
	writeLinkEdge(w, source, node, image.Destination, image.Title, entering)
	return ast.WalkContinue, nil
}

// hasVisibleText reports whether the text of the link or image node draws
// anything: a blank or a zero-width character leaves nothing to see or click.
func hasVisibleText(link ast.Node, source []byte) bool {
	visible := false
	_ = ast.Walk(link, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		switch node := node.(type) {
		case *ast.Text:
			text := util.ResolveEntityNames(util.ResolveNumericReferences(node.Value(source)))
			visible = visible || displaytext.Visible(displaytext.OneLine(string(text)))
		case *ast.RawHTML, *ast.AutoLink:
			visible = true
		case *ast.Image:
			// An image in a link starts with a word of its own.
			visible = visible || ast.Node(node) != link
		}
		if visible {
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return visible
}

// writeLinkEdge writes what stands before and after the text of a link. A
// destination that is no target, and a title, stand after it as text. The
// destination is the text of a link whose own text draws nothing.
func writeLinkEdge(w util.BufWriter, source []byte, node ast.Node, destination, title []byte, entering bool) {
	target := linkTarget(destination)
	if inLink(node) {
		target = ""
	}
	if entering {
		if target != "" {
			openLink(w, target)
		}
		if !hasVisibleText(node, source) {
			writeEscaped(w, destination)
		}
		return
	}
	hidden := [][]byte{title}
	if target != "" {
		_, _ = w.WriteString("</a>")
	} else {
		hidden = [][]byte{destination, title}
	}
	for _, text := range hidden {
		if len(text) > 0 {
			_, _ = w.WriteString(" (")
			writeEscaped(w, text)
			_, _ = w.WriteString(")")
		}
	}
}
