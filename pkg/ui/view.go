package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/fadilix/couik/database"
	"github.com/fadilix/couik/pkg/typing/stats"
	"github.com/fadilix/couik/pkg/ui/core"
	"github.com/fadilix/couik/pkg/ui/modes"
)

var dashboardLogo string = CouikASCII3

func (m Model) View() string {
	_, isTimeMode := m.Mode.(*modes.TimeMode)

	if m.State == core.StateHistory {
		return m.HistoryView()
	}

	if m.State == core.StateLobby {
		return m.LobbyView()
	}

	if m.State == core.StateConfig {
		return m.configView()
	}

	if m.State == core.StateResults || (isTimeMode && m.TimeLeft <= 0) {
		return m.resultsView()
	}

	if m.State == core.StateCommandPalette {
		return m.commandPaletteView()
	}

	if m.State == core.StateCountdown {
		return m.countdownView()
	}
	if m.Quitting {
		return "Closing Couik...\n"
	}

	// Calculate dimensions
	visibleLines := 3
	textWidth := max(m.TerminalWidth-50, 40)

	var lineStarts []int
	curr := 0
	cursorLine := -1

	for {
		lineStarts = append(lineStarts, curr)

		limit := curr + textWidth
		if limit >= len(m.Session.Target) {
			if cursorLine == -1 && m.Session.Index >= curr {
				cursorLine = len(lineStarts) - 1
			}
			break
		}

		split := limit
		foundSpace := false
		for i := limit; i > curr; i-- {
			if m.Session.Target[i] == ' ' {
				split = i + 1
				foundSpace = true
				break
			}
		}

		if !foundSpace {
			split = limit
		}

		if cursorLine == -1 {
			if m.Session.Index >= curr && m.Session.Index < split {
				cursorLine = len(lineStarts) - 1
			}
		}

		curr = split
		if curr >= len(m.Session.Target) {
			break
		}

		if cursorLine != -1 && len(lineStarts) > cursorLine+3 {
			break
		}
	}

	if cursorLine == -1 {
		cursorLine = len(lineStarts) - 1
	}

	// Calculate window start and end based on lines
	startLineIdx := cursorLine
	startIdx := lineStarts[startLineIdx]

	endIdx := len(m.Session.Target)

	lookaheadLines := 3
	targetLineEndpoint := startLineIdx + lookaheadLines
	if targetLineEndpoint < len(lineStarts) {
		endIdx = lineStarts[targetLineEndpoint]
	}

	windowStart := startIdx
	windowEnd := endIdx

	// styleKey returns a stable string identifying which lipgloss style applies
	// to position i. Characters that share a key will be batched into a single
	// Render call so Arabic shaping works (ANSI codes between letters break
	// ligature joining in every terminal renderer).
	type styleKey uint8
	const (
		skPending styleKey = iota
		skCorrect
		skWrong
		skSpace
		skHighlight
		skGhost
	)
	charStyle := func(i int) styleKey {
		switch {
		case i == m.Session.Index:
			return skHighlight
		case m.GhostHas && m.GhostActive && i == m.GhostIndex:
			return skGhost
		case i < m.Session.Index:
			if m.Session.Results[i] {
				return skCorrect
			}
			if m.Session.Target[i] == ' ' {
				return skSpace
			}
			return skWrong
		default:
			return skPending
		}
	}
	applyStyle := func(sk styleKey, s string) string {
		switch sk {
		case skCorrect:
			return CorrectStyle.Render(s)
		case skWrong:
			return WrongStyle.Render(s)
		case skSpace:
			return SpaceStyle.Render(s)
		case skHighlight:
			return HighlightStyle.Render(s)
		case skGhost:
			return GhostStyle.Render(s)
		default:
			return PendingStyle.Render(s)
		}
	}

	// renderSpan renders a contiguous slice of rune indices as one or more
	// batched style runs — consecutive runes with the same style are grouped
	// into a single Render call so the terminal sees uninterrupted character
	// sequences and can apply Arabic ligature shaping correctly.
	renderSpan := func(cells []bidiCell) string {
		if len(cells) == 0 {
			return ""
		}
		var sb strings.Builder
		spanStart := 0
		curSK := charStyle(cells[0].idx)
		for k := 1; k <= len(cells); k++ {
			nextSK := curSK
			if k < len(cells) {
				nextSK = charStyle(cells[k].idx)
			}
			if nextSK != curSK || k == len(cells) {
				var chunk strings.Builder
				for _, c := range cells[spanStart:k] {
					chunk.WriteRune(c.r)
				}
				sb.WriteString(applyStyle(curSK, chunk.String()))
				spanStart = k
				curSK = nextSK
			}
		}
		return sb.String()
	}

	// One row per logical line (same boundaries as the cursor/window math).
	// RTL lines are reordered per line for display; cells keep logical indices.
	rtl := hasRTL(m.Session.Target)
	var textArea strings.Builder
	for li := startLineIdx; li < len(lineStarts); li++ {
		lineStart := lineStarts[li]
		if lineStart >= windowEnd {
			break
		}
		lineEnd := windowEnd
		if li+1 < len(lineStarts) && lineStarts[li+1] < windowEnd {
			lineEnd = lineStarts[li+1]
		}
		if lineStart < windowStart {
			lineStart = windowStart
		}
		if lineEnd > windowEnd {
			lineEnd = windowEnd
		}
		if lineEnd <= lineStart {
			continue
		}

		line := m.Session.Target[lineStart:lineEnd]
		var cells []bidiCell
		if rtl {
			cells = visualCells(line)
			for i := range cells {
				cells[i].idx += lineStart
			}
		} else {
			cells = logicalCells(line, lineStart)
		}
		if li > startLineIdx {
			textArea.WriteString("\n")
		}
		textArea.WriteString(renderSpan(cells))
	}

	var liveWpm, liveAcc float64
	if m.Session.Started && m.Session.Index > 0 {
		correctCount := 0
		for _, r := range m.Session.Results[:m.Session.Index] {
			if r {
				correctCount++
			}
		}
		liveWpm = stats.CalculateTypingSpeed(correctCount, time.Since(m.Session.StartTime))
		liveAcc, _ = stats.CalculateAccuracy(correctCount, m.Session.Index, m.Session.BackSpaceCount)
	}

	wpmDisplay := StatsStyle.Render(fmt.Sprintf("%.0f wpm", liveWpm))
	accDisplay := StatsStyle.Render(fmt.Sprintf("%.1f%% acc", liveAcc))
	statDivider := lipgloss.NewStyle().Foreground(CatSurface).Render(" │ ")
	statsRow := lipgloss.JoinHorizontal(lipgloss.Center, wpmDisplay, statDivider, accDisplay)

	var percent float64
	if isTimeMode && m.initialTime > 0 {
		percent = float64(m.initialTime-m.TimeLeft) / float64(m.initialTime)
	} else if len(m.Session.Target) > 0 {
		percent = float64(m.Session.Index) / float64(len(m.Session.Target))
	} else {
		percent = 0
	}
	bar := m.ProgressBar.ViewAs(percent)

	// Anchor RTL text to the right margin. This only changes where the text
	// block sits; the rune order stays logical so bidi-capable terminals
	// reorder correctly on their own.
	textAlign := lipgloss.Left
	if m.CurrentLanguage == database.Arabic {
		textAlign = lipgloss.Right
	}
	textAreaStyle := lipgloss.NewStyle().Width(textWidth).Height(visibleLines).Align(textAlign)
	wrappedText := textAreaStyle.Render(textArea.String())

	modeSelectorString := ""
	quoteTypeSelectorString := ""

	if m.IsSelectingMode {
		var modeButtons []string
		for i, choice := range m.CurrentSelector.GetChoices() {
			var styledChoice string
			if m.CurrentSelector.GetCursor() == i {
				styledChoice = ModeActiveStyle.Render(choice)
			} else {
				styledChoice = ModeInactiveStyle.Render(choice)
			}
			modeButtons = append(modeButtons, styledChoice)
		}
		buttonRow := lipgloss.JoinHorizontal(lipgloss.Center, modeButtons...)
		modeSelectorString = ModeSelectorContainerStyle.Render(buttonRow)
	}

	if m.IsSelectingQuoteType {
		var quoteTypeButtons []string
		for i, choice := range m.CurrentSelector.GetChoices() {
			var styledChoice string
			if m.CurrentSelector.GetCursor() == i {
				styledChoice = ModeActiveStyle.Render(choice)
			} else {
				styledChoice = ModeInactiveStyle.Render(choice)
			}
			quoteTypeButtons = append(quoteTypeButtons, styledChoice)
		}
		buttonRow := lipgloss.JoinHorizontal(lipgloss.Center, quoteTypeButtons...)
		quoteTypeSelectorString = ModeSelectorContainerStyle.Render(buttonRow)
	}

	timer := ""
	words := ""
	// _, isTimeMode := m.Mode.(*modes.TimeMode)

	if isTimeMode {
		timer = lipgloss.NewStyle().Foreground(CatText).Bold(true).Render(fmt.Sprintf("%d", m.TimeLeft))
	} else {
		words = lipgloss.NewStyle().Foreground(CatOverlay).Render(fmt.Sprintf("%d/%d", m.Session.Index, len(string(m.Session.Target))))
	}

	renderedLogo := dashboardLogo

	if m.CustomDashboard != "" {
		renderedLogo = m.CustomDashboard
	}

	footerKey := lipgloss.NewStyle().Foreground(CatLavender).Bold(true)
	footerDesc := lipgloss.NewStyle().Foreground(CatOverlay)

	footerText := lipgloss.JoinHorizontal(lipgloss.Center,
		footerKey.Render("esc "), footerDesc.Render("quit"),
		footerDesc.Render("  •  "),
		footerKey.Render("ctrl+p "), footerDesc.Render("commands"),
	)

	if m.GhostHas {
		ghostLabel := "ghost on"
		if !m.GhostActive {
			ghostLabel = "ghost off"
		}
		footerText = lipgloss.JoinHorizontal(lipgloss.Center,
			footerText,
			footerDesc.Render("  •  "),
			footerKey.Render("ctrl+h "), footerDesc.Render(ghostLabel),
		)
	}

	var discoRes string

	if m.LastDisconnected != "" {
		discoRes = lipgloss.NewStyle().
			Foreground(CatYellow).
			Faint(true).
			Italic(true).
			Render(fmt.Sprintf("%s just disconnected", m.LastDisconnected))
	}

	content := lipgloss.JoinVertical(lipgloss.Center,
		HeaderStyle.Render(renderedLogo),
		"",
		"",
		wrappedText,
		"",
		"",
		statsRow,
		"",
		bar,
		discoRes,
		"",
		footerText,
		"",
		timer,
		words,
		modeSelectorString,
		quoteTypeSelectorString,
		m.PlayersView(),
	)

	return lipgloss.Place(m.TerminalWidth, m.TerminalHeight, lipgloss.Center, lipgloss.Center, content)
}

func (m Model) HistoryView() string {
	baseStyle := lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240"))

	title := "View your history"
	dashboard := ""
	dashboard = m.CustomDashboard

	if dashboard == "" {
		dashboard = dashboardLogo
	}

	dashboardStyle := lipgloss.NewStyle().Foreground(CatMauve)

	final := lipgloss.JoinVertical(
		lipgloss.Center,
		dashboardStyle.Render(dashboard),
		"\n",
		title,
		baseStyle.Render(m.table.View()+"\n"+m.table.HelpView()+"\n"),
	)
	return lipgloss.Place(m.TerminalWidth, m.TerminalHeight, lipgloss.Center, lipgloss.Center, final)
}

func (m Model) countdownView() string {
	logo := CouikASCII3
	if m.CustomDashboard != "" {
		logo = m.CustomDashboard
	}

	header := HeaderStyle.Render(logo)

	countStyle := lipgloss.NewStyle().
		Foreground(CatMauve).
		Bold(true).
		Height(5).
		Align(lipgloss.Center, lipgloss.Center).
		Render(fmt.Sprintf("%d", m.Countdown))

	content := lipgloss.JoinVertical(lipgloss.Center,
		header,
		"\n\n",
		lipgloss.NewStyle().Foreground(CatSubtext).Render("starting in..."),
		"\n",
		countStyle,
		"\n\n",
		m.PlayersView(),
	)

	return lipgloss.Place(m.TerminalWidth, m.TerminalHeight, lipgloss.Center, lipgloss.Center, content)
}
