package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/fadilix/couik/database"
)

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// stripANSI removes SGR/CSI escape sequences so we can inspect the visible text.
func stripANSI(s string) string {
	return ansiEscape.ReplaceAllString(s, "")
}

// isArabicScript reports whether r is an Arabic-script letter.
func isArabicScript(r rune) bool {
	return (r >= 0x0600 && r <= 0x06FF) || (r >= 0x0750 && r <= 0x077F)
}

// renderTextArea renders the typing view for a target and returns the visible
// text area content: the rendered lines that contain Arabic script (for Arabic
// tests) or all non-chrome lines (for LTR tests).
func renderTextArea(t *testing.T, target string, lang database.Language, wantArabic bool) []string {
	t.Helper()
	m := NewModel(target)
	m.TerminalWidth = 100
	m.TerminalHeight = 40
	m.CurrentLanguage = lang

	lines := strings.Split(stripANSI(m.View()), "\n")
	var out []string
	for _, ln := range lines {
		hasArabic := strings.IndexFunc(ln, isArabicScript) >= 0
		if wantArabic == hasArabic {
			out = append(out, ln)
		}
	}
	return out
}

// orderOf returns the runes of s that are meaningful for the given script:
// Arabic letters, ASCII digits and common punctuation, ignoring whitespace and
// alignment padding.
func orderOf(s string, arabic bool) string {
	var b strings.Builder
	for _, r := range s {
		if r == ' ' || r == '\t' {
			continue
		}
		if arabic {
			if isArabicScript(r) || (r >= '0' && r <= '9') || strings.ContainsRune("،.!؟,", r) {
				b.WriteRune(r)
			}
		} else {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune(".,!?", r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// TestArabicRenderPreservesLogicalOrder asserts the renderer emits Arabic in
// logical order — never reversed, never reordered — for Arabic-only text.
func TestArabicRenderPreservesLogicalOrder(t *testing.T) {
	target := "من الغريب أن كثيرا من الناس يبحثون عن السعادة في أبعد الأماكن"
	var got strings.Builder
	for _, ln := range renderTextArea(t, target, database.Arabic, true) {
		got.WriteString(orderOf(ln, true))
	}
	if want, have := orderOf(target, true), got.String(); want != have {
		t.Fatalf("Arabic render order corrupted.\n want: %q\n have: %q", want, have)
	}
}

// TestArabicRenderMixedWithNumbersAndPunctuation covers mixed content:
// Arabic + ASCII digits + Arabic/ASCII punctuation must keep their logical order.
func TestArabicRenderMixedWithNumbersAndPunctuation(t *testing.T) {
	target := "كتب 42 العلم، والجهل ظلام!"
	var got strings.Builder
	for _, ln := range renderTextArea(t, target, database.Arabic, true) {
		got.WriteString(orderOf(ln, true))
	}
	if want, have := orderOf(target, true), got.String(); want != have {
		t.Fatalf("Mixed Arabic/number/punct order corrupted.\n want: %q\n have: %q", want, have)
	}
}

// TestArabicRenderUTF8Intact ensures no multibyte Arabic rune is split or
// replaced (no U+FFFD) during rendering.
func TestArabicRenderUTF8Intact(t *testing.T) {
	target := "العلم نور والجهل ظلام"
	rendered := stripANSI(mustRender(t, target, database.Arabic))
	if strings.ContainsRune(rendered, '\uFFFD') {
		t.Fatalf("rendered output contains U+FFFD (invalid UTF-8): %q", rendered)
	}
	for _, r := range target {
		if isArabicScript(r) && !strings.ContainsRune(rendered, r) {
			t.Fatalf("Arabic rune %U missing from rendered output", r)
		}
	}
}

// TestEnglishRenderUnchanged guards LTR output: English letters must appear in
// their original left-to-right order.
func TestEnglishRenderUnchanged(t *testing.T) {
	target := "the quick brown fox jumps over the lazy dog"
	var got strings.Builder
	for _, ln := range renderTextArea(t, target, database.English, false) {
		got.WriteString(orderOf(ln, false))
	}
	if want, have := orderOf(target, false), got.String(); !strings.Contains(have, want) {
		t.Fatalf("English render order changed.\n want substring: %q\n have: %q", want, have)
	}
}

func mustRender(t *testing.T, target string, lang database.Language) string {
	t.Helper()
	m := NewModel(target)
	m.TerminalWidth = 100
	m.TerminalHeight = 40
	m.CurrentLanguage = lang
	return m.View()
}
