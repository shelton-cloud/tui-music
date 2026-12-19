package ui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Theme defines a complete semantic color palette for tuimusic.
// All UI components derive their colors from these slots so swapping themes
// re-skins the cassette deck, preset buttons, borders, and modals atomically.
type Theme struct {
	ID          string
	Name        string
	Description string

	Bg       color.Color // Primary panel background / base
	DarkBg   color.Color // Deeper inset / mantle background
	HeaderBg color.Color // Header / control bar / cursor surface
	Text     color.Color // Primary foreground text
	BadgeFg  color.Color // Foreground text on saturated keycap pills
	Phosphor color.Color // Active LEDs, playing indicator, wave visualizer, progress fill
	Amber    color.Color // Active header, cassette reels, decade bank badges, album text
	Pink     color.Color // Cassette shell, inactive header, decade borders, quit accent
	Cyan     color.Color // Track title, breadcrumb, cursor foreground, genre labels
	Purple   color.Color // Artist text, genre bank badges, queue border
	Muted    color.Color // Inactive borders, empty progress track, hints
	AlertRed color.Color // Errors and resize gate
}

type themeStyles struct {
	breadcrumb         lipgloss.Style
	paneHeaderActive   lipgloss.Style
	paneHeaderInactive lipgloss.Style
	statusBar          lipgloss.Style
	cassette           lipgloss.Style
	reel               lipgloss.Style
	wave               lipgloss.Style
	title              lipgloss.Style
	artist             lipgloss.Style
	album              lipgloss.Style
	currentTrack       lipgloss.Style
	cursorRow          lipgloss.Style
}

func buildThemeStyles(t Theme) themeStyles {
	return themeStyles{
		breadcrumb: lipgloss.NewStyle().
			Background(t.HeaderBg).
			Foreground(t.Cyan).
			Italic(true).
			Padding(0, 1),

		paneHeaderActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Amber).
			Background(t.HeaderBg).
			Padding(0, 1),

		paneHeaderInactive: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Pink).
			Background(t.HeaderBg).
			Padding(0, 1),

		statusBar: lipgloss.NewStyle().
			Bold(true).
			Background(t.Purple).
			Foreground(t.BadgeFg).
			Padding(0, 1),

		cassette: lipgloss.NewStyle().
			Foreground(t.Pink),

		reel: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Amber),

		wave: lipgloss.NewStyle().
			Foreground(t.Phosphor),

		title: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Cyan),

		artist: lipgloss.NewStyle().
			Foreground(t.Purple),

		album: lipgloss.NewStyle().
			Foreground(t.Amber),

		currentTrack: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Phosphor),

		cursorRow: lipgloss.NewStyle().
			Background(t.HeaderBg).
			Foreground(t.Cyan),
	}
}

// BuiltInThemes lists the curated retro hardware and classic editor palettes.
// Catppuccin Mocha is index 0 and remains the default theme.
var BuiltInThemes = []Theme{
	{
		ID:          "mocha",
		Name:        "Catppuccin Mocha",
		Description: "Warm pastel CRT glow (default)",
		Bg:          lipgloss.Color("#1e1e2e"),
		DarkBg:      lipgloss.Color("#181825"),
		HeaderBg:    lipgloss.Color("#313244"),
		Text:        lipgloss.Color("#cdd6f4"),
		BadgeFg:     lipgloss.Color("#181825"),
		Phosphor:    lipgloss.Color("#a6e3a1"),
		Amber:       lipgloss.Color("#fab387"),
		Pink:        lipgloss.Color("#f5c2e7"),
		Cyan:        lipgloss.Color("#89dceb"),
		Purple:      lipgloss.Color("#cba6f7"),
		Muted:       lipgloss.Color("#6c7086"),
		AlertRed:    lipgloss.Color("#f38ba8"),
	},
	{
		ID:          "vfd",
		Name:        "Hi-Fi VFD",
		Description: "80s stereo receiver vacuum fluorescent display",
		Bg:          lipgloss.Color("#0e1318"),
		DarkBg:      lipgloss.Color("#090d11"),
		HeaderBg:    lipgloss.Color("#18222c"),
		Text:        lipgloss.Color("#e0fbfc"),
		BadgeFg:     lipgloss.Color("#090d11"),
		Phosphor:    lipgloss.Color("#00f5d4"),
		Amber:       lipgloss.Color("#ff8c42"),
		Pink:        lipgloss.Color("#4cc9f0"),
		Cyan:        lipgloss.Color("#90f1ef"),
		Purple:      lipgloss.Color("#4895ef"),
		Muted:       lipgloss.Color("#5c7080"),
		AlertRed:    lipgloss.Color("#ff4d6d"),
	},
	{
		ID:          "synthwave",
		Name:        "Synthwave Outrun",
		Description: "Hot magenta cassette shell & laser cyan reels",
		Bg:          lipgloss.Color("#1a102b"),
		DarkBg:      lipgloss.Color("#120a20"),
		HeaderBg:    lipgloss.Color("#2b1b47"),
		Text:        lipgloss.Color("#f4e8ff"),
		BadgeFg:     lipgloss.Color("#120a20"),
		Phosphor:    lipgloss.Color("#05ffa1"),
		Amber:       lipgloss.Color("#ffbe0b"),
		Pink:        lipgloss.Color("#ff2a85"),
		Cyan:        lipgloss.Color("#00f0ff"),
		Purple:      lipgloss.Color("#b967ff"),
		Muted:       lipgloss.Color("#7a6899"),
		AlertRed:    lipgloss.Color("#ff3864"),
	},
	{
		ID:          "amber",
		Name:        "Amber Phosphor CRT",
		Description: "Vintage P3 monochrome studio oscilloscope",
		Bg:          lipgloss.Color("#140f07"),
		DarkBg:      lipgloss.Color("#0d0904"),
		HeaderBg:    lipgloss.Color("#261c0d"),
		Text:        lipgloss.Color("#ffcf70"),
		BadgeFg:     lipgloss.Color("#0d0904"),
		Phosphor:    lipgloss.Color("#ffb000"),
		Amber:       lipgloss.Color("#ffd166"),
		Pink:        lipgloss.Color("#ff9500"),
		Cyan:        lipgloss.Color("#ffe08a"),
		Purple:      lipgloss.Color("#d98200"),
		Muted:       lipgloss.Color("#7a5a2b"),
		AlertRed:    lipgloss.Color("#ff5c33"),
	},
	{
		ID:          "gruvbox",
		Name:        "Gruvbox Console",
		Description: "Warm analog wood-grain mixing desk",
		Bg:          lipgloss.Color("#282828"),
		DarkBg:      lipgloss.Color("#1d2021"),
		HeaderBg:    lipgloss.Color("#3c3836"),
		Text:        lipgloss.Color("#ebdbb2"),
		BadgeFg:     lipgloss.Color("#1d2021"),
		Phosphor:    lipgloss.Color("#b8bb26"),
		Amber:       lipgloss.Color("#fe8019"),
		Pink:        lipgloss.Color("#d3869b"),
		Cyan:        lipgloss.Color("#8ec07c"),
		Purple:      lipgloss.Color("#fabd2f"),
		Muted:       lipgloss.Color("#928374"),
		AlertRed:    lipgloss.Color("#fb4934"),
	},
	{
		ID:          "tokyo",
		Name:        "Tokyo Night",
		Description: "Deep midnight indigo & electric blue neon",
		Bg:          lipgloss.Color("#1a1b26"),
		DarkBg:      lipgloss.Color("#16161e"),
		HeaderBg:    lipgloss.Color("#24283b"),
		Text:        lipgloss.Color("#c0caf5"),
		BadgeFg:     lipgloss.Color("#16161e"),
		Phosphor:    lipgloss.Color("#9ece6a"),
		Amber:       lipgloss.Color("#e0af68"),
		Pink:        lipgloss.Color("#f7768e"),
		Cyan:        lipgloss.Color("#7dcfff"),
		Purple:      lipgloss.Color("#bb9af7"),
		Muted:       lipgloss.Color("#565f89"),
		AlertRed:    lipgloss.Color("#f7768e"),
	},
	{
		ID:          "dracula",
		Name:        "Dracula",
		Description: "High-contrast gothic purple, pink & acid green",
		Bg:          lipgloss.Color("#282a36"),
		DarkBg:      lipgloss.Color("#21222c"),
		HeaderBg:    lipgloss.Color("#44475a"),
		Text:        lipgloss.Color("#f8f8f2"),
		BadgeFg:     lipgloss.Color("#21222c"),
		Phosphor:    lipgloss.Color("#50fa7b"),
		Amber:       lipgloss.Color("#ffb86c"),
		Pink:        lipgloss.Color("#ff79c6"),
		Cyan:        lipgloss.Color("#8be9fd"),
		Purple:      lipgloss.Color("#bd93f9"),
		Muted:       lipgloss.Color("#6272a4"),
		AlertRed:    lipgloss.Color("#ff5555"),
	},
	{
		ID:          "latte",
		Name:        "Catppuccin Latte",
		Description: "Crisp daytime studio light theme",
		Bg:          lipgloss.Color("#eff1f5"),
		DarkBg:      lipgloss.Color("#e6e9ef"),
		HeaderBg:    lipgloss.Color("#ccd0da"),
		Text:        lipgloss.Color("#4c4f69"),
		BadgeFg:     lipgloss.Color("#eff1f5"),
		Phosphor:    lipgloss.Color("#40a02b"),
		Amber:       lipgloss.Color("#fe640b"),
		Pink:        lipgloss.Color("#ea76cb"),
		Cyan:        lipgloss.Color("#04a5e5"),
		Purple:      lipgloss.Color("#8839ef"),
		Muted:       lipgloss.Color("#6c6f85"),
		AlertRed:    lipgloss.Color("#d20f39"),
	},
}

// ThemeIDs returns the ordered list of built-in theme IDs for CLI help and validation.
func ThemeIDs() []string {
	ids := make([]string, len(BuiltInThemes))
	for i, th := range BuiltInThemes {
		ids[i] = th.ID
	}
	return ids
}

// FindTheme looks up a built-in theme by ID or display name (case-insensitive).
func FindTheme(query string) (Theme, int, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return Theme{}, -1, false
	}
	for i, th := range BuiltInThemes {
		if strings.ToLower(th.ID) == q || strings.ToLower(th.Name) == q {
			return th, i, true
		}
	}
	return Theme{}, -1, false
}

// DefaultConfigPath returns the user config path for persisting UI preferences such as theme.
func DefaultConfigPath() string {
	if envPath := strings.TrimSpace(os.Getenv("TUI_MUSIC_CONFIG")); envPath != "" {
		return envPath
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "tuimusic", "config.json")
	}
	return "config.json"
}

type uiConfig struct {
	Theme string `json:"theme,omitempty"`
}

// LoadSavedTheme reads the persisted theme ID from disk, returning "" if unavailable.
func LoadSavedTheme(filePath string) string {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return ""
	}
	var cfg uiConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.Theme)
}

// SaveTheme persists the selected theme ID to filePath, creating parent directories if needed.
func SaveTheme(filePath, themeID string) error {
	if filePath == "" {
		return nil
	}
	if dir := filepath.Dir(filePath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	raw := make(map[string]any)
	if existing, err := os.ReadFile(filePath); err == nil {
		_ = json.Unmarshal(existing, &raw)
	}
	raw["theme"] = themeID
	out, err := json.MarshalIndent(raw, "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(filePath, out, 0o644)
}

// SetConfigPath overrides the config file path used to persist theme preferences (useful for testing).
func (m *Model) SetConfigPath(path string) {
	m.configPath = path
}

// SetTheme applies a theme by ID or display name. Returns true if the theme was found.
func (m *Model) SetTheme(idOrName string) bool {
	th, idx, ok := FindTheme(idOrName)
	if !ok {
		return false
	}
	m.theme = th
	m.themeIndex = idx
	m.styles = buildThemeStyles(th)
	return true
}

// ActiveTheme returns the currently active Theme.
func (m *Model) ActiveTheme() Theme {
	return m.theme
}

func (m *Model) applyThemeByIndex(idx int) {
	if idx < 0 || idx >= len(BuiltInThemes) {
		return
	}
	m.themeIndex = idx
	m.theme = BuiltInThemes[idx]
	m.styles = buildThemeStyles(m.theme)
}

func (m *Model) openThemeModal() {
	m.themeOpen = true
	m.themeBeforeOpen = m.themeIndex
	m.themeCursor = m.themeIndex
}

func (m *Model) updateThemeModal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "t", "q":
		// Cancel and revert to the theme that was active before opening the picker.
		m.applyThemeByIndex(m.themeBeforeOpen)
		m.themeOpen = false
		return m, nil

	case "up", "k":
		if m.themeCursor > 0 {
			m.themeCursor--
		} else {
			m.themeCursor = len(BuiltInThemes) - 1
		}
		m.applyThemeByIndex(m.themeCursor)
		return m, nil

	case "down", "j":
		m.themeCursor = (m.themeCursor + 1) % len(BuiltInThemes)
		m.applyThemeByIndex(m.themeCursor)
		return m, nil

	case "enter":
		m.applyThemeByIndex(m.themeCursor)
		m.themeOpen = false
		if m.configPath != "" {
			_ = SaveTheme(m.configPath, m.theme.ID)
		}
		m.breadcrumb = fmt.Sprintf("󰏘 THEME APPLIED: %s", strings.ToUpper(m.theme.Name))
		return m, nil
	}
	return m, nil
}

func renderThemeSwatches(th Theme) string {
	swatches := []color.Color{
		th.Phosphor,
		th.Cyan,
		th.Purple,
		th.Pink,
		th.Amber,
		th.AlertRed,
	}
	var b strings.Builder
	for i, c := range swatches {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render("██"))
	}
	return b.String()
}

func (m *Model) renderThemeModal() string {
	th := m.theme
	modalWidth := (m.width * 76) / 100
	if modalWidth < 56 {
		modalWidth = m.width - 2
	}
	if modalWidth > 88 {
		modalWidth = 88
	}
	modalHeight := (m.height * 82) / 100
	if modalHeight < 13 {
		modalHeight = m.height - 2
	}
	if modalHeight > 24 {
		modalHeight = 24
	}

	innerWidth := max(20, modalWidth-4)
	listInnerWidth := max(16, innerWidth-2)

	title := lipgloss.NewStyle().Bold(true).Foreground(th.Pink).Render(
		truncateStr("󰏘 SELECT DECK THEME — LIVE PREVIEW", innerWidth),
	)
	subtitle := lipgloss.NewStyle().Foreground(th.Amber).Render(
		truncateStr(fmt.Sprintf("%s • %s", th.Name, th.Description), innerWidth),
	)

	swatchW := 17 // 6 x "██" + 5 spaces
	nameW := max(12, listInnerWidth-swatchW-6)

	maxListRows := len(BuiltInThemes)
	if modalHeight < 18 {
		maxListRows = max(3, modalHeight-8)
	}
	start, end := visibleWindow(m.themeCursor, len(BuiltInThemes), maxListRows)

	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		cand := BuiltInThemes[i]
		marker := "  "
		if i == m.themeCursor {
			marker = "▶ "
		}
		savedDot := "  "
		if i == m.themeBeforeOpen {
			savedDot = "● "
		}
		label := truncateStr(cand.Name, nameW)
		pad := max(1, nameW-lipgloss.Width(label)+1)
		swatches := renderThemeSwatches(cand)

		if i == m.themeCursor {
			leftText := marker + savedDot + label + strings.Repeat(" ", pad)
			leftStyled := lipgloss.NewStyle().
				Bold(true).
				Background(th.HeaderBg).
				Foreground(th.Cyan).
				Render(leftText)
			// Keep swatch foregrounds vivid over the highlighted row background.
			rowPad := max(0, listInnerWidth-lipgloss.Width(leftText)-swatchW)
			tail := lipgloss.NewStyle().Background(th.HeaderBg).Render(strings.Repeat(" ", rowPad))
			rows = append(rows, leftStyled+swatches+tail)
		} else {
			leftText := marker + savedDot + label + strings.Repeat(" ", pad)
			leftStyled := lipgloss.NewStyle().Foreground(th.Text).Render(leftText)
			rows = append(rows, leftStyled+swatches)
		}
	}

	listBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(th.Purple).
		Width(innerWidth).
		Render(strings.Join(rows, "\n"))

	parts := []string{title, subtitle, listBox}

	// Render a compact live deck preview bar when vertical space permits.
	if modalHeight >= 19 {
		reel := m.styles.reel.Render(reelFrames[m.reelIndex])
		deckChip := m.styles.cassette.Render("╔═[") + reel + m.styles.cassette.Render("──") + reel + m.styles.cassette.Render("]═╗")
		btnGenre := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Purple).Render("[1]") +
			lipgloss.NewStyle().Bold(true).Foreground(th.Cyan).Background(th.HeaderBg).Render(" ROCK ")
		btnActive := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Phosphor).Render("●[8]") +
			lipgloss.NewStyle().Bold(true).Foreground(th.Phosphor).Background(th.HeaderBg).Render(" 80s ")
		previewBar := m.renderProgressBar(64.0, max(10, innerWidth-42))
		previewLine := deckChip + "  " + btnGenre + " " + btnActive + "  " + previewBar
		parts = append(parts, lipgloss.NewStyle().MaxWidth(innerWidth).Render(previewLine))
	}

	footer := lipgloss.NewStyle().Foreground(th.Muted).Render(
		truncateStr("[↑/↓] Preview Live   [ENTER] Apply & Save   [ESC] Cancel", innerWidth),
	)
	parts = append(parts, footer)

	modalBox := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(th.Phosphor).
		Padding(0, 1).
		Width(modalWidth).
		Render(lipgloss.JoinVertical(lipgloss.Left, parts...))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modalBox)
}
