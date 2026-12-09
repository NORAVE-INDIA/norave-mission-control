package mail

import (
	"html"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var customerMD = goldmark.New()

// A short tree of the only shapes an email can hold. Both outputs are written from it, so they cannot differ.
type inline struct {
	kind byte // 't' text, 'b' line break, 's' bold, 'e' italic, 'a' link, 'g' words with no mark
	text string
	href string
	kids []inline
}

type block struct {
	kind    byte // 'p' paragraph, 'l' list
	inl     []inline
	ordered bool
	start   int
	items   [][]block
}

// DetailInAddress says whether protected wording puts a detail inside the address of a link, which a save
// refuses: the address must not depend on who the email is for.
func DetailInAddress(protected string) bool {
	source := []byte(protected)
	doc := customerMD.Parser().Parse(text.NewReader(source))
	found := false
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || found {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Link:
			found = HasPrivate(string(v.Destination))
		case *ast.AutoLink:
			found = HasPrivate(string(v.URL(source)))
		}
		return ast.WalkContinue, nil
	})
	return found
}

// RenderCustomer writes the email. It does not trust its input: it is safe even when no check ran before.
func RenderCustomer(in CustomerInput) CustomerOutput {
	vals := values(in.Details)
	subject := subjectOf(in.Subject, in.Details, vals)
	source := []byte(Protect(in.Body, names(in.Details)))
	doc := customerMD.Parser().Parse(text.NewReader(source))
	c := converter{src: source, vals: vals, store: strings.TrimRight(in.StoreURL, "/")}
	blocks := c.blocks(doc)
	card := cleanCard(in.Card)
	return CustomerOutput{
		Subject: subject,
		HTML:    customerHTML(subject, blocks, card, in.Brand, in.ContactEmail),
		Text:    customerText(blocks, card, in.Brand, in.ContactEmail),
	}
}

// cleanCard trusts nothing on the card either: its words are cleaned like details, and the button only stays
// when its address is a plain web address.
func cleanCard(in *CodeCard) *CodeCard {
	if in == nil || strings.TrimSpace(in.Code) == "" {
		return nil
	}
	c := CodeCard{
		Label: CleanDetail(in.Label, 40), Code: CleanDetail(in.Code, 40), Offer: CleanDetail(in.Offer, 120),
		Note: CleanDetail(in.Note, 200), Button: CleanDetail(in.Button, 40),
	}
	if u, err := url.Parse(in.Href); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil && c.Button != "" {
		c.Href = u.String()
	}
	return &c
}

// cardAt is where the card sits among the paragraphs: after the greeting and the opening line, like a letter.
const cardAt = 2

type converter struct {
	src   []byte
	vals  []string
	store string
}

func (c converter) blocks(parent ast.Node) []block {
	var out []block
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch v := n.(type) {
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
			if b := (block{kind: 'p', inl: c.inlines(n)}); !emptyInline(b.inl) {
				out = append(out, b)
			}
		case *ast.List:
			l := block{kind: 'l', ordered: v.IsOrdered(), start: v.Start}
			for it := v.FirstChild(); it != nil; it = it.NextSibling() {
				l.items = append(l.items, c.blocks(it))
			}
			out = append(out, l)
		case *ast.Blockquote, *ast.ListItem:
			out = append(out, c.blocks(n)...)
		default: // code, pasted HTML and anything else: the characters typed
			var b strings.Builder
			for i := 0; i < n.Lines().Len(); i++ {
				seg := n.Lines().At(i)
				b.Write(seg.Value(c.src))
			}
			if s := strings.TrimRight(b.String(), "\r\n"); strings.TrimSpace(s) != "" {
				out = append(out, block{kind: 'p', inl: c.lines(resolve(s, c.vals))})
			}
		}
	}
	return out
}

// lines turns typed text with line breaks into inline pieces.
func (c converter) lines(s string) []inline {
	var out []inline
	for i, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if i > 0 {
			out = append(out, inline{kind: 'b'})
		}
		out = append(out, inline{kind: 't', text: l})
	}
	return out
}

func emptyInline(in []inline) bool {
	for _, i := range in {
		switch i.kind {
		case 't':
			if strings.TrimSpace(i.text) != "" {
				return false
			}
		case 'b':
		default:
			if !emptyInline(i.kids) {
				return false
			}
		}
	}
	return true
}

// inlines reads the inline children of n. Neighbouring text is joined before the values go in, so the space
// rule works across the pieces Markdown splits a line into.
func (c converter) inlines(n ast.Node) []inline {
	var out []inline
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, inline{kind: 't', text: resolve(buf.String(), c.vals)})
			buf.Reset()
		}
	}
	for ch := n.FirstChild(); ch != nil; ch = ch.NextSibling() {
		switch v := ch.(type) {
		case *ast.Text:
			buf.Write(v.Value(c.src))
			if v.HardLineBreak() || v.SoftLineBreak() {
				flush()
				out = append(out, inline{kind: 'b'}) // a new line in the wording is a new line in the email
			}
		case *ast.String:
			buf.Write(v.Value)
		case *ast.RawHTML:
			for i := 0; i < v.Segments.Len(); i++ {
				seg := v.Segments.At(i)
				buf.Write(seg.Value(c.src))
			}
		case *ast.Emphasis:
			flush()
			kind := byte('e')
			if v.Level >= 2 {
				kind = 's'
			}
			out = append(out, inline{kind: kind, kids: c.inlines(v)})
		case *ast.Link:
			flush()
			out = append(out, c.link(string(v.Destination), c.inlines(v)))
		case *ast.AutoLink:
			flush()
			label := string(v.Label(c.src))
			href := string(v.URL(c.src))
			if v.AutoLinkType == ast.AutoLinkEmail {
				href = "mailto:" + href
			}
			out = append(out, c.link(href, []inline{{kind: 't', text: resolve(label, c.vals)}}))
		default: // pictures, code and the like: what they hold, as plain text
			flush()
			out = append(out, c.inlines(ch)...)
		}
	}
	flush()
	return out
}

// link is a link when its address is one the email may carry, else just its words.
func (c converter) link(dest string, kids []inline) inline {
	if href, ok := c.href(dest); ok {
		return inline{kind: 'a', href: href, kids: kids}
	}
	return inline{kind: 'g', kids: kids}
}

// href accepts a store path (made absolute), an https address or one email address. A detail inside never does.
func (c converter) href(dest string) (string, bool) {
	if dest == "" || len(dest) > 300 || HasPrivate(dest) || strings.ContainsAny(dest, " \\<>\"'") {
		return "", false
	}
	for _, r := range dest {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	lower := strings.ToLower(dest)
	switch {
	case strings.HasPrefix(lower, "mailto:"):
		rest := dest[len("mailto:"):]
		at := strings.IndexByte(rest, '@')
		if at > 0 && at < len(rest)-1 && !strings.ContainsAny(rest, "?&/ ,;<>") {
			return dest, true
		}
	case strings.HasPrefix(dest, "//"):
	case strings.HasPrefix(dest, "/"):
		if c.store != "" {
			return c.store + dest, true
		}
	case strings.HasPrefix(lower, "https://"):
		if u, err := url.Parse(dest); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil {
			return dest, true
		}
	}
	return "", false
}

// ---- HTML ----------------------------------------------------------------------------------------------

// The house look is the new store's (store frontend src/v2/palette.ts): Reel's warm paper, Maison's ink words, a
// white sheet with the store's round corners, the serif for the greeting, the signature and the code, spaced
// capitals for labels, the ink pill for the button. Inline styles only: no web fonts, no classes, no pictures, no
// scripts, and the email asks mail apps to keep it light. A mail app without the house serif shows Georgia.
const (
	fontSerif = "'Cormorant Garamond', Gelasio, Georgia, 'Times New Roman', serif"
	// fontWordmark is the logo's face, Gelasio, as the store's Wordmark; never the headline face.
	fontWordmark = "Gelasio, Georgia, 'Times New Roman', serif"
	fontSans     = "Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif"
	paper        = "#f4f3f0"
	ink          = "#151412"
	cream        = "#f0ebe1"
	soft         = "#4a463f" // body words, a step softer than the ink
	muted        = "#6b665e"
	hairline     = "#e4e0d8"
	paraStyle    = "margin:0 0 18px;"
	// The greeting and the signature are the letter's serif lines.
	greetStyle = "margin:0 0 22px;font-family:" + fontSerif + ";font-size:27px;line-height:1.25;color:" + ink + ";"
	signStyle  = "margin:30px 0 0;font-family:" + fontSerif + ";font-size:20px;line-height:1.45;color:" + ink + ";"
	labelStyle = "font-family:" + fontSans + ";font-size:10px;line-height:1;font-weight:600;letter-spacing:0.22em;text-transform:uppercase;"
)

func esc(s string) string { return html.EscapeString(s) }

func customerHTML(subject string, blocks []block, card *CodeCard, brand, contact string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">` +
		`<meta name="color-scheme" content="light"><meta name="supported-color-schemes" content="light"><title>` + esc(subject) + `</title></head>` +
		`<body style="margin:0;padding:0;background:` + paper + `;">` +
		`<table role="presentation" width="100%" style="border-collapse:collapse;background:` + paper + `;"><tr><td align="center" style="padding:48px 14px;">` +
		`<table role="presentation" width="100%" style="border-collapse:separate;border-spacing:0;max-width:560px;">` +
		`<tr><td align="center" style="padding:0 0 32px;"><div style="font-family:` + fontSerif + `;font-size:12px;line-height:1;color:` + ink + `;">&#9670;</div>` +
		`<div style="font-family:` + fontWordmark + `;font-size:25px;line-height:1;font-weight:400;letter-spacing:0.42em;padding-left:0.42em;text-transform:uppercase;color:` + ink + `;margin-top:12px;">NORAVÉ</div></td></tr>` +
		`<tr><td style="background:#ffffff;border:1px solid ` + hairline + `;border-radius:22px;padding:44px 34px 40px;font-family:` + fontSans + `;font-size:15px;line-height:1.75;color:` + soft + `;">`)
	writeLetter(&b, blocks, card)
	b.WriteString(`</td></tr><tr><td align="center" style="padding:28px 12px 0;">`)
	if brand != "" {
		b.WriteString(`<div style="` + labelStyle + `color:` + muted + `;letter-spacing:0.32em;">` + esc(brand) + `</div>`)
	}
	if contact != "" {
		// A link in the house grey, so mail apps do not paint the address blue.
		b.WriteString(`<div style="margin-top:10px;font-family:` + fontSans + `;font-size:12px;line-height:1.6;"><a href="mailto:` + esc(contact) + `" style="color:` + muted + `;text-decoration:none;">` + esc(contact) + `</a></div>`)
	}
	b.WriteString(`</td></tr></table></td></tr></table></body></html>`)
	return b.String()
}

// writeLetter writes the paragraphs as a letter: the first is the greeting, the last the signature when there are
// three or more, and the card sits after the opening line.
func writeLetter(b *strings.Builder, blocks []block, card *CodeCard) {
	for i, bl := range blocks {
		if i == cardAt && card != nil {
			writeCard(b, card)
		}
		style := paraStyle
		switch {
		case bl.kind != 'p':
		case i == 0 && len(blocks) >= 2:
			style = greetStyle
		case i == len(blocks)-1 && len(blocks) >= 3:
			style = signStyle
		}
		writeBlocks(b, []block{bl}, style)
	}
	if len(blocks) < cardAt+1 && card != nil {
		writeCard(b, card)
	}
}

// writeCard is the code on the store's ink card, a little ticket: a spaced label, the code in tracked capitals in
// the sans (the serif's numbers drop below the line, and a code must read exactly; one tap selects all of it to
// copy, where the mail app allows), a perforation, what it takes off, and the pill that carries the code to the
// store. A mail app runs no scripts, so the button brings the code to the bag instead of copying it.
func writeCard(b *strings.Builder, c *CodeCard) {
	b.WriteString(`<table role="presentation" width="100%" style="border-collapse:separate;margin:10px 0 30px;"><tr>` +
		`<td align="center" style="background:` + ink + `;border-radius:18px;padding:30px 22px 28px;">`)
	if c.Label != "" {
		b.WriteString(`<div style="` + labelStyle + `color:#a8a296;">` + esc(c.Label) + `</div>`)
	}
	b.WriteString(`<div style="margin:18px 0 0;font-family:` + fontSans + `;font-size:26px;line-height:1.25;font-weight:500;letter-spacing:0.24em;padding-left:0.24em;color:` + cream + `;word-break:break-all;-webkit-user-select:all;user-select:all;">` + esc(c.Code) + `</div>`)
	b.WriteString(`<div style="margin:22px 0 20px;border-top:1px dashed #45423c;font-size:0;line-height:0;">&nbsp;</div>`)
	if c.Offer != "" {
		b.WriteString(`<div style="font-family:` + fontSerif + `;font-style:italic;font-size:21px;line-height:1.35;font-variant-numeric:lining-nums;font-feature-settings:'lnum' 1;color:` + cream + `;">` + esc(c.Offer) + `</div>`)
	}
	if c.Note != "" {
		b.WriteString(`<div style="margin-top:8px;font-family:` + fontSans + `;font-size:12px;line-height:1.6;color:#a8a296;">` + esc(c.Note) + `</div>`)
	}
	if c.Href != "" {
		b.WriteString(`<table role="presentation" align="center" style="border-collapse:separate;margin:24px auto 0;"><tr><td style="background:` + cream + `;border-radius:999px;">` +
			`<a href="` + esc(c.Href) + `" target="_blank" rel="noopener noreferrer" style="display:inline-block;padding:13px 28px;font-family:` + fontSans + `;font-size:14px;line-height:1;font-weight:600;color:` + ink + `;text-decoration:none;border-radius:999px;">` + esc(c.Button) + ` &rarr;</a></td></tr></table>`)
	}
	b.WriteString(`</td></tr></table>`)
}

func writeBlocks(b *strings.Builder, blocks []block, style string) {
	for _, bl := range blocks {
		switch bl.kind {
		case 'p':
			b.WriteString(`<p style="` + style + `">`)
			writeInlines(b, bl.inl)
			b.WriteString(`</p>`)
		case 'l':
			tag, attr := "ul", ""
			if bl.ordered {
				tag = "ol"
				if bl.start > 1 {
					attr = ` start="` + strconv.Itoa(bl.start) + `"`
				}
			}
			b.WriteString(`<` + tag + attr + ` style="margin:0 0 16px;padding-left:22px;">`)
			for _, item := range bl.items {
				b.WriteString(`<li style="margin:0 0 6px;">`)
				if len(item) == 1 && item[0].kind == 'p' {
					writeInlines(b, item[0].inl)
				} else {
					writeBlocks(b, item, paraStyle)
				}
				b.WriteString(`</li>`)
			}
			b.WriteString(`</` + tag + `>`)
		}
	}
}

func writeInlines(b *strings.Builder, in []inline) {
	for _, i := range in {
		switch i.kind {
		case 't':
			b.WriteString(esc(i.text))
		case 'b':
			b.WriteString(`<br>`)
		case 'a':
			b.WriteString(`<a href="` + esc(i.href) + `" target="_blank" rel="noopener noreferrer" style="color:` + ink + `;text-decoration:underline;text-underline-offset:3px;">`)
			writeInlines(b, i.kids)
			b.WriteString(`</a>`)
		case 'g':
			writeInlines(b, i.kids)
		case 's':
			b.WriteString(`<strong>`)
			writeInlines(b, i.kids)
			b.WriteString(`</strong>`)
		case 'e':
			b.WriteString(`<em>`)
			writeInlines(b, i.kids)
			b.WriteString(`</em>`)
		}
	}
}

// ---- plain text ----------------------------------------------------------------------------------------

func customerText(blocks []block, card *CodeCard, brand, contact string) string {
	parts := textBlocks(blocks, "")
	if card != nil {
		// The card sits where it does in the HTML version, as plain lines.
		lines := []string{strings.ToUpper(card.Label), card.Code, card.Offer, card.Note}
		if card.Href != "" {
			lines = append(lines, card.Button+": "+card.Href)
		}
		var kept []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				kept = append(kept, l)
			}
		}
		at := min(cardAt, len(parts))
		parts = append(parts[:at:at], append([]string{strings.Join(kept, "\n")}, parts[at:]...)...)
	}
	// The same diamond and wordmark that head the HTML version.
	body := "◆\nNORAVÉ\n\n" + strings.Join(parts, "\n\n")
	var foot []string
	if brand != "" {
		foot = append(foot, brand)
	}
	if contact != "" {
		foot = append(foot, contact)
	}
	if len(foot) == 0 {
		return body
	}
	return body + "\n\n--\n" + strings.Join(foot, "\n")
}

func textBlocks(blocks []block, indent string) []string {
	var out []string
	for _, bl := range blocks {
		switch bl.kind {
		case 'p':
			out = append(out, indent+strings.ReplaceAll(textInlines(bl.inl), "\n", "\n"+indent))
		case 'l':
			var lines []string
			for i, item := range bl.items {
				mark := "- "
				if bl.ordered {
					mark = strconv.Itoa(max(bl.start, 1)+i) + ". "
				}
				parts := textBlocks(item, indent+"  ")
				if len(parts) == 0 {
					continue
				}
				parts[0] = indent + mark + strings.TrimPrefix(parts[0], indent+"  ")
				lines = append(lines, strings.Join(parts, "\n"))
			}
			out = append(out, strings.Join(lines, "\n"))
		}
	}
	return out
}

func textInlines(in []inline) string {
	var b strings.Builder
	for _, i := range in {
		switch i.kind {
		case 't':
			b.WriteString(i.text)
		case 'b':
			b.WriteString("\n")
		case 'a':
			label := textInlines(i.kids)
			addr := strings.TrimPrefix(i.href, "mailto:")
			if strings.TrimSpace(label) == "" || label == addr {
				b.WriteString(addr)
			} else {
				b.WriteString(label + " (" + addr + ")")
			}
		default:
			b.WriteString(textInlines(i.kids))
		}
	}
	return b.String()
}
