package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Terminals such as Ghostty split a shaping run whenever the foreground,
// bold or underline changes (background changes are allowed), and a split
// inside an Arabic word breaks letter joining. For RTL text the foreground is
// therefore chosen per word, and per-letter feedback (cursor, wrong letters,
// ghost) is shown with the background only.
var (
	rtlCursorBg = lipgloss.Color("#585b70")
	rtlWrongBg  = lipgloss.Color("#6e3446")
	rtlGhostBg  = lipgloss.Color("#4f4470")
)

type rtlKey struct {
	fg, bg lipgloss.Color
}

// rtlKeys returns the style key for every rune in Target[start:end].
func (m Model) rtlKeys(start, end int) []rtlKey {
	t := m.Session.Target
	idx := m.Session.Index
	keys := make([]rtlKey, end-start)

	for ws := start; ws < end; {
		if t[ws] == ' ' {
			keys[ws-start] = m.rtlSpaceKey(ws)
			ws++
			continue
		}
		we := ws
		for we < end && t[we] != ' ' {
			we++
		}

		fg := CatOverlay
		switch {
		case we <= idx:
			fg = CatGreen
			for k := ws; k < we; k++ {
				if !m.Session.Results[k] {
					fg = CatRed
					break
				}
			}
		case ws <= idx:
			fg = CatText
		}
		for k := ws; k < we; k++ {
			keys[k-start] = rtlKey{fg: fg, bg: m.rtlLetterBg(k)}
		}
		ws = we
	}
	return keys
}

func (m Model) rtlLetterBg(k int) lipgloss.Color {
	switch {
	case k == m.Session.Index:
		return rtlCursorBg
	case m.GhostHas && m.GhostActive && k == m.GhostIndex:
		return rtlGhostBg
	case k < m.Session.Index && !m.Session.Results[k]:
		return rtlWrongBg
	}
	return ""
}

func (m Model) rtlSpaceKey(k int) rtlKey {
	if k < m.Session.Index && !m.Session.Results[k] {
		return rtlKey{fg: CatSurface, bg: CatRed}
	}
	return rtlKey{fg: CatOverlay, bg: m.rtlLetterBg(k)}
}

func renderRTL(k rtlKey, s string) string {
	st := lipgloss.NewStyle().Foreground(k.fg)
	if k.bg != "" {
		st = st.Background(k.bg)
	}
	return st.Render(s)
}

// renderRuns paints cells in order, batching consecutive cells that share a
// style key into one Render call.
func renderRuns[K comparable](cells []bidiCell, key func(int) K, render func(K, string) string) string {
	var sb, chunk strings.Builder
	for i := 0; i < len(cells); {
		k := key(cells[i].idx)
		chunk.Reset()
		for ; i < len(cells) && key(cells[i].idx) == k; i++ {
			chunk.WriteRune(cells[i].r)
		}
		sb.WriteString(render(k, chunk.String()))
	}
	return sb.String()
}
