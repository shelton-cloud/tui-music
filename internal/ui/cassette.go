package ui

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// reelSpokeFrames defines 4 smooth 45-degree mechanical rotation states for a
// 3-row x 5-col cassette tape hub. Every line is strictly 5 terminal cells wide.
type reelGlyph struct {
	top string
	mid string
	bot string
}

var largeReelFrames = []reelGlyph{
	{top: "╭─│─╮", mid: "│ ● │", bot: "╰─│─╯"},
	{top: "╭─╱─╮", mid: "│ ● │", bot: "╰─╱─╯"},
	{top: "╭───╮", mid: "├─●─┤", bot: "╰───╯"},
	{top: "╭─╲─╮", mid: "│ ● │", bot: "╰─╲─╯"},
}

// tapeMotionFrames animates the magnetic ribbon traveling left-to-right across
// the smoked glass bridge between the two hubs while playing.
var tapeMotionFrames = []string{
	"· ─ · ─ · ─ ·",
	"─ · ─ · ─ · ─",
	"· ─ · ─ · ─ ·",
	"─ · ─ · ─ · ─",
}

var tapeMotionShortFrames = []string{
	"· ─ · ─ ·",
	"─ · ─ · ─",
	"· ─ · ─ ·",
	"─ · ─ · ─",
}

// tapePackRings computes visual magnetic tape spool thickness on the left
// (supply) and right (take-up) reels based on playback progress [0.0, 1.0].
func tapePackRings(progress float64, maxCols int) (leftPack, rightPack string) {
	p := math.Max(0, math.Min(1, progress))
	// Left supply reel starts full and unwinds; right take-up reel winds up.
	leftFill := 1.0 - p
	rightFill := p

	buildPack := func(fill float64, alignRight bool) string {
		cells := make([]rune, maxCols)
		for i := 0; i < maxCols; i++ {
			// Measure distance from the reel hub outward.
			distIdx := i
			if alignRight {
				distIdx = maxCols - 1 - i
			}
			// Inner ring fills first, outer ring fills last.
			frac := fill*float64(maxCols) - float64(distIdx)
			switch {
			case frac >= 0.75:
				cells[i] = '▓'
			case frac >= 0.40:
				cells[i] = '▒'
			case frac >= 0.12:
				cells[i] = '░'
			default:
				cells[i] = ' '
			}
		}
		return string(cells)
	}

	// Left pack sits to the left of the left hub (inner edge is on the right).
	// Right pack sits to the right of the right hub (inner edge is on the left).
	return buildPack(leftFill, true), buildPack(rightFill, false)
}

// cassetteLabelText returns a punchy tape sticker title: active station name,
// or artist name, or default "NASA HI-FI".
func (m *Model) cassetteLabelText(maxW int) string {
	if m.activePreset != "" {
		if p, ok := FindPreset(m.activePreset); ok {
			return truncateStr(strings.ToUpper(p.FullName), maxW)
		}
	}
	if a := strings.TrimSpace(m.trackArtist); a != "" && a != "Unknown Artist" && !strings.HasPrefix(a, "YouTube Music Primary") {
		return truncateStr(strings.ToUpper(a), maxW)
	}
	return truncateStr("NASA HI-FI MIXTAPE", maxW)
}

// renderRacingStripe renders a 3-band vintage TDK/Maxell/Sony accent stripe
// spanning exact totalWidth cells using the active theme's Pink, Amber, and Cyan.
func renderRacingStripe(th Theme, totalWidth int) string {
	seg1 := totalWidth / 3
	seg2 := totalWidth / 3
	seg3 := totalWidth - seg1 - seg2
	return lipgloss.NewStyle().Foreground(th.Pink).Render(strings.Repeat("━", seg1)) +
		lipgloss.NewStyle().Foreground(th.Amber).Render(strings.Repeat("━", seg2)) +
		lipgloss.NewStyle().Foreground(th.Cyan).Render(strings.Repeat("━", seg3))
}

// renderCassetteDeck renders a multi-layered, animated Hi-Fi analog cassette
// centered inside (boxWidth x boxHeight). It scales smoothly across three tiers:
//   - Grand  (44x10): recessed smoked window, 3-row rotating reels, dynamic tape packs,
//                     3-color racing stripe, live station label, beat-reactive peak LEDs.
//   - Medium (34x8):  full 3-row rotating reels, tape packs, racing stripe, beat LEDs.
//   - Compact (22x7): streamlined cassette for minimal 60x15 terminal panes.
func (m *Model) renderCassetteDeck(boxWidth, boxHeight int) string {
	var pct float64
	if m.duration > 0 {
		pct = math.Max(0, math.Min(1, m.timePos/m.duration))
	}

	var block string
	switch {
	case boxWidth >= 43 && boxHeight >= 10:
		block = m.renderGrandCassette(pct, boxHeight)
	case boxWidth >= 35 && boxHeight >= 8:
		block = m.renderMediumCassette(pct)
	default:
		block = m.renderCompactCassette()
	}

	return lipgloss.Place(boxWidth, boxHeight, lipgloss.Center, lipgloss.Center, block)
}

func (m *Model) renderGrandCassette(progress float64, boxHeight int) string {
	th := m.theme
	shellSt := lipgloss.NewStyle().Foreground(th.Purple)
	screwSt := lipgloss.NewStyle().Foreground(th.Muted)
	labelBgSt := lipgloss.NewStyle().Background(th.HeaderBg)
	sideBadge := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Amber).Render(" A ")
	typeBadge := lipgloss.NewStyle().Bold(true).Foreground(th.Cyan).Background(th.HeaderBg).Render("CrO2")
	labelTitle := m.cassetteLabelText(24)
	labelPad := max(0, 24-lipgloss.Width(labelTitle))
	titleStyled := lipgloss.NewStyle().Bold(true).Foreground(th.Text).Background(th.HeaderBg).Render(labelTitle + strings.Repeat(" ", labelPad))

	// Smoked-glass recessed window styles
	winBg := lipgloss.NewStyle().Background(th.DarkBg)
	winBorder := lipgloss.NewStyle().Foreground(th.Muted)
	hubSt := lipgloss.NewStyle().Bold(true).Foreground(th.Amber).Background(th.DarkBg)
	packSt := lipgloss.NewStyle().Foreground(th.Pink).Background(th.DarkBg)
	motionSt := lipgloss.NewStyle().Foreground(th.Cyan).Background(th.DarkBg)
	counterSt := lipgloss.NewStyle().Bold(true).Foreground(th.Phosphor).Background(th.DarkBg)

	rg := largeReelFrames[m.reelIndex%len(largeReelFrames)]
	leftPack, rightPack := tapePackRings(progress, 3)

	motionStr := "· ─ · ─ · ─ ·"
	if m.isPlaying {
		motionStr = tapeMotionFrames[m.reelIndex%len(tapeMotionFrames)]
	}
	timeCounter := fmt.Sprintf(" ══ %s ══ ", FormatTime(m.timePos)) // 13 chars wide matching motionStr!

	// Beat-reactive LEDs flank the transport badge on the bottom trapezoid housing.
	ledHot := m.isPlaying && m.waveSmoothed > 0.62
	ledColor := th.Muted
	if ledHot {
		ledColor = th.AlertRed
	} else if m.isPlaying && m.waveSmoothed > 0.30 {
		ledColor = th.Amber
	}
	beatLED := lipgloss.NewStyle().Bold(ledHot).Foreground(ledColor).Render("◆")
	pinSt := lipgloss.NewStyle().Foreground(th.Muted).Render("○")

	var transportPill string
	if m.isPlaying {
		transportPill = lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Phosphor).Render(" ▶ PLAYING ")
	} else {
		transportPill = lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Amber).Render(" ❚❚ PAUSED ")
	}

	// Every row is strictly 44 cells wide:
	// Outer border: "╭" + 42 + "╮" = 44
	topBorder := shellSt.Render("╭" + strings.Repeat("─", 42) + "╮")

	// Label row: "│" (1) + "•" (1) + " " (1) + " A " (3) + "  " (2) + title (24) + "  " (2) + "CrO2" (4) + "  " (2) + " " (1) + "•" (1) + "│" (1) = 44
	// Let's sum interior = 42:
	// "•" (1) + " " (1) + " A " (3) + " " (1) + title(24) + " " (1) + "CrO2" (4) + " " (1) + "90" (2) + "  " (2) + " " (1) + "•" (1) = 42!
	// Even cleaner interior (42 cells):
	// "•" (1) + " " (1) + " A " (3) + "  " (2) + title(24) + " " (1) + "CrO2" (4) + " 90" (3) + " " (1) + " " (1) + "•" (1) = 42!
	tapeLen := lipgloss.NewStyle().Foreground(th.Muted).Background(th.HeaderBg).Render(" 90")
	labelRow := shellSt.Render("│") +
		screwSt.Render("•") +
		labelBgSt.Render(" ") + sideBadge + labelBgSt.Render("  ") + titleStyled + labelBgSt.Render(" ") + typeBadge + tapeLen + labelBgSt.Render("  ") +
		screwSt.Render("•") +
		shellSt.Render("│")

	// Racing stripe row: "│" (1) + " " (1) + stripe(40) + " " (1) + "│" (1) = 44
	stripeRow := shellSt.Render("│") + " " + renderRacingStripe(th, 40) + " " + shellSt.Render("│")

	// Window top: "│" (1) + "  " (2) + "╭" (1) + 36*"─" + "╮" (1) + "  " (2) + "│" (1) = 44
	winTop := shellSt.Render("│") + "  " + winBorder.Render("╭"+strings.Repeat("─", 36)+"╮") + "  " + shellSt.Render("│")

	// Window interior = 36 cells:
	// " " (1) + leftPack(3) + hub(5) + "  " (2) + center(13) + "  " (2) + hub(5) + rightPack(3) + " " (1) = 35? Let's make padding "  "(2) on edges or center(14)?
	// Check exact sum: 1 + 3 + 5 + 2 + 13 + 2 + 5 + 3 + 2 = 36! Wait: symmetric!
	// " " (1) + leftPack(3) + hub(5) + "  " (2) + center(14) + "  " (2) + hub(5) + rightPack(3) + " " (1) = 36!
	// Let's make motionStr 14 chars ("· ─ · ─ · ─ · " / " ─ · ─ · ─ · ─") and timeCounter 14 chars (" ═══ 01:42 ═══" -> " ══ 01:42 ══  " or "═══ 01:42 ═══ " -> "═══ 01:42 ═══" is 13, " ══ 01:42 ══ " is 13 -> pad with 1 space on left/right of hub -> " " (1) + leftPack(3) + " " (1) + hub(5) + " " (1) + center(14)...)
	// Easier & 100% symmetric: 36 = 1 + 3 + 5 + 2 + 14 + 2 + 5 + 3 + 1:
	// Center 14: " · ─ · ─ · ─ ·" / "─ · ─ · ─ · ─ " (both 14!), timeCounter: " ══ 01:42 ══  "? No, "═══ 01:42 ═══" is 13 — make window 35? No, outer is 44 so inner is 42 -> 42 - 4(margins) - 2(win borders) = 36 (even!).
	// With even center (14): " ═══ " (5) + "01:42" (5) + " ═══" (4)? Or " ══ 01:42 ══ " (13) -> use "══ 01:42 ══" (11) with "   " (3) -> wait: " ══ 01:42 ══  " is asymmetric.
	// Symmetric 14-char counter: "══[ 01:42 ]══" is 13; "══ [01:42] ══" is 13; "═══[01:42]═══" is 13; "═══[ 01:42 ]══" no!
	// Wait: "═[ 01:42 ]═" is 11, "──[ 01:42 ]──" is 13, "══  01:42  ══" is 13, "═══ 01:42 ═══" is 13!
	// To make the window interior 35 (odd -> 100% symmetric with 13-char center!):
	// Outer = 43! Or window margin = 2 on left, 2 on right, inner = 36 with 1-space gap:
	// Wait: 1 + 3 + 5 + 2 + 14 + 2 + 5 + 3 + 1 = 36!
	// What's a symmetric 14-char time display?
	// " ══  01:42 ══ " (no) -> "══ 01:42 ══" (11) -> " ═[ 01:42 ]═  " (no) -> "═══ 01:42 ════" (no).
	// Wait: "01:42" has 5 chars (ODD!), so ANY symmetric wrapper around 5 chars is ALWAYS ODD (e.g., 13 chars: " ══ 01:42 ══ ", or 11 chars: " ═ 01:42 ═ ")!
	// Therefore making the outer shell 43 cells wide (inner 41 -> margins 2+2 -> window border 1+1 -> window interior 35 = 1 + 3 + 5 + 2 + 13 + 2 + 5 + 3 + 1) makes EVERY SINGLE ELEMENT 100% MATHEMATICALLY SYMMETRIC!!
	// Let's verify 43 cells:
	// topBorder:  "╭" + 41*"─" + "╮" = 43
	// labelRow:   "│" + "•" + " " + " A " (3) + "  " + title(23) + " " + "CrO2"(4) + " 90"(3) + "  " + "•" + "│" = 1+1+1+3+2+23+1+4+3+2+1+1 = 43!
	// stripeRow:  "│" + " " + stripe(39) + " " + "│" = 43!
	// winTop:     "│" + "  " + "╭" + 35*"─" + "╮" + "  " + "│" = 43!
	// winRow:     "│" + "  " + "│" + " " + pack(3) + hub(5) + "  " + center(13) + "  " + hub(5) + pack(3) + " " + "│" + "  " + "│" = 1+2+1+1+3+5+2+13+2+5+3+1+1+2+1 = 43!
	// winBot:     "│" + "  " + "╰" + 35*"─" + "╯" + "  " + "│" = 43!
	// headRow:    "│" + "   " + "╱" + "  " + "○" + "   " + "◆" + "  " + pill(11) + "  " + "◆" + "   " + "○" + "  " + "╲" + "   " + "│"
	//             = 1 + 3 + 1 + 2 + 1 + 3 + 1 + 2 + 11 + 2 + 1 + 3 + 1 + 2 + 1 + 3 + 1 = 39! Add 2 spaces inside: "    " before ◆ and "    " after ◆ -> 41 -> +1 each side before ╱/╲ = 43!
	//             Verify: 1 + 4 + 1 + 2 + 1 + 4 + 1 + 2 + 11 + 2 + 1 + 4 + 1 + 2 + 1 + 4 + 1 = 43!! 100% SYMMETRIC!
	// botBorder:  "╰" + 4*"─" + "┴" + 31*"─" + "┴" + 4*"─" + "╯" = 1+4+1+31+1+4+1 = 43!!

	topBorder = shellSt.Render("╭" + strings.Repeat("─", 41) + "╮")

	labelTitle = m.cassetteLabelText(23)
	labelPad = max(0, 23-lipgloss.Width(labelTitle))
	titleStyled = lipgloss.NewStyle().Bold(true).Foreground(th.Text).Background(th.HeaderBg).Render(labelTitle + strings.Repeat(" ", labelPad))
	labelRow = shellSt.Render("│") +
		screwSt.Render("•") +
		labelBgSt.Render(" ") + sideBadge + labelBgSt.Render("  ") + titleStyled + labelBgSt.Render(" ") + typeBadge + tapeLen + labelBgSt.Render("  ") +
		screwSt.Render("•") +
		shellSt.Render("│")

	stripeRow = shellSt.Render("│") + " " + renderRacingStripe(th, 39) + " " + shellSt.Render("│")
	winTop = shellSt.Render("│") + "  " + winBorder.Render("╭"+strings.Repeat("─", 35)+"╮") + "  " + shellSt.Render("│")

	winRow := func(hubLine, centerText string, centerStyle lipgloss.Style) string {
		return shellSt.Render("│") + "  " + winBorder.Render("│") +
			winBg.Render(" ") +
			packSt.Render(leftPack) +
			hubSt.Render(hubLine) +
			winBg.Render("  ") +
			centerStyle.Render(centerText) +
			winBg.Render("  ") +
			hubSt.Render(hubLine) +
			packSt.Render(rightPack) +
			winBg.Render(" ") +
			winBorder.Render("│") + "  " + shellSt.Render("│")
	}

	winRow1 := winRow(rg.top, motionStr, motionSt)
	winRow2 := winRow(rg.mid, timeCounter, counterSt)
	winRow3 := winRow(rg.bot, motionStr, motionSt)
	winBot := shellSt.Render("│") + "  " + winBorder.Render("╰"+strings.Repeat("─", 35)+"╯") + "  " + shellSt.Render("│")

	headRow := shellSt.Render("│") +
		"    " + shellSt.Render("╱") +
		"  " + pinSt + "    " + beatLED + "  " + transportPill + "  " + beatLED + "    " + pinSt + "  " +
		shellSt.Render("╲") + "    " +
		shellSt.Render("│")

	botBorder := shellSt.Render("╰────┴───────────────────────────────┴────╯")

	lines := []string{
		topBorder,
		labelRow,
		stripeRow,
		winTop,
		winRow1,
		winRow2,
		winRow3,
		winBot,
		headRow,
		botBorder,
	}
	if boxHeight >= 12 {
		caption := lipgloss.NewStyle().Foreground(th.Muted).Italic(true).Render("        NASA TUI • ANALOG HI-FI DECK       ")
		lines = append(lines, caption)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderMediumCassette(progress float64) string {
	th := m.theme
	shellSt := lipgloss.NewStyle().Foreground(th.Purple)
	screwSt := lipgloss.NewStyle().Foreground(th.Muted)
	labelBgSt := lipgloss.NewStyle().Background(th.HeaderBg)
	sideBadge := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Amber).Render(" A ")
	typeBadge := lipgloss.NewStyle().Bold(true).Foreground(th.Cyan).Background(th.HeaderBg).Render("CrO2")

	labelTitle := m.cassetteLabelText(18)
	labelPad := max(0, 18-lipgloss.Width(labelTitle))
	titleStyled := lipgloss.NewStyle().Bold(true).Foreground(th.Text).Background(th.HeaderBg).Render(labelTitle + strings.Repeat(" ", labelPad))

	winBg := lipgloss.NewStyle().Background(th.DarkBg)
	hubSt := lipgloss.NewStyle().Bold(true).Foreground(th.Amber).Background(th.DarkBg)
	packSt := lipgloss.NewStyle().Foreground(th.Pink).Background(th.DarkBg)
	motionSt := lipgloss.NewStyle().Foreground(th.Cyan).Background(th.DarkBg)
	counterSt := lipgloss.NewStyle().Bold(true).Foreground(th.Phosphor).Background(th.DarkBg)

	rg := largeReelFrames[m.reelIndex%len(largeReelFrames)]
	leftPack, rightPack := tapePackRings(progress, 2)

	motionStr := "· ─ · ─ ·" // 9 chars
	if m.isPlaying {
		motionStr = tapeMotionShortFrames[m.reelIndex%len(tapeMotionShortFrames)]
	}
	timeCounter := fmt.Sprintf("═ %s ═", FormatTime(m.timePos)) // 9 chars

	ledHot := m.isPlaying && m.waveSmoothed > 0.62
	ledColor := th.Muted
	if ledHot {
		ledColor = th.AlertRed
	} else if m.isPlaying && m.waveSmoothed > 0.30 {
		ledColor = th.Amber
	}
	beatLED := lipgloss.NewStyle().Bold(ledHot).Foreground(ledColor).Render("◆")
	pinSt := lipgloss.NewStyle().Foreground(th.Muted).Render("○")

	var transportPill string
	if m.isPlaying {
		transportPill = lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Phosphor).Render(" ▶ PLAY  ")
	} else {
		transportPill = lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Amber).Render(" ❚❚ PAUSE")
	}

	// Strictly 35 cells wide on every row (inner = 33):
	// topBorder:  "╭" + 33*"─" + "╮" = 35
	// labelRow:   "│" + "•" + " " + " A "(3) + " " + title(18) + " " + "CrO2"(4) + "  " + " " + "•" + "│" = 1+1+1+3+1+18+1+4+2+1+1+1 = 35!
	// stripeRow:  "│" + " " + stripe(31) + " " + "│" = 35!
	// winRow:     "│" + "  " + pack(2) + " " + hub(5) + "  " + center(9) + "  " + hub(5) + " " + pack(2) + "  " + "│" = 1+2+2+1+5+2+9+2+5+1+2+2+1 = 35!
	// headRow:    "│" + "  " + "╱" + "  " + "○" + "  " + "◆" + "  " + pill(9) + "  " + "◆" + "  " + "○" + "  " + "╲" + "  " + "│" = 1+2+1+2+1+2+1+2+9+2+1+2+1+2+1+2+1 = 33 -> +1 before/after pill = 35!
	//             Verify: 1+2+1+2+1+2+1+3+9+3+1+2+1+2+1+2+1 = 35!
	// botBorder:  "╰──┴───────────────────────────┴──╯" = 1+2+1+27+1+2+1 = 35!

	topBorder := shellSt.Render("╭" + strings.Repeat("─", 33) + "╮")
	labelRow := shellSt.Render("│") +
		screwSt.Render("•") +
		labelBgSt.Render(" ") + sideBadge + labelBgSt.Render(" ") + titleStyled + labelBgSt.Render(" ") + typeBadge + labelBgSt.Render("   ") +
		screwSt.Render("•") +
		shellSt.Render("│")
	stripeRow := shellSt.Render("│") + " " + renderRacingStripe(th, 31) + " " + shellSt.Render("│")

	winRow := func(hubLine, centerText string, centerStyle lipgloss.Style) string {
		return shellSt.Render("│") + " " +
			winBg.Render(" ") +
			packSt.Render(leftPack) +
			winBg.Render(" ") +
			hubSt.Render(hubLine) +
			winBg.Render("  ") +
			centerStyle.Render(centerText) +
			winBg.Render("  ") +
			hubSt.Render(hubLine) +
			winBg.Render(" ") +
			packSt.Render(rightPack) +
			winBg.Render(" ") +
			" " + shellSt.Render("│")
	}

	headRow := shellSt.Render("│") +
		"  " + shellSt.Render("╱") +
		"  " + pinSt + "  " + beatLED + "   " + transportPill + "   " + beatLED + "  " + pinSt + "  " +
		shellSt.Render("╲") + "  " +
		shellSt.Render("│")

	botBorder := shellSt.Render("╰──┴───────────────────────────┴──╯")

	return strings.Join([]string{
		topBorder,
		labelRow,
		stripeRow,
		winRow(rg.top, motionStr, motionSt),
		winRow(rg.mid, timeCounter, counterSt),
		winRow(rg.bot, motionStr, motionSt),
		headRow,
		botBorder,
	}, "\n")
}

func (m *Model) renderCompactCassette() string {
	th := m.theme
	reel := m.styles.reel.Render(reelFrames[m.reelIndex])
	c := m.styles.cassette
	lines := make([]string, len(cassetteFrame))
	for i, line := range cassetteFrame {
		if i == 3 {
			lines[i] = fmt.Sprintf(line, reel, reel)
		} else if i == 2 {
			lines[i] = " " + renderRacingStripe(th, 20) + " "
		} else {
			lines[i] = c.Render(line)
		}
	}
	return strings.Join(lines, "\n")
}
