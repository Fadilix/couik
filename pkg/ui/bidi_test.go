package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/fadilix/couik/database"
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
	if !strings.Contains(frame, "يبحاص اي كيزا") {
		t.Fatalf("frame missing visual-order Arabic:\n%s", frame)
	}
	if strings.Contains(frame, "ازيك يا صاحبي") {
		t.Fatalf("frame still paints logical order:\n%s", frame)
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

// typed returns a model for target with the first n runes typed; wrong lists
// logical indices typed incorrectly.
func typed(target string, n int, wrong ...int) Model {
	m := NewModel(target)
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

func TestRTLKeysKeepForegroundUniformPerWord(t *testing.T) {
	target := "كتب العلم نور"
	runes := []rune(target)
	for _, m := range []Model{
		typed(target, 0),
		typed(target, 2),
		typed(target, 6, 1),
		typed(target, 9, 5),
	} {
		keys := m.rtlKeys(0, len(runes))
		for i := 1; i < len(runes); i++ {
			if runes[i] != ' ' && runes[i-1] != ' ' && keys[i].fg != keys[i-1].fg {
				t.Fatalf("index %d: foreground changes inside a word (%v -> %v)", m.Session.Index, keys[i-1].fg, keys[i].fg)
			}
		}
	}
}

func TestRTLKeysPerLetterFeedbackUsesBackground(t *testing.T) {
	target := "كتب العلم"
	m := typed(target, 6, 1)
	keys := m.rtlKeys(0, len([]rune(target)))

	if keys[6].bg != rtlCursorBg {
		t.Fatalf("cursor letter bg = %q, want %q", keys[6].bg, rtlCursorBg)
	}
	if keys[1].bg != rtlWrongBg {
		t.Fatalf("wrong letter bg = %q, want %q", keys[1].bg, rtlWrongBg)
	}
	if keys[0].fg != CatRed {
		t.Fatalf("finished word with a mistake fg = %q, want red", keys[0].fg)
	}
	if keys[6].fg != CatText {
		t.Fatalf("current word fg = %q, want %q", keys[6].fg, CatText)
	}
}

func TestRTLKeysFinishedWords(t *testing.T) {
	target := "كتب العلم"
	m := typed(target, 3)
	keys := m.rtlKeys(0, len([]rune(target)))
	for i := 0; i < 3; i++ {
		if keys[i] != (rtlKey{fg: CatGreen}) {
			t.Fatalf("correct finished word key[%d] = %+v", i, keys[i])
		}
	}
	if keys[8] != (rtlKey{fg: CatOverlay}) {
		t.Fatalf("pending letter key = %+v", keys[8])
	}

	m = typed(target, 4, 3)
	if k := m.rtlKeys(0, len([]rune(target)))[3]; k.bg != CatRed {
		t.Fatalf("missed space bg = %q, want red", k.bg)
	}
}
