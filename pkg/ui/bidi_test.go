package ui

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/fadilix/couik/database"
	"github.com/muesli/termenv"
)

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func cellsString(cells []bidiCell) string {
	var b strings.Builder
	for _, c := range cells {
		b.WriteRune(c.r)
	}
	return b.String()
}

func TestVisualCells(t *testing.T) {
	tests := []struct {
		name, logical, visual string
	}{
		// Same fixture as opencode-arabic-rtl: painted right-to-left, the
		// left-to-right cell frame reads reversed.
		{"arabic only", "ازيك يا صاحبي", "يبحاص اي كيزا"},
		{"number keeps LTR order", "كتب 42 العلم", "ملعلا 42 بتك"},
		{"latin island keeps LTR order", "مرحبا hello world يا", "اي hello world ابحرم"},
		{"punctuation", "العلم نور.", ".رون ملعلا"},
		{"brackets mirrored", "(نص)", "(صن)"},
		{"tashkeel stays after its letter", "ماءً", "ءًام"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cellsString(visualCells([]rune(tt.logical))); got != tt.visual {
				t.Fatalf("visualCells(%q) = %q, want %q", tt.logical, got, tt.visual)
			}
		})
	}
}

func TestVisualCellsKeepLogicalIndices(t *testing.T) {
	line := []rune("كتب 42 العلم")
	cells := visualCells(line)
	if len(cells) != len(line) {
		t.Fatalf("got %d cells for %d runes", len(cells), len(line))
	}
	seen := make([]bool, len(line))
	for _, c := range cells {
		if seen[c.idx] {
			t.Fatalf("logical index %d painted twice", c.idx)
		}
		seen[c.idx] = true
		if c.r != line[c.idx] && mirror(line[c.idx]) != c.r {
			t.Fatalf("cell %q does not match logical rune %q at %d", c.r, line[c.idx], c.idx)
		}
	}
}

func TestVisualStringLeavesLTRUntouched(t *testing.T) {
	for _, s := range []string{"hello world", "Le français, c'est 42 (oui)."} {
		if got := visualString(s); got != s {
			t.Fatalf("visualString(%q) = %q", s, got)
		}
	}
}

func renderRows(t *testing.T, target string, lang database.Language) string {
	t.Helper()
	m := NewModel(target)
	m.TerminalWidth = 100
	m.TerminalHeight = 40
	m.CurrentLanguage = lang
	return ansiEscape.ReplaceAllString(m.View(), "")
}

func TestViewPaintsArabicInVisualOrder(t *testing.T) {
	frame := renderRows(t, "ازيك يا صاحبي", database.Arabic)
	// Shaped forms of "يبحاص اي كيزا", painted left to right. Letters after
	// an alef or zain start a new join, since those never join forward.
	want := "\uFEF2\uFE92\uFEA3\uFE8E\uFEBB \uFE8E\uFEF3 \uFEDA\uFEF3\uFEAF\uFE8D"
	if !strings.Contains(frame, want) {
		t.Fatalf("frame missing shaped visual-order Arabic, want %q in:\n%s", want, frame)
	}
	if strings.Contains(frame, "ازيك") {
		t.Fatalf("frame still paints unshaped logical text:\n%s", frame)
	}
}

func TestShapeJoiningForms(t *testing.T) {
	tests := []struct {
		name, logical, shaped string
	}{
		{"dual joining", "بيت", "\uFE91\uFEF4\uFE96"},
		{"right joining breaks the word", "دار", "\uFEA9\uFE8D\uFEAD"},
		{"isolated letter", "و", "\uFEED"},
		{"lam-alef ligature", "لا", "\uFEFB\x00"},
		{"final lam-alef", "كلام", "\uFEDB\uFEFC\x00\uFEE1"},
		{"hamza alef ligature", "الأمر", "\uFE8D\uFEF7\x00\uFEE3\uFEAE"},
		{"tashkeel does not break joining", "بَيت", "\uFE91\u064E\uFEF4\uFE96"},
		{"latin untouched", "a ب", "a \uFE8F"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(shape([]rune(tt.logical))); got != tt.shaped {
				t.Fatalf("shape(%q) = %q, want %q", tt.logical, got, tt.shaped)
			}
		})
	}
}

func TestPaintCellsLamAlefIsOneCell(t *testing.T) {
	cells := paintCells([]rune("الثلاثة"), 10)
	if len(cells) != 6 {
		t.Fatalf("got %d cells, want 6 (7 letters, one lam-alef): %q", len(cells), cellsString(cells))
	}
	var pairs int
	for _, c := range cells {
		if c.pair {
			pairs++
			if c.idx != 13 {
				t.Fatalf("ligature cell idx = %d, want 13", c.idx)
			}
		}
	}
	if pairs != 1 {
		t.Fatalf("got %d ligature cells, want 1", pairs)
	}
}

// typed returns a model for target with the first n runes typed; wrong lists
// logical indices typed incorrectly.
func typed(target string, n int, wrong ...int) Model {
	m := NewModel(target)
	m.TerminalWidth = 100
	m.TerminalHeight = 40
	m.CurrentLanguage = database.Arabic
	m.Session.Index = n
	for i := 0; i < n; i++ {
		m.Session.Results[i] = true
	}
	for _, w := range wrong {
		m.Session.Results[w] = false
	}
	return m
}

// cellStyles parses the rendered text row into the rune painted in each cell
// and the SGR state active for it.
func cellStyles(frame, row string) (runes []rune, sgr []string) {
	for _, line := range strings.Split(frame, "\n") {
		if !strings.Contains(ansiEscape.ReplaceAllString(line, ""), row) {
			continue
		}
		cur := ""
		for i := 0; i < len(line); {
			if loc := ansiEscape.FindStringIndex(line[i:]); loc != nil && loc[0] == 0 {
				if seq := line[i : i+loc[1]]; seq == "\x1b[0m" || seq == "\x1b[m" {
					cur = ""
				} else {
					cur += seq
				}
				i += loc[1]
				continue
			}
			r, size := utf8.DecodeRuneInString(line[i:])
			runes = append(runes, r)
			sgr = append(sgr, cur)
			i += size
		}
		// Drop the centring padding around the text.
		for len(runes) > 0 && runes[0] == ' ' && sgr[0] == "" {
			runes, sgr = runes[1:], sgr[1:]
		}
		for n := len(runes); n > 0 && runes[n-1] == ' ' && sgr[n-1] == ""; n-- {
			runes, sgr = runes[:n-1], sgr[:n-1]
		}
		return runes, sgr
	}
	return nil, nil
}

func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	os.Exit(m.Run())
}

func TestViewArabicMissColorsOnlyThatLetter(t *testing.T) {
	target := "كتب العلم"
	row := visualString(target)
	// Typed "كتب " correctly, then a wrong first letter of "العلم".
	m := typed(target, 5, 4)
	runes, sgr := cellStyles(m.View(), row)
	if len(runes) == 0 {
		t.Fatalf("row %q not found", row)
	}
	cell := func(r rune) string {
		for i, x := range runes {
			if x == r {
				return sgr[i]
			}
		}
		t.Fatalf("rune %q not painted", r)
		return ""
	}
	wrong := cell('\uFE8D')   // isolated alef, logical index 4
	correct := cell('\uFE98') // medial teh in "كتب"
	pending := cell('\uFEE2') // final meem, untyped
	if wrong == correct || wrong == pending || correct == pending {
		t.Fatalf("styles not distinct: wrong=%q correct=%q pending=%q", wrong, correct, pending)
	}
	if got := cell('\uFEDF'); got == wrong {
		t.Fatalf("letter after the miss is styled as wrong (%q)", got)
	}
}

func TestViewArabicUsesEnglishStyles(t *testing.T) {
	ar, en := typed("كتب العلم", 5, 4), NewModel("abc defgh")
	en.TerminalWidth, en.TerminalHeight = 100, 40
	en.Session.Index = 5
	for i := 0; i < 5; i++ {
		en.Session.Results[i] = i != 4
	}
	_, arSGR := cellStyles(ar.View(), visualString("كتب العلم"))
	_, enSGR := cellStyles(en.View(), "abc defgh")
	set := func(s []string) map[string]bool {
		m := map[string]bool{}
		for _, x := range s {
			m[x] = true
		}
		return m
	}
	a, e := set(arSGR), set(enSGR)
	for k := range a {
		if !e[k] {
			t.Fatalf("Arabic uses style %q that English never uses; English styles: %q", k, enSGR)
		}
	}
}

func TestViewLamAlefKeepsLineWidth(t *testing.T) {
	target := "الثلاثة كلام"
	width := func(m Model) int {
		runes, _ := cellStyles(m.View(), visualString(target))
		return len(runes)
	}
	want := width(typed(target, 0))
	// Cursor on the alef of a ligature, and a miss on it.
	for _, m := range []Model{typed(target, 4), typed(target, 5, 4), typed(target, 10)} {
		if got := width(m); got != want {
			t.Fatalf("line width changed while typing: got %d cells, want %d", got, want)
		}
	}
}

func TestViewLamAlefShowsMissOnAlef(t *testing.T) {
	target := "لا"
	m := typed(target, 2, 1)
	runes, sgr := cellStyles(m.View(), visualString(target))
	if len(runes) != 1 {
		t.Fatalf("got %d cells, want 1", len(runes))
	}
	want := WrongStyle.Render("x")
	if !strings.HasPrefix(want, sgr[0]) || sgr[0] == "" {
		t.Fatalf("ligature with wrong alef styled %q, want WrongStyle %q", sgr[0], want)
	}
}

func TestTerminalBidiSequences(t *testing.T) {
	t.Setenv("KONSOLE_VERSION", "")
	t.Setenv("COUIK_RTL", "")
	if TerminalBidiOff() != bidiOffSeq || TerminalBidiRestore() != bidiRestoreSeq {
		t.Fatal("app-side RTL should switch terminal bidi off")
	}
	t.Setenv("KONSOLE_VERSION", "240202")
	if TerminalBidiOff() != "" || TerminalBidiRestore() != "" {
		t.Fatal("Konsole should keep its own bidi")
	}
	t.Setenv("COUIK_RTL", "on")
	if TerminalBidiOff() != bidiOffSeq {
		t.Fatal("COUIK_RTL=on should force app-side RTL")
	}
}

func TestViewWrapsArabicPerLine(t *testing.T) {
	target := "من الغريب أن كثيرا من الناس يبحثون عن السعادة في أبعد الأماكن وهو في الحقيقة لا تبعد عنهم"
	frame := renderRows(t, target, database.Arabic)
	// The first logical words must be painted at the right end of the first row.
	first := visualString("من الغريب أن")
	if !strings.Contains(frame, first) {
		t.Fatalf("first line not reordered as a unit, want %q in:\n%s", first, frame)
	}
}

func TestViewRTLOptOut(t *testing.T) {
	t.Setenv("COUIK_RTL", "off")
	frame := renderRows(t, "ازيك يا صاحبي", database.Arabic)
	if !strings.Contains(frame, "ازيك يا صاحبي") {
		t.Fatalf("COUIK_RTL=off should leave ordering to the terminal:\n%s", frame)
	}
}

func TestViewEnglishUnchanged(t *testing.T) {
	target := "the quick brown fox jumps over the lazy dog"
	if frame := renderRows(t, target, database.English); !strings.Contains(frame, target) {
		t.Fatalf("English text changed:\n%s", frame)
	}
}
