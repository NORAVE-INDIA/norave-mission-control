package site

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Shopper facing texts are Markdown (S6f). The store renders them with react-markdown under the same allow
// list (store frontend src/lib/markdown.ts and components/shared/markdown.tsx), and Mission Control's preview
// uses the same rules (frontend src/lib/markdown.ts). Change all three together.
//
//   - a line (eyebrow, headline): bold and italic only;
//   - a text (home body, footer note): paragraphs, bold, italic, links and lists;
//   - a document (the Document section, for Privacy and Terms): a text plus headings of the second and third
//     level (## and ###). A first level heading is refused: the section's own title is the page's only one.
//
// Pasted HTML is never rendered: the store shows it as the characters typed, so it is allowed and counted.

type mdKind int

const (
	mdLine mdKind = iota
	mdText
	mdDoc
)

// mdLink is a link inside a text that leads to a page on this store, checked before publishing.
type mdLink struct {
	Label string
	Href  string
}

// mdResult is what a Markdown text holds: the letters a shopper reads, its store links, and what is wrong
// with it in plain words ("" when nothing is).
type mdResult struct {
	visible int
	links   []mdLink
	problem string
}

var md = goldmark.New()

// markdownHref says whether a Markdown link may lead there: a store page, an https address or one email address.
func markdownHref(href string) bool {
	if rest, ok := strings.CutPrefix(strings.ToLower(href), "mailto:"); ok {
		at := strings.IndexByte(rest, '@')
		return at > 0 && at < len(rest)-1 && !strings.ContainsAny(rest, "?&/ ,;<>")
	}
	return validLink(href)
}

// what names a construct that a field cannot hold, as the owner sees it in the editor.
func what(n ast.Node, kind mdKind) string {
	switch v := n.(type) {
	case *ast.Heading:
		if kind == mdDoc {
			switch v.Level {
			case 2, 3:
				return ""
			case 1:
				return "page title (a line starting with a single #). Start each part with ## instead"
			}
			return "small heading (#### or more). Use ### for the smallest heading"
		}
		return "heading (a line starting with #)"
	case *ast.Image:
		return "picture (pictures go in the media library)"
	case *ast.CodeSpan, *ast.CodeBlock, *ast.FencedCodeBlock:
		return "code (text between backticks or indented by four spaces)"
	case *ast.Blockquote:
		return "quote (a line starting with >)"
	case *ast.ThematicBreak:
		return "divider (a line of only stars or dashes)"
	}
	if kind == mdLine {
		switch n.(type) {
		case *ast.Link, *ast.AutoLink:
			return "link"
		case *ast.List, *ast.ListItem:
			return "list (a line starting with a dash or a number)"
		case *ast.HTMLBlock:
			return "HTML"
		}
	}
	return ""
}

func checkMarkdown(src string, kind mdKind) mdResult {
	source := []byte(src)
	doc := md.Parser().Parse(text.NewReader(source))
	var out mdResult
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || out.problem != "" {
			return ast.WalkContinue, nil
		}
		if name := what(n, kind); name != "" {
			switch kind {
			case mdLine:
				out.problem = "This line can use bold and italic only. Take out the " + name + "."
			case mdDoc:
				out.problem = "This page can use headings (## and ###), bold, italic, links and lists. Take out the " + name + "."
			default:
				out.problem = "This text can use bold, italic, links and lists. Take out the " + name + "."
			}
			return ast.WalkStop, nil
		}
		switch v := n.(type) {
		case *ast.Text:
			out.visible += utf8.RuneCount(v.Value(source))
		case *ast.String:
			out.visible += utf8.RuneCount(v.Value)
		case *ast.RawHTML:
			for i := 0; i < v.Segments.Len(); i++ {
				seg := v.Segments.At(i)
				out.visible += utf8.RuneCount(seg.Value(source))
			}
		case *ast.HTMLBlock:
			for i := 0; i < v.Lines().Len(); i++ {
				seg := v.Lines().At(i)
				out.visible += utf8.RuneCount([]byte(strings.TrimRight(string(seg.Value(source)), "\r\n")))
			}
		case *ast.AutoLink:
			href := string(v.URL(source))
			if v.AutoLinkType == ast.AutoLinkEmail {
				href = "mailto:" + href
			}
			if !markdownHref(href) {
				out.problem = linkProblem
				return ast.WalkStop, nil
			}
			out.visible += utf8.RuneCount(v.Label(source))
		case *ast.Link:
			href := string(v.Destination)
			if !markdownHref(href) {
				out.problem = linkProblem
				return ast.WalkStop, nil
			}
			if strings.HasPrefix(href, "/") {
				out.links = append(out.links, mdLink{Label: plainOf(v, source), Href: href})
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

const linkProblem = "A link in this text goes somewhere the store cannot link to. Use a page on this store like /products, an address starting with https:// or an email address."

// plainOf is the words inside a node, for naming a link in a message.
func plainOf(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := c.(type) {
		case *ast.Text:
			b.Write(v.Value(source))
		case *ast.String:
			b.Write(v.Value)
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// markdownLinks are the store links in a saved text, for the check before publishing. A text that no longer
// passes the rules has none (it cannot be saved like that anyway).
func markdownLinks(src string) []mdLink {
	if src == "" {
		return nil
	}
	// The document rules allow everything a text does plus headings, so links in any saved text are found.
	return checkMarkdown(src, mdDoc).links
}

// rawFactor bounds the stored text: the limit counts the letters a shopper reads, and the Markdown around them
// (marks, link addresses) may make the stored text up to this many times longer.
const rawFactor = 4

// markdownField checks one Markdown field and returns its plain message, or "" when it is fine.
func markdownField(v string, kind mdKind, label string, max int) string {
	tooLong := fmt.Sprintf("Keep the %s to %d characters or fewer.", label, max)
	if utf8.RuneCountInString(v) > max*rawFactor {
		return tooLong
	}
	r := checkMarkdown(v, kind)
	switch {
	case r.problem != "":
		return r.problem
	case r.visible > max:
		return fmt.Sprintf("%s This is %d.", tooLong, r.visible)
	}
	return ""
}

// CheckEmailMarkdown checks the body of an email written elsewhere (a campaign's, 15d) by the same rules as the
// customer emails: bold, italic, links to store pages, https or mail, lists, at most max visible letters. "" is fine.
func CheckEmailMarkdown(body string, max int) string {
	return markdownField(body, mdText, "email", max)
}
