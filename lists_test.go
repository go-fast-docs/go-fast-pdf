// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

func itemsOf(doc *gofastcore.Document) (out []string) {
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			switch b.Kind {
			case gofastcore.KindListItem:
				out = append(out, fmt.Sprintf("L%d %v %q %q", b.Level, b.Ordered, b.Marker, b.Text))
			case gofastcore.KindHeading:
				out = append(out, fmt.Sprintf("H%d %q %q", b.Level, b.Marker, b.Text))
			default:
				out = append(out, fmt.Sprintf("%s %q", b.Kind, b.Text))
			}
		}
	}
	return out
}

// evenBody is a paragraph of three lines, the first two of one length.
func evenBody(y int) string {
	return set("F1", 10, 72, y, "The body of the section goes on for a line") +
		set("F1", 10, 72, y-12, "and then for another line of the same size") +
		set("F1", 10, 72, y-24, "before it ends.")
}

func TestListItems(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    []string
	}{
		{"bullets, one nested, set one under the other",
			para(720, "Before the list") +
				set("F1", 10, 72, 670, "\\267 Bread") +
				set("F1", 10, 72, 658, "\\267 Two bottles of milk") +
				set("F1", 10, 90, 646, "\\267 Skimmed") +
				set("F1", 10, 72, 634, "\\267 A newspaper for the weekend"),
			[]string{
				`paragraph "Before the list and some more words of the body that go on for a second line of the same paragraph and end on a third line here."`,
				`L1 false "•" "Bread"`, `L1 false "•" "Two bottles of milk"`, `L2 false "•" "Skimmed"`, `L1 false "•" "A newspaper for the weekend"`,
			}},
		{"numbered items whose lines wrap under their text",
			set("F1", 10, 72, 700, "1. The committee met on Tuesday to review") +
				set("F1", 10, 90, 688, "the budget for next year.") +
				set("F1", 10, 72, 676, "2. A second meeting will be held in the") +
				set("F1", 10, 90, 664, "spring to settle the rest.") +
				// A bracket in a string of the file is escaped.
				set("F1", 10, 90, 652, "a\\) Lettered under the second") +
				set("F1", 10, 72, 640, "(3) The third in brackets") +
				set("F1", 10, 72, 628, "(4) The fourth in brackets"),
			[]string{
				`L1 true "1." "The committee met on Tuesday to review the budget for next year."`,
				`L1 true "2." "A second meeting will be held in the spring to settle the rest."`,
				`L2 true "a)" "Lettered under the second"`,
				`L1 true "(3)" "The third in brackets"`,
				`L1 true "(4)" "The fourth in brackets"`,
			}},
		{"not items: a decimal number, a year, an initial, a dash in prose",
			set("F1", 10, 72, 700, "3.5 million people live there.") +
				set("F1", 10, 72, 660, "2001. The year it all began.") +
				set("F1", 10, 72, 620, "J. Smith said so.") +
				set("F1", 10, 72, 580, "The answer was clear to all of them at once") +
				set("F1", 10, 72, 568, "\\320 which nobody had expected."),
			[]string{
				`paragraph "3.5 million people live there."`,
				`paragraph "2001. The year it all began."`,
				`paragraph "J. Smith said so."`,
				`paragraph "The answer was clear to all of them at once — which nobody had expected."`,
			}},
		{"a numbered heading keeps its number",
			set("F1", 16, 72, 720, "2. Methods") + evenBody(690) + evenBody(640),
			[]string{
				`H2 "2." "Methods"`,
				`paragraph "The body of the section goes on for a line and then for another line of the same size before it ends."`,
				`paragraph "The body of the section goes on for a line and then for another line of the same size before it ends."`,
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := mustExtract(t, synthDoc{Font: fontCourier, Pages: []synthPage{{Content: tc.content}}}.bytes(), nil)
			if got := itemsOf(doc); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("blocks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}

	// The renderers put the marker back in front.
	content := set("F1", 10, 72, 700, "\\267 Bread") + set("F1", 10, 72, 688, "\\267 Milk")
	doc := mustExtract(t, synthDoc{Font: fontCourier, Pages: []synthPage{{Content: content}}}.bytes(), nil)
	if md := doc.Markdown(); !strings.Contains(md, "Bread") || !strings.Contains(md, "Milk") || strings.Count(md, "•")+strings.Count(md, "- ") < 2 {
		t.Errorf("markdown %q", md)
	}
}

// A number or a letter at the start of a line is a marker only in a list:
// when the page has the next or the one before it, when a list starts with
// it after a sentence, or when its line starts a paragraph by itself; and
// alone only before a letter. A number in square brackets, as in a list of
// references, is one only with the next or the one before it.
func TestMarkerOnlyInAList(t *testing.T) {
	line := func(y int, text string) string { return set("F1", 10, 72, y, text) }
	for _, tc := range []struct {
		name    string
		content string
		want    []string
	}{
		{"a telephone number under an address",
			line(700, "109 State Street") + line(688, "Montpelier, VT 05609") + line(676, "\\(802\\) 828-3181"),
			[]string{`paragraph "109 State Street Montpelier, VT 05609 (802) 828-3181"`}},
		{"telephone numbers by themselves",
			line(700, "\\(515\\) 281-8373") + line(650, "\\(802\\) 828-3181"),
			[]string{`paragraph "(515) 281-8373"`, `paragraph "(802) 828-3181"`}},
		{"lines that break before the number of a page, a versus, an enumeration in the text",
			line(700, "The court read the two rules together. Id. at") +
				line(688, "72. It then turned to the question left by Foley") +
				line(676, "v. Brown, and asked of the conduct whether it was") +
				line(664, "\\(2\\) severe, and how often it had been repeated."),
			[]string{`paragraph "The court read the two rules together. Id. at 72. It then turned to the question left by Foley v. Brown, and asked of the conduct whether it was (2) severe, and how often it had been repeated."`}},
		{"a list: each marker has the next or the one before it, whatever follows",
			line(700, "The figures of the years before this one, as the") +
				line(688, "7. 2010 was the first of them, and the report has") +
				line(676, "8. 2011 was the second, with the figures of which"),
			[]string{
				`paragraph "The figures of the years before this one, as the"`,
				`L1 true "7." "2010 was the first of them, and the report has"`,
				`L1 true "8." "2011 was the second, with the figures of which"`,
			}},
		{"a list that starts after a sentence and has one item on the page",
			line(700, "The contractor shall do each of the following: ") +
				line(688, "\\(a\\) give notice in writing to the owner of the"),
			[]string{
				`paragraph "The contractor shall do each of the following:"`,
				`L1 true "(a)" "give notice in writing to the owner of the"`,
			}},
		{"a list of references: an entry whose last line is full, and one that is short",
			line(700, "[8] A. Author, On the reading of files, 2011.") +
				line(688, "[9] B. Author, A second book on the same matter,") +
				line(676, "2012.") + line(664, "[10] 2013 in figures."),
			[]string{
				`L1 true "[8]" "A. Author, On the reading of files, 2011."`,
				`L1 true "[9]" "B. Author, A second book on the same matter, 2012."`,
				`L1 true "[10]" "2013 in figures."`,
			}},
		{"lines that break before a citation, of numbers that follow each other",
			line(700, "This was shown for the first of the methods in") +
				line(688, "[11] and later for the second and the third in") +
				line(676, "[12] and by others, who took the same approach."),
			[]string{`paragraph "This was shown for the first of the methods in [11] and later for the second and the third in [12] and by others, who took the same approach."`}},
		{"a number in square brackets by itself",
			para(700, "Before the note") + line(640, "[3] Conversations between the two of them"),
			[]string{
				`paragraph "Before the note and some more words of the body that go on for a second line of the same paragraph and end on a third line here."`,
				`paragraph "[3] Conversations between the two of them"`,
			}},
		{"an item by itself that starts a paragraph",
			para(700, "Before the item") + line(640, "c. Conversations between the two of them"),
			[]string{
				`paragraph "Before the item and some more words of the body that go on for a second line of the same paragraph and end on a third line here."`,
				`L1 true "c." "Conversations between the two of them"`,
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := mustExtract(t, synthDoc{Font: fontCourier, Pages: []synthPage{{Content: tc.content}}}.bytes(), nil)
			if got := itemsOf(doc); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("blocks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
