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

func TestViewEnglishUnchanged(t *testing.T) {
	target := "the quick brown fox jumps over the lazy dog"
	if frame := renderRows(t, target, database.English); !strings.Contains(frame, target) {
		t.Fatalf("English text changed:\n%s", frame)
	}
}

func TestViewHighlightsLogicalCursor(t *testing.T) {
	m := NewModel("كتب العلم")
	m.TerminalWidth = 100
	m.TerminalHeight = 40
	m.CurrentLanguage = database.Arabic
	m.Session.Index = 0
	want := HighlightStyle.Render(string('ك'))
	if !strings.Contains(m.View(), want) {
		t.Fatalf("cursor is not on the first logical letter")
	}
}
