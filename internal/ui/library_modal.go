package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tui-music/internal/library"
)

func (m *Model) openLibraryModal() {
	m.libraryOpen = true
	m.libraryStatus = ""
}

func (m *Model) updateLibraryModal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "m", "q":
		m.libraryOpen = false
		return m, nil

	case "tab", "left", "right":
		if m.leftMode == modeMixtape {
			m.leftMode = modeNASTree
		} else {
			m.leftMode = modeMixtape
		}
		m.libraryStatus = ""
		return m, nil

	case "1":
		m.leftMode = modeNASTree
		m.libraryStatus = ""
		return m, nil

	case "2":
		m.leftMode = modeMixtape
		m.libraryStatus = ""
		return m, nil

	case "up", "k":
		if m.leftMode == modeMixtape {
			if m.mixtapeCursor > 0 {
				m.mixtapeCursor--
			}
		} else {
			m.tree.MoveUp()
		}
		return m, nil

	case "down", "j":
		if m.leftMode == modeMixtape {
			if m.mixtapeCursor+1 < len(m.favorites) {
				m.mixtapeCursor++
			}
		} else {
			m.tree.MoveDown()
		}
		return m, nil

	case "a":
		// Queue highlighted track without closing the drawer or interrupting playback.
		if m.leftMode == modeMixtape {
			if m.mixtapeCursor >= 0 && m.mixtapeCursor < len(m.favorites) {
				fav := m.favorites[m.mixtapeCursor]
				m.addTrackToQueue(fav, false)
				m.libraryStatus = fmt.Sprintf("Queued: %s - %s", fav.Title, fav.Artist)
			}
			return m, nil
		}
		if m.tree.Cursor >= 0 && m.tree.Cursor < len(m.tree.Visible) {
			node := m.tree.Visible[m.tree.Cursor].Node
			if node.Kind == library.NodeTrack && node.Song != nil {
				track := library.TrackFromSong(*node.Song)
				m.addTrackToQueue(track, false)
				m.libraryStatus = fmt.Sprintf("Queued: %s - %s", track.Title, track.Artist)
			}
		}
		return m, nil

	case "enter":
		if m.leftMode == modeMixtape {
			if m.mixtapeCursor >= 0 && m.mixtapeCursor < len(m.favorites) {
				fav := m.favorites[m.mixtapeCursor]
				m.libraryOpen = false
				return m, m.playOrQueueImmediate(fav)
			}
			return m, nil
		}
		if song := m.tree.Activate(); song != nil {
			track := library.TrackFromSong(*song)
			m.addTrackToQueue(track, true)
			dirName := strings.ToUpper(filepath.Base(filepath.Dir(song.Path)))
			m.breadcrumb = fmt.Sprintf("NAS > %s > %s", dirName, filepath.Base(song.Path))
			m.libraryOpen = false
			if m.showLyrics {
				return m, m.fetchLyricsCmd(m.trackTitle, m.trackArtist)
			}
		}
		return m, nil
	}
	return m, nil
}

func (m *Model) renderLibraryModal() string {
	th := m.theme
	modalWidth := (m.width * 82) / 100
	if modalWidth < 54 {
		modalWidth = m.width - 2
	}
	if modalWidth > 104 {
		modalWidth = 104
	}
	modalHeight := (m.height * 82) / 100
	if modalHeight < 12 {
		modalHeight = m.height - 2
	}

	innerWidth := max(20, modalWidth-4)
	listInnerWidth := max(16, innerWidth-2)

	nasLabel := fmt.Sprintf(" [1] 󰙅 NAS LIBRARY (%d) ", len(m.allSongs))
	if !m.nasMounted {
		nasLabel = " [1] 󰙅 NAS LIBRARY (OFFLINE) "
	}
	mixLabel := fmt.Sprintf(" [2] ★ MIXTAPE (%d) ", len(m.favorites))

	activeTabSt := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Phosphor)
	inactiveTabSt := lipgloss.NewStyle().Bold(true).Foreground(th.Cyan).Background(th.HeaderBg)

	var nasTab, mixTab string
	if m.leftMode == modeNASTree {
		nasTab = activeTabSt.Render(nasLabel)
		mixTab = inactiveTabSt.Render(mixLabel)
	} else {
		nasTab = inactiveTabSt.Render(nasLabel)
		mixTab = activeTabSt.Render(mixLabel)
	}
	tabRow := truncateStr(nasTab+"  "+mixTab, innerWidth)

	statusText := "Browse Artist → Album → Track or your saved Mixtape"
	if m.libraryStatus != "" {
		statusText = m.libraryStatus
	}
	statusView := lipgloss.NewStyle().Foreground(th.Amber).Render(truncateStr(statusText, innerWidth))

	listRows := max(3, modalHeight-8)
	var rows []string

	if m.leftMode == modeMixtape {
		if len(m.favorites) == 0 {
			rows = []string{
				lipgloss.NewStyle().Foreground(th.Cyan).Render(truncateStr(" ★ Your Mixtape is empty.", listInnerWidth)),
				lipgloss.NewStyle().Foreground(th.Muted).Render(truncateStr("   Press [F] on any track to dub it to your Mixtape.", listInnerWidth)),
				lipgloss.NewStyle().Foreground(th.Muted).Render(truncateStr("   Press [TAB] or [1] to browse your NAS Library Tree.", listInnerWidth)),
			}
		} else {
			start, end := visibleWindow(m.mixtapeCursor, len(m.favorites), listRows)
			for i := start; i < end; i++ {
				fav := m.favorites[i]
				badge := "[YT]"
				if fav.IsLocal {
					badge = "[NAS]"
				}
				line := truncateStr(fmt.Sprintf(" ★ %s %s - %s", badge, fav.Title, fav.Artist), listInnerWidth)
				if i == m.mixtapeCursor {
					line = m.styles.cursorRow.Width(listInnerWidth).MaxHeight(1).Render(line)
				} else {
					line = lipgloss.NewStyle().Foreground(th.Text).Render(line)
				}
				rows = append(rows, line)
			}
		}
	} else {
		if len(m.tree.Visible) == 0 {
			rows = []string{
				lipgloss.NewStyle().Foreground(th.Muted).Render(truncateStr(" (No songs loaded in songs.json — press [/] for YouTube Music)", listInnerWidth)),
			}
		} else {
			start, end := visibleWindow(m.tree.Cursor, len(m.tree.Visible), listRows)
			for i := start; i < end; i++ {
				flat := m.tree.Visible[i]
				indent := strings.Repeat("  ", flat.Depth)
				var icon string
				switch flat.Node.Kind {
				case library.NodeArtist, library.NodeAlbum:
					if flat.Node.Expanded {
						icon = "▾ 📁 "
					} else {
						icon = "▸ 📁 "
					}
				case library.NodeTrack:
					icon = "  ♪ "
				}
				line := truncateStr(indent+icon+flat.Node.Label, listInnerWidth)
				if i == m.tree.Cursor {
					line = m.styles.cursorRow.Width(listInnerWidth).MaxHeight(1).Render(line)
				} else {
					line = lipgloss.NewStyle().Foreground(th.Text).Render(line)
				}
				rows = append(rows, line)
			}
		}
	}

	listBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(th.Cyan).
		Width(innerWidth).
		Height(listRows + 2).
		MaxHeight(listRows + 2).
		Render(strings.Join(rows, "\n"))

	help := lipgloss.NewStyle().Foreground(th.Muted).Render(
		truncateStr("[ENTER] Play / Expand   [A] Queue Next   [TAB] Switch Tab   [ESC] Close", innerWidth),
	)

	content := lipgloss.JoinVertical(lipgloss.Left, tabRow, statusView, listBox, help)
	modalBox := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(th.Phosphor).
		Padding(0, 1).
		Width(modalWidth).
		Render(content)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modalBox)
}
