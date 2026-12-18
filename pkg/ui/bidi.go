package ui

import (
	"os"
	"strings"

	"golang.org/x/text/unicode/bidi"
)

// Terminals like Ghostty paint cells strictly left to right, so RTL text must
// be reordered by the app (UAX #9). Reordering happens at paint time only; the
// target stays in logical order so typing, cursor and stats use logical indices.
//
// Terminals that reorder RTL text themselves (VTE-based terminals do by
// default) would flip it a second time, so COUIK_RTL=off disables the app-side
// layout and leaves ordering to the terminal.
func rtlDisabled() bool {
	switch strings.ToLower(os.Getenv("COUIK_RTL")) {
	case "off", "0", "false", "no":
		return true
	}
	return false
}

type bidiCell struct {
	idx int  // logical index into the source runes
	r   rune // rune to paint (brackets mirrored inside RTL runs)
}

func hasRTL(runes []rune) bool {
	for _, r := range runes {
		p, _ := bidi.LookupRune(r)
		if c := p.Class(); c == bidi.R || c == bidi.AL {
			return true
		}
	}
	return false
}

// visualCells returns line in left-to-right paint order for an RTL paragraph.
// With the paragraph level forced to 1 and no explicit embeddings, resolved
// levels are only 1 (RTL) or 2 (LTR islands such as numbers or Latin words),
// so rule L2 reduces to: reverse the run sequence and reverse the characters
// of RTL runs, keeping LTR runs in their own order.
func visualCells(line []rune) []bidiCell {
	cells := make([]bidiCell, 0, len(line))
	if len(line) == 0 {
		return cells
	}

	var p bidi.Paragraph
	if _, err := p.SetString(string(line), bidi.DefaultDirection(bidi.RightToLeft)); err != nil {
		return logicalCells(line, 0)
	}
	o, err := p.Order()
	if err != nil {
		return logicalCells(line, 0)
	}

	for i := o.NumRuns() - 1; i >= 0; i-- {
		run := o.Run(i)
		start, end := run.Pos()
		if run.Direction() != bidi.RightToLeft {
			cells = append(cells, logicalCells(line[start:end+1], start)...)
			continue
		}
		// Walk clusters backwards; combining marks stay after their base.
		for j := end; j >= start; {
			base := j
			for base > start && isMark(line[base]) {
				base--
			}
			cells = append(cells, bidiCell{idx: base, r: mirror(line[base])})
			for k := base + 1; k <= j; k++ {
				cells = append(cells, bidiCell{idx: k, r: line[k]})
			}
			j = base - 1
		}
	}
	return cells
}

func logicalCells(line []rune, offset int) []bidiCell {
	cells := make([]bidiCell, len(line))
	for i, r := range line {
		cells[i] = bidiCell{idx: offset + i, r: r}
	}
	return cells
}

// visualString returns s in paint order when it contains RTL text.
func visualString(s string) string {
	runes := []rune(s)
	if !hasRTL(runes) {
		return s
	}
	out := make([]rune, 0, len(runes))
	for _, c := range visualCells(runes) {
		out = append(out, c.r)
	}
	return string(out)
}

func isMark(r rune) bool {
	p, _ := bidi.LookupRune(r)
	return p.Class() == bidi.NSM
}

func mirror(r rune) rune {
	p, _ := bidi.LookupRune(r)
	if !p.IsBracket() {
		return r
	}
	if m := []rune(bidi.ReverseString(string(r))); len(m) == 1 {
		return m[0]
	}
	return r
}
