package site

import (
	"strings"
	"testing"
)

func TestCheckMarkdown(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		kind    mdKind
		visible int
		links   []mdLink
		problem string // part of the plain message, "" when fine
	}{
		{name: "plain text counts every letter", src: "Made with care.", kind: mdText, visible: 15},
		{name: "marks do not count", src: "Made with **care**, worn *daily*.", kind: mdText, visible: 27},
		{name: "a line may be bold and italic", src: "The House of *Western* Couture", kind: mdLine, visible: 28},
		{name: "lists and paragraphs", src: "Our pieces:\n\n- Cowboy hats\n- Leather belts", kind: mdText, visible: 35},
		{
			name: "links to store pages are kept to check they are live", src: "See [the belt](/products/classic-leather-belt) and [us](https://www.instagram.com/norave.india)",
			kind: mdText, visible: 19, links: []mdLink{{"the belt", "/products/classic-leather-belt"}},
		},
		{name: "an email address may be linked", src: "Write to <norave.india@gmail.com> or [us](mailto:norave.india@gmail.com)", kind: mdText, visible: 37},
		{name: "pasted HTML counts as the words it shows", src: "Hi <b>there</b>", kind: mdText, visible: 15},
		{name: "a line break is not a letter", src: "Made with\ncare", kind: mdText, visible: 13},
		{name: "a link that runs code", src: "[x](javascript:alert(1))", kind: mdText, problem: "goes somewhere the store cannot link to"},
		{name: "a plain http link", src: "[x](http://example.com)", kind: mdText, problem: "goes somewhere the store cannot link to"},
		{name: "a link to another host by //", src: "[x](//evil.test)", kind: mdText, problem: "goes somewhere the store cannot link to"},
		{name: "an http autolink", src: "<http://example.com>", kind: mdText, problem: "goes somewhere the store cannot link to"},
		{name: "a heading in a text", src: "# Big\n\nWords", kind: mdText, problem: "Take out the heading"},
		{name: "a picture", src: "![hat](https://x.test/h.png)", kind: mdText, problem: "Take out the picture"},
		{name: "code by backticks", src: "Use `this`", kind: mdText, problem: "Take out the code"},
		{name: "code by indent", src: "Words\n\n    indented", kind: mdText, problem: "Take out the code"},
		{name: "a quote", src: "> quoted", kind: mdText, problem: "Take out the quote"},
		{name: "a divider", src: "Up\n\n***\n\nDown", kind: mdText, problem: "Take out the divider"},
		{name: "a link in a line", src: "New [season](/)", kind: mdLine, problem: "bold and italic only. Take out the link"},
		{name: "a list in a line", src: "1. First", kind: mdLine, problem: "bold and italic only. Take out the list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkMarkdown(tt.src, tt.kind)
			if tt.problem != "" {
				if !strings.Contains(got.problem, tt.problem) {
					t.Fatalf("problem = %q, want it to say %q", got.problem, tt.problem)
				}
				return
			}
			if got.problem != "" {
				t.Fatalf("unexpected problem %q", got.problem)
			}
			if got.visible != tt.visible {
				t.Errorf("visible = %d, want %d", got.visible, tt.visible)
			}
			if len(got.links) != len(tt.links) {
				t.Fatalf("links = %v, want %v", got.links, tt.links)
			}
			for i := range tt.links {
				if got.links[i] != tt.links[i] {
					t.Errorf("link %d = %v, want %v", i, got.links[i], tt.links[i])
				}
			}
		})
	}
}

func TestMarkdownHref(t *testing.T) {
	for href, want := range map[string]bool{
		"/products/belt":                    true,
		"https://www.instagram.com/x":       true,
		"mailto:norave.india@gmail.com":     true,
		"mailto:a@b.test?bcc=c@d.test":      false,
		"mailto:nobody":                     false,
		"//evil.test":                       false,
		"http://plain.test":                 false,
		"javascript:alert(1)":               false,
		"data:text/html,<script>x</script>": false,
	} {
		if got := markdownHref(href); got != want {
			t.Errorf("markdownHref(%q) = %v, want %v", href, got, want)
		}
	}
}
