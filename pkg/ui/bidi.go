package ui

import (
	"os"
	"strings"

	"golang.org/x/text/unicode/bidi"
)

// Most terminals paint cells strictly left to right, so RTL text is reordered
// (UAX #9) and shaped by the app. This happens at paint time only; the target
// stays in logical order so typing, cursor and stats use logical indices.
//
// VTE-based terminals and mintty reorder RTL text themselves, which would flip
// it a second time; TerminalBidiOff switches that off. Konsole has no escape
// sequence for it, so there the app leaves ordering and shaping to the
// terminal. COUIK_RTL=on/off overrides the detection.
func appRTL() bool {
	switch strings.ToLower(os.Getenv("COUIK_RTL")) {
	case "off", "0", "false", "no":
		return false
	case "on", "1", "true", "yes":
		return true
	}
	return os.Getenv("KONSOLE_VERSION") == ""
}

// ECMA-48 BDSM explicit mode (VTE, mintty) and mintty's private bidi switch.
// Terminals without bidi support ignore both.
const (
	bidiOffSeq     = "\x1b[8l\x1b[?77096h"
	bidiRestoreSeq = "\x1b[8h\x1b[?77096l"
)

// TerminalBidiOff returns the sequence that stops the terminal from
// reordering RTL text, or "" when the terminal is left to do the layout.
func TerminalBidiOff() string {
	if !appRTL() {
		return ""
	}
	return bidiOffSeq
}

// TerminalBidiRestore undoes TerminalBidiOff.
func TerminalBidiRestore() string {
	if !appRTL() {
		return ""
	}
	return bidiRestoreSeq
}

type bidiCell struct {
	idx  int  // logical index into the source runes
	r    rune // rune to paint (shaped, brackets mirrored inside RTL runs)
	pair bool // r is a lam-alef ligature that also covers idx+1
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

// paintCells returns line shaped and in paint order, with logical indices
// offset by start. A lam-alef ligature is one cell covering the lam and the
// alef after it (pair is set), so the line width never changes while typing.
func paintCells(line []rune, start int) []bidiCell {
	shaped := shape(line)
	visual := visualCells(line)
	cells := visual[:0]
	for _, c := range visual {
		r := shaped[c.idx]
		if r == 0 {
			continue
		}
		if r == line[c.idx] {
			r = c.r
		}
		cells = append(cells, bidiCell{idx: start + c.idx, r: r, pair: isLamAlef(r)})
	}
	return cells
}

// visualString returns s ready to paint when it contains RTL text.
func visualString(s string) string {
	runes := []rune(s)
	if !hasRTL(runes) || !appRTL() {
		return s
	}
	var b strings.Builder
	for _, c := range paintCells(runes, 0) {
		b.WriteRune(c.r)
	}
	return b.String()
}

// renderRuns paints cells in order, batching consecutive cells that share a
// style key into one Render call.
func renderRuns[K comparable](cells []bidiCell, key func(bidiCell) K, render func(K, string) string) string {
	var sb, chunk strings.Builder
	for i := 0; i < len(cells); {
		k := key(cells[i])
		chunk.Reset()
		for ; i < len(cells) && key(cells[i]) == k; i++ {
			chunk.WriteRune(cells[i].r)
		}
		sb.WriteString(render(k, chunk.String()))
	}
	return sb.String()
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
