package ui

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"tui-music/internal/library"
	"tui-music/internal/player"
	"tui-music/internal/youtube"
)

// PlayerBackend abstracts the mpv IPC client so the UI can be tested without audio hardware.
type PlayerBackend interface {
	Play(source string) error
	TogglePause() error
	Stop() error
	Seek(seconds float64) error
	Duration() float64
	TimePos() float64
	Paused() bool
	Title() string
	Artist() string
	PeakLevel() float64
	Updates() <-chan player.State
	Close() error
}

// VolumeController is an optional extension implemented by player.Client for volume control.
type VolumeController interface {
	Volume() float64
	SetVolume(vol float64) error
	AdjustVolume(delta float64) error
}

// SearchFunc resolves a YouTube Music search query into results.
type SearchFunc func(ctx context.Context, query string) ([]youtube.Result, error)

// RadioFunc resolves a seed YouTube VideoID into an "Up Next" radio track list.
type RadioFunc func(ctx context.Context, videoID string, limit int) ([]youtube.Result, error)

// LyricsFunc resolves track title and artist into synced or plain lyric lines.
type LyricsFunc func(ctx context.Context, title, artist string) ([]youtube.LyricLine, error)

type paneFocus int

const (
	focusQueue paneFocus = iota
	focusTree
)

type leftPaneMode int

const (
	modeMixtape leftPaneMode = iota
	modeNASTree
)

var (
	cassetteFrame = []string{
		" ╔══════════════════╗ ",
		" ║ 󰓠  NASA TUI      ║ ",
		" ╟──┬────────────┬──╢ ",
		" ║  │  %s      %s  │  ║ ",
		" ║  ╰────────────╯  ║ ",
		" ╚══════╗    ╔══════╝ ",
		"        ╚════╝        ",
	}
	reelFrames = []string{"◐", "◓", "◑", "◒"}
)

type tickMsg time.Time
type playerStateMsg player.State
type searchResultsMsg struct {
	results []youtube.Result
	err     error
}
type radioResultsMsg struct {
	seedVideoID string
	results     []youtube.Result
	err         error
}
type lyricsResultMsg struct {
	title  string
	artist string
	lines  []youtube.LyricLine
	err    error
}

// Model is the Bubble Tea state model for tui-music.
type Model struct {
	player     PlayerBackend
	searchFn   SearchFunc
	radioFn    RadioFunc
	lyricsFn   LyricsFunc
	allSongs   []library.Song
	tree       *library.Tree
	queue      *library.Queue
	queueIndex int
	focus      paneFocus
	leftMode   leftPaneMode
	nasMounted bool

	favorites     []library.Track
	favoritesPath string
	mixtapeCursor int

	autoRadio     bool
	radioFetching bool
	lastRadioSeed string

	showLyrics    bool
	lyricsLoading bool
	lyricsKey     string
	lyricsLines   []youtube.LyricLine

	width      int
	height     int
	breadcrumb string

	isPlaying       bool
	isTransitioning bool
	trackTitle      string
	trackArtist     string
	trackAlbum      string
	timePos         float64
	duration      float64
	volume        float64
	peakLevel     float64
	rmsLevel      float64
	hasAudioLevel bool

	reelIndex    int
	tickCounter  int
	wavePhase    float64
	waveHistory  []float64
	waveFloor    float64
	waveCeiling  float64
	waveSmoothed float64

	// Search modal state
	searchOpen    bool
	searchInput   textinput.Model
	searchStatus  string
	searchResults []youtube.Result
	searchCursor  int

	// On-demand Library & Mixtape drawer modal state
	libraryOpen   bool
	libraryStatus string

	// Static 0-9 preset command strip state
	activePreset  string
	presetLoading string

	// Theme & interactive picker modal state
	theme           Theme
	themeIndex      int
	styles          themeStyles
	configPath      string
	themeOpen       bool
	themeCursor     int
	themeBeforeOpen int

	rng *rand.Rand
}

// NewModel constructs the Bubble Tea Model with the provided player backend and song index.
func NewModel(p PlayerBackend, songs []library.Song, searchFn SearchFunc) *Model {
	return NewModelWithNAS(p, songs, searchFn, len(songs) > 0)
}

// NewModelWithNAS constructs the Bubble Tea Model with explicit NAS availability so
// startup does not queue, stat, or play unmounted NAS tracks when nasMounted is false.
func NewModelWithNAS(p PlayerBackend, songs []library.Song, searchFn SearchFunc, nasMounted bool) *Model {
	if searchFn == nil {
		searchFn = youtube.Search
	}
	ti := textinput.New()
	ti.Placeholder = "Search YouTube Music for a song, artist, or mix..."
	ti.CharLimit = 120
	ti.SetWidth(50)

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	q := library.NewQueue()
	if nasMounted && len(songs) > 0 {
		q.LoadInitialFromLibrary(songs, rng)
	}

	favPath := library.DefaultFavoritesPath()
	favs, _ := library.LoadFavorites(favPath)

	cfgPath := DefaultConfigPath()
	initialTheme := BuiltInThemes[0]
	initialThemeIdx := 0
	if envTheme := strings.TrimSpace(os.Getenv("TUI_MUSIC_THEME")); envTheme != "" {
		if th, idx, ok := FindTheme(envTheme); ok {
			initialTheme, initialThemeIdx = th, idx
		}
	} else if savedTheme := LoadSavedTheme(cfgPath); savedTheme != "" {
		if th, idx, ok := FindTheme(savedTheme); ok {
			initialTheme, initialThemeIdx = th, idx
		}
	}

	leftMode := modeNASTree
	if !nasMounted || len(songs) == 0 {
		leftMode = modeMixtape
	}

	vol := 100.0
	if vc, ok := p.(VolumeController); ok {
		if v := vc.Volume(); v > 0 {
			vol = v
		}
	}

	m := &Model{
		player:        p,
		searchFn:      searchFn,
		radioFn:       youtube.FetchRadio,
		lyricsFn:      youtube.FetchLyrics,
		allSongs:      songs,
		tree:          library.NewTree(songs),
		queue:         q,
		focus:         focusQueue,
		leftMode:      leftMode,
		nasMounted:    nasMounted,
		favorites:     favs,
		favoritesPath: favPath,
		autoRadio:     true,
		width:         80,
		height:        24,
		breadcrumb:    "󰎆 NASA TUI",
		trackTitle:    "No Track Playing",
		trackArtist:   "",
		trackAlbum:    "",
		volume:        vol,
		waveHistory:   make([]float64, 100),
		searchInput:   ti,
		theme:         initialTheme,
		themeIndex:    initialThemeIdx,
		styles:        buildThemeStyles(initialTheme),
		configPath:    cfgPath,
		rng:           rng,
	}

	if !nasMounted {
		m.ConfigurePrimaryYTMusic(false)
		return m
	}

	if len(m.queue.Items) > 0 {
		m.playTrack(0)
	} else if len(m.favorites) > 0 {
		for _, fav := range m.favorites {
			m.queue.Add(fav, false)
		}
		m.playTrack(0)
	}
	return m
}

// ConfigurePrimaryYTMusic configures the model at startup when YouTube Music is primary
// and checks whether the local NAS mount is actually reachable.
func (m *Model) ConfigurePrimaryYTMusic(nasMounted bool) {
	m.nasMounted = nasMounted
	if !nasMounted {
		m.leftMode = modeMixtape
		hadItems := len(m.queue.Items) > 0
		// Clear unmounted NAS tracks from the startup queue so we don't queue unplayable paths
		m.queue.Items = nil
		m.queue.CurrentIndex = -1
		m.queueIndex = 0
		m.isPlaying = false
		if hadItems && m.player != nil {
			_ = m.player.Stop()
		}
		if len(m.favorites) > 0 {
			for _, fav := range m.favorites {
				if !fav.IsLocal || fileExists(fav.Source) {
					m.queue.Add(fav, false)
				}
			}
		}
		if len(m.queue.Items) > 0 {
			m.playTrack(0)
		} else {
			m.trackTitle = "Press [/] to Search YouTube Music"
			m.trackArtist = "YouTube Music Primary • NAS Offline"
			m.trackAlbum = "Ready"
			m.breadcrumb = "󰎆 YT MUSIC PRIMARY (NAS OFFLINE — PRESS [/] TO SEARCH)"
		}
	}
}

func fileExists(p string) bool {
	return library.PathExistsFast(p)
}

// SetRadioFunc overrides the YouTube Music Auto-Radio fetcher (useful for testing).
func (m *Model) SetRadioFunc(fn RadioFunc) {
	m.radioFn = fn
}

// SetLyricsFunc overrides the lyrics fetcher (useful for testing).
func (m *Model) SetLyricsFunc(fn LyricsFunc) {
	m.lyricsFn = fn
}

// SetFavoritesPath overrides the file path used to persist favorites (useful for testing).
func (m *Model) SetFavoritesPath(path string) {
	m.favoritesPath = path
	if favs, err := library.LoadFavorites(path); err == nil {
		m.favorites = favs
	}
}

// Init starts the animation ticker and subscribes to non-blocking mpv state updates.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(),
		waitForPlayerState(m.player),
	)
}

func tickCmd() tea.Cmd {
	return tea.Tick(60*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func waitForPlayerState(p PlayerBackend) tea.Cmd {
	if p == nil {
		return nil
	}
	ch := p.Updates()
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		st, ok := <-ch
		if !ok {
			return nil
		}
		return playerStateMsg(st)
	}
}

func (m *Model) fetchRadioCmd(videoID string) tea.Cmd {
	if m.radioFn == nil || videoID == "" || m.radioFetching || m.lastRadioSeed == videoID {
		return nil
	}
	m.radioFetching = true
	m.lastRadioSeed = videoID
	fn := m.radioFn
	return func() tea.Msg {
		res, err := fn(context.Background(), videoID, 15)
		return radioResultsMsg{seedVideoID: videoID, results: res, err: err}
	}
}

func (m *Model) fetchLyricsCmd(title, artist string) tea.Cmd {
	if m.lyricsFn == nil || title == "" || title == "No Track Playing" {
		return nil
	}
	key := strings.ToLower(strings.TrimSpace(title) + "|" + strings.TrimSpace(artist))
	if m.lyricsKey == key && (m.lyricsLoading || len(m.lyricsLines) > 0) {
		return nil
	}
	m.lyricsKey = key
	m.lyricsLoading = true
	m.lyricsLines = nil
	fn := m.lyricsFn
	return func() tea.Msg {
		lines, err := fn(context.Background(), title, artist)
		return lyricsResultMsg{title: title, artist: artist, lines: lines, err: err}
	}
}

// Update handles keyboard input, terminal resizes, animation ticks, and mpv IPC updates.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		m.tickCounter++
		// Advance cassette reels every ~240ms (3 ticks * 80ms) while playing
		if m.isPlaying && m.tickCounter%3 == 0 {
			m.reelIndex = (m.reelIndex + 1) % len(reelFrames)
		}
		m.stepWaveVisualizer()
		return m, tickCmd()

	case playerStateMsg:
		cmd := m.applyPlayerState(player.State(msg))
		return m, tea.Batch(waitForPlayerState(m.player), cmd)

	case searchResultsMsg:
		if msg.err != nil {
			m.searchStatus = fmt.Sprintf("Search error: %v", msg.err)
		} else {
			m.searchResults = msg.results
			m.searchCursor = 0
			m.searchStatus = fmt.Sprintf("Found %d results — [ENTER] Play Now | [TAB] Queue Next", len(msg.results))
		}
		return m, nil

	case radioResultsMsg:
		m.radioFetching = false
		if msg.err == nil && len(msg.results) > 0 {
			added := 0
			for _, r := range msg.results {
				track := r.ToTrack()
				if !m.isTrackInQueue(track) {
					m.queue.Add(track, false)
					added++
				}
			}
			if added > 0 {
				m.breadcrumb = fmt.Sprintf("STREAMING > YT RADIO > +%d UP NEXT TRACKS QUEUED", added)
			}
		}
		return m, nil

	case lyricsResultMsg:
		m.lyricsLoading = false
		if msg.err == nil {
			m.lyricsLines = msg.lines
		}
		return m, nil

	case presetResultsMsg:
		if m.presetLoading == msg.preset.Key {
			m.presetLoading = ""
		}
		if msg.err != nil {
			m.breadcrumb = fmt.Sprintf("󰎆 PRESET [%s] %s • YT ERROR: %v", msg.preset.Key, strings.ToUpper(msg.preset.FullName), msg.err)
			return m, nil
		}
		if len(msg.results) == 0 {
			m.breadcrumb = fmt.Sprintf("󰎆 PRESET [%s] %s • NO TRACKS FOUND", msg.preset.Key, strings.ToUpper(msg.preset.FullName))
			return m, nil
		}
		m.queue.Items = make([]library.Track, 0, len(msg.results))
		m.queue.CurrentIndex = -1
		m.queueIndex = 0
		for _, r := range msg.results {
			m.queue.Add(r.ToTrack(), false)
		}
		m.activePreset = msg.preset.Key
		m.playTrack(0)
		m.breadcrumb = formatPresetBreadcrumb(msg.preset, len(m.queue.Items), false)

		var cmds []tea.Cmd
		if m.autoRadio && len(m.queue.Items) > 0 && m.queue.Items[0].VideoID != "" {
			cmds = append(cmds, m.fetchRadioCmd(m.queue.Items[0].VideoID))
		}
		if m.showLyrics {
			cmds = append(cmds, m.fetchLyricsCmd(m.trackTitle, m.trackArtist))
		}
		return m, tea.Batch(cmds...)

	case tea.KeyPressMsg:
		if m.themeOpen {
			return m.updateThemeModal(msg)
		}
		if m.libraryOpen {
			return m.updateLibraryModal(msg)
		}
		if m.searchOpen {
			return m.updateSearchModal(msg)
		}
		return m.updateMainView(msg)
	}

	if m.searchOpen {
		var cmd tea.Cmd
		prevVal := m.searchInput.Value()
		m.searchInput, cmd = m.searchInput.Update(msg)
		if m.searchInput.Value() != prevVal {
			m.searchResults = nil
		}
		return m, cmd
	}

	return m, nil
}

func (m *Model) isTrackInQueue(t library.Track) bool {
	for _, item := range m.queue.Items {
		if library.TracksMatch(item, t) {
			return true
		}
	}
	return false
}

func (m *Model) updateSearchModal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searchOpen = false
		m.searchInput.Blur()
		return m, nil

	case "up":
		if m.searchCursor > 0 {
			m.searchCursor--
		}
		return m, nil

	case "down":
		if m.searchCursor+1 < len(m.searchResults) {
			m.searchCursor++
		}
		return m, nil

	case "tab", "ctrl+a":
		// Append highlighted result to queue without closing search modal or interrupting playback
		if len(m.searchResults) > 0 && m.searchCursor >= 0 && m.searchCursor < len(m.searchResults) && m.searchStatus != "Searching..." {
			selected := m.searchResults[m.searchCursor]
			track := selected.ToTrack()
			m.addTrackToQueue(track, false)
			m.searchStatus = fmt.Sprintf("Queued: %s - %s", track.Title, track.Artist)
			if m.autoRadio && track.VideoID != "" {
				return m, m.fetchRadioCmd(track.VideoID)
			}
		}
		return m, nil

	case "enter":
		query := strings.TrimSpace(m.searchInput.Value())
		if len(m.searchResults) > 0 && m.searchCursor >= 0 && m.searchCursor < len(m.searchResults) && m.searchStatus != "Searching..." {
			selected := m.searchResults[m.searchCursor]
			m.searchOpen = false
			m.searchInput.Blur()
			track := selected.ToTrack()
			cmd := m.playOrQueueImmediate(track)
			return m, cmd
		}
		if query != "" {
			m.searchStatus = "Searching..."
			m.searchResults = nil
			searchFn := m.searchFn
			return m, func() tea.Msg {
				res, err := searchFn(context.Background(), query)
				return searchResultsMsg{results: res, err: err}
			}
		}
		return m, nil
	}

	// If user types a new character, clear old results so pressing Enter triggers a new search
	var cmd tea.Cmd
	prevVal := m.searchInput.Value()
	m.searchInput, cmd = m.searchInput.Update(msg)
	if m.searchInput.Value() != prevVal {
		m.searchResults = nil
	}
	return m, cmd
}

func (m *Model) playOrQueueImmediate(track library.Track) tea.Cmd {
	m.queue.Add(track, false)
	idx := len(m.queue.Items) - 1
	m.playTrack(idx)
	var cmds []tea.Cmd
	if m.autoRadio && track.VideoID != "" {
		cmds = append(cmds, m.fetchRadioCmd(track.VideoID))
	}
	if m.showLyrics {
		cmds = append(cmds, m.fetchLyricsCmd(track.Title, track.Artist))
	}
	return tea.Batch(cmds...)
}

func (m *Model) updateMainView(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		if m.player != nil {
			_ = m.player.Close()
		}
		return m, tea.Quit

	case "space":
		m.actionTogglePause()
		return m, nil

	case "n":
		return m, m.actionNextTrack()

	case "p":
		return m, m.actionPrevTrack()

	case "s":
		m.actionShuffle()
		return m, nil

	case "r":
		m.autoRadio = !m.autoRadio
		state := "OFF"
		if m.autoRadio {
			state = "ON"
		}
		m.breadcrumb = fmt.Sprintf("󰎆 YOUTUBE AUTO-RADIO: %s", state)
		if m.autoRadio {
			if cur, ok := m.queue.Current(); ok && cur.VideoID != "" {
				return m, m.fetchRadioCmd(cur.VideoID)
			}
		}
		return m, nil

	case "f":
		m.actionToggleFavorite()
		return m, nil

	case "l":
		m.showLyrics = !m.showLyrics
		if m.showLyrics {
			return m, m.fetchLyricsCmd(m.trackTitle, m.trackArtist)
		}
		return m, nil

	case "d", "x", "backspace", "delete":
		if len(m.queue.Items) > 0 {
			removedCurrent := m.queue.Remove(m.queueIndex)
			if m.queueIndex >= len(m.queue.Items) && m.queueIndex > 0 {
				m.queueIndex = len(m.queue.Items) - 1
			}
			if removedCurrent {
				if len(m.queue.Items) > 0 && m.queue.CurrentIndex >= 0 {
					m.playTrack(m.queue.CurrentIndex)
				} else if m.player != nil {
					_ = m.player.Stop()
					m.isPlaying = false
				}
			}
		}
		return m, nil

	case "-", "_":
		m.actionAdjustVolume(-5)
		return m, nil

	case "+", "=":
		m.actionAdjustVolume(5)
		return m, nil

	case ",", "[":
		if m.player != nil {
			_ = m.player.Seek(-5)
		}
		return m, nil

	case ".", "]":
		if m.player != nil {
			_ = m.player.Seek(5)
		}
		return m, nil

	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
		return m, m.actionTriggerPreset(msg.String())

	case "m":
		m.openLibraryModal()
		return m, nil

	case "t":
		m.openThemeModal()
		return m, nil

	case "/":
		m.searchOpen = true
		m.searchStatus = "Press ENTER to search YouTube Music, then ENTER to play (or TAB to queue)"
		m.searchResults = nil
		m.searchCursor = 0
		m.searchInput.SetValue("")
		cmd := m.searchInput.Focus()
		return m, cmd

	case "up", "k":
		if m.queueIndex > 0 {
			m.queueIndex--
		}
		return m, nil

	case "down", "j":
		if m.queueIndex+1 < len(m.queue.Items) {
			m.queueIndex++
		}
		return m, nil

	case "enter":
		if len(m.queue.Items) > 0 {
			m.playTrack(m.queueIndex)
			if m.showLyrics {
				return m, m.fetchLyricsCmd(m.trackTitle, m.trackArtist)
			}
		}
		return m, nil
	}

	return m, nil
}

func (m *Model) actionAdjustVolume(delta float64) {
	if vc, ok := m.player.(VolumeController); ok {
		_ = vc.AdjustVolume(delta)
		m.volume = vc.Volume()
		return
	}
	m.volume = math.Max(0, math.Min(130, m.volume+delta))
}

func (m *Model) actionTriggerPreset(key string) tea.Cmd {
	preset, ok := FindPreset(key)
	if !ok {
		return nil
	}

	// Primary path when NAS is mounted: filter static library songs by preset keywords.
	if m.nasMounted && len(m.allSongs) > 0 {
		if matched := MatchPresetSongs(m.allSongs, preset, m.rng, maxPresetQueueTracks); len(matched) > 0 {
			m.queue.Items = make([]library.Track, 0, len(matched))
			m.queue.CurrentIndex = -1
			m.queueIndex = 0
			for _, s := range matched {
				m.queue.Add(library.TrackFromSong(s), false)
			}
			m.activePreset = preset.Key
			m.presetLoading = ""
			m.playTrack(0)
			m.breadcrumb = formatPresetBreadcrumb(preset, len(matched), true)
			if m.showLyrics {
				return m.fetchLyricsCmd(m.trackTitle, m.trackArtist)
			}
			return nil
		}
	}

	// Fallback path when NAS is offline (or no local matches): stream from YouTube Music.
	if m.searchFn == nil {
		m.breadcrumb = fmt.Sprintf("󰎆 PRESET [%s] %s • NO TRACKS AVAILABLE", preset.Key, strings.ToUpper(preset.FullName))
		return nil
	}
	m.presetLoading = preset.Key
	m.breadcrumb = fmt.Sprintf("󰎆 PRESET [%s] %s • LOADING YT MUSIC...", preset.Key, strings.ToUpper(preset.FullName))
	searchFn := m.searchFn
	return func() tea.Msg {
		res, err := searchFn(context.Background(), preset.YTQuery)
		return presetResultsMsg{preset: preset, results: res, err: err}
	}
}

func (m *Model) actionToggleFavorite() {
	var target library.Track
	var ok bool
	if m.focus == focusQueue && m.queueIndex >= 0 && m.queueIndex < len(m.queue.Items) {
		target = m.queue.Items[m.queueIndex]
		ok = true
	} else if cur, hasCur := m.queue.Current(); hasCur {
		target = cur
		ok = true
	}
	if !ok {
		return
	}
	var added bool
	m.favorites, added = library.ToggleFavorite(m.favorites, target)
	if m.favoritesPath != "" {
		_ = library.SaveFavorites(m.favoritesPath, m.favorites)
	}
	if m.mixtapeCursor >= len(m.favorites) && len(m.favorites) > 0 {
		m.mixtapeCursor = len(m.favorites) - 1
	}
	if added {
		m.breadcrumb = fmt.Sprintf("★ SAVED TO MIXTAPE: %s - %s", target.Title, target.Artist)
	} else {
		m.breadcrumb = fmt.Sprintf("☆ REMOVED FROM MIXTAPE: %s - %s", target.Title, target.Artist)
	}
}

func (m *Model) addTrackToQueue(track library.Track, playNow bool) {
	wasEmpty := m.queue.CurrentIndex == -1
	started := m.queue.Add(track, playNow)
	if started || (playNow && wasEmpty) {
		m.playTrack(len(m.queue.Items) - 1)
	}
}

func (m *Model) playTrack(index int) {
	m.playTrackWithSkips(index, 0, -1)
}

func (m *Model) playTrackWithSkips(index int, skips int, hasLocal int) {
	if index < 0 || index >= len(m.queue.Items) {
		return
	}
	if skips >= len(m.queue.Items) {
		return
	}

	track, ok := m.queue.Select(index)
	if !ok {
		return
	}
	m.queueIndex = index

	// If local file does not exist and we have a live player, skip to next (matching app.py lines 523-526)
	// When running without the NAS mounted, we still update the UI and let mpv attempt playback if desired,
	// unless the file was added as a raw missing path and alternatives exist.
	if track.IsLocal && m.player != nil {
		if !library.PathExistsFast(track.Source) {
			if hasLocal < 0 {
				if m.anyLocalFileExists() {
					hasLocal = 1
				} else {
					hasLocal = 0
				}
			}
			// Check if any file in the queue exists before skipping everything on an unmounted NAS
			if hasLocal == 1 && index+1 < len(m.queue.Items) && skips < 15 {
				m.isTransitioning = false
				m.playTrackWithSkips(index+1, skips+1, hasLocal)
				return
			}
		}
	}

	m.isTransitioning = false
	if m.player != nil {
		_ = m.player.Play(track.Source)
	}

	m.isPlaying = true
	m.trackTitle = track.Title
	m.trackArtist = track.Artist
	m.trackAlbum = track.Album
	m.timePos = 0
	m.waveCeiling = 0
	m.waveFloor = 0

	if track.IsLocal {
		m.breadcrumb = fmt.Sprintf("NAS > %s", filepath.Base(track.Source))
	} else {
		m.breadcrumb = fmt.Sprintf("STREAMING > YT MUSIC > %s", strings.ToUpper(track.Title))
	}
}

func (m *Model) anyLocalFileExists() bool {
	checked := 0
	for _, item := range m.queue.Items {
		if !item.IsLocal {
			return true
		}
		if library.PathExistsFast(item.Source) {
			return true
		}
		checked++
		if checked >= 5 {
			break
		}
	}
	return false
}

func (m *Model) actionTogglePause() {
	if m.player != nil {
		_ = m.player.TogglePause()
		m.isPlaying = !m.player.Paused()
	} else {
		m.isPlaying = !m.isPlaying
	}
}

func (m *Model) actionNextTrack() tea.Cmd {
	if m.isTransitioning {
		return nil
	}
	if m.queue.CurrentIndex+1 < len(m.queue.Items) {
		m.isTransitioning = true
		m.playTrack(m.queue.CurrentIndex + 1)
		var cmds []tea.Cmd
		if m.showLyrics {
			cmds = append(cmds, m.fetchLyricsCmd(m.trackTitle, m.trackArtist))
		}
		if m.autoRadio && len(m.queue.Items)-m.queue.CurrentIndex <= 3 {
			if cur, ok := m.queue.Current(); ok && cur.VideoID != "" {
				cmds = append(cmds, m.fetchRadioCmd(cur.VideoID))
			}
		}
		return tea.Batch(cmds...)
	}
	return nil
}

func (m *Model) actionPrevTrack() tea.Cmd {
	if m.queue.CurrentIndex-1 >= 0 {
		m.playTrack(m.queue.CurrentIndex - 1)
		if m.showLyrics {
			return m.fetchLyricsCmd(m.trackTitle, m.trackArtist)
		}
	}
	return nil
}

func (m *Model) actionShuffle() {
	if len(m.queue.Items) == 0 {
		return
	}
	hadCurrent := m.queue.CurrentIndex != -1
	m.queue.Shuffle(m.rng)
	m.queueIndex = m.queue.CurrentIndex
	if !hadCurrent && len(m.queue.Items) > 0 {
		m.playTrack(0)
	}
}

func (m *Model) applyPlayerState(st player.State) tea.Cmd {
	m.timePos = st.TimePos
	if st.Duration > 0 {
		m.duration = st.Duration
	}
	if st.Volume > 0 {
		m.volume = st.Volume
	}
	m.isPlaying = !st.Paused
	m.peakLevel = st.PeakLevel
	m.rmsLevel = st.RMSLevel
	if st.HasAudioLevel {
		m.hasAudioLevel = true
	}

	cur, hasCur := m.queue.Current()
	isYTStream := hasCur && !cur.IsLocal

	// For YouTube streams, preserve the clean track metadata from YT Music rather than
	// overwriting with mpv's raw stream title or "Unknown Artist".
	if !isYTStream || m.trackTitle == "" || m.trackTitle == "No Track Playing" {
		if st.Title != "" && st.Title != "No Track Playing" {
			m.trackTitle = st.Title
		}
	}
	if !isYTStream || m.trackArtist == "" || m.trackArtist == "Unknown" || m.trackArtist == "Unknown Artist" {
		if st.Artist != "" && st.Artist != "Unknown Artist" {
			m.trackArtist = st.Artist
		}
	}
	if hasCur && m.trackAlbum == "" {
		m.trackAlbum = cur.Album
	}

	// Auto-next on EOF or within 0.8s of duration (matching app.py line 590)
	if !m.isTransitioning {
		if st.EOF || (m.duration > 0 && m.timePos >= m.duration-0.8) {
			return m.actionNextTrack()
		}
	}
	return nil
}

func linearToVU(lin float64) float64 {
	if lin <= 1e-4 {
		return 0
	}
	db := 20.0 * math.Log10(lin)
	// Map studio dBFS window [-48 dB .. 0 dB] onto [0.0 .. 1.0].
	vu := (db + 48.0) / 48.0
	return math.Max(0, math.Min(1, vu))
}

func computeAudioVU(peak, rms float64) float64 {
	peakVU := linearToVU(peak)
	rmsVU := linearToVU(rms)
	if rms <= 0 && peak > 0 {
		rmsVU = peakVU * 0.8
	}
	return 0.55*rmsVU + 0.45*peakVU
}

func (m *Model) stepWaveVisualizer() {
	// Size history dynamically to match the 50% right-hand visualizer bay width.
	vizCols := max(22, (m.width/2)-6)
	targetLen := vizCols * 2
	if targetLen < 44 {
		targetLen = 44
	}
	if targetLen > 200 {
		targetLen = 200
	}
	if len(m.waveHistory) < targetLen {
		pad := make([]float64, targetLen-len(m.waveHistory))
		m.waveHistory = append(pad, m.waveHistory...)
	} else if len(m.waveHistory) > targetLen {
		m.waveHistory = m.waveHistory[len(m.waveHistory)-targetLen:]
	}

	var newVal float64
	if m.isPlaying {
		if m.hasAudioLevel {
			rawVU := computeAudioVU(m.peakLevel, m.rmsLevel)
			if rawVU < 0.04 {
				// Real silence / quiet gap: decay cleanly to flat baseline.
				m.waveSmoothed *= 0.55
				newVal = m.waveSmoothed
			} else {
				// Adaptive rolling dynamic range so both quiet acoustic tracks and
				// loud mastered rock/metal pump expressively across the full height.
				if m.waveCeiling == 0 {
					m.waveCeiling = rawVU
					m.waveFloor = math.Max(0, rawVU-0.25)
				}
				if rawVU > m.waveCeiling {
					m.waveCeiling = m.waveCeiling*0.65 + rawVU*0.35
				} else {
					m.waveCeiling = m.waveCeiling*0.985 + rawVU*0.015
				}
				if rawVU < m.waveFloor {
					m.waveFloor = m.waveFloor*0.75 + rawVU*0.25
				} else {
					m.waveFloor = m.waveFloor*0.985 + math.Max(0, rawVU-0.22)*0.015
				}

				span := math.Max(0.18, m.waveCeiling-m.waveFloor)
				stretched := math.Max(0, math.Min(1, (rawVU-m.waveFloor)/span))
				// Blend absolute loudness with contrast-stretched transients.
				target := math.Max(0.05, math.Min(0.98, 0.35*rawVU+0.65*stretched))

				// Fast VU attack on beats, smooth release on decay.
				if target > m.waveSmoothed {
					m.waveSmoothed = m.waveSmoothed*0.25 + target*0.75
				} else {
					m.waveSmoothed = m.waveSmoothed*0.55 + target*0.45
				}
				newVal = m.waveSmoothed
			}
		} else if m.peakLevel > 0 {
			rawVU := computeAudioVU(m.peakLevel, m.rmsLevel)
			newVal = math.Max(0.05, math.Min(0.98, rawVU))
		} else {
			// Fallback harmonic wave only when backend emits no audio telemetry at all.
			m.wavePhase += 0.35
			wave := 0.50 + 0.30*math.Sin(m.wavePhase) + 0.15*math.Cos(m.wavePhase*2.3)
			newVal = math.Max(0.08, math.Min(0.95, wave))
		}
	} else {
		// Smoothly settle to a flat idle line when paused.
		m.waveSmoothed *= 0.60
		newVal = math.Max(0.02, m.waveSmoothed)
	}

	if len(m.waveHistory) > 0 {
		m.waveHistory = append(m.waveHistory[1:], newVal)
	}
}

func (m *Model) renderWaveVisualizer(width, height int) string {
	if width < 8 || height < 1 {
		return ""
	}
	showScale := width >= 34 && height >= 3
	waveW := width
	if showScale {
		waveW = width - 6
	}
	raw := RenderBrailleWave(m.waveHistory, waveW, height)
	if raw == "" {
		return ""
	}
	rows := strings.Split(raw, "\n")
	scaleSt := lipgloss.NewStyle().Foreground(m.theme.Muted)
	peakHotSt := lipgloss.NewStyle().Bold(true).Foreground(m.theme.AlertRed)
	peakMidSt := lipgloss.NewStyle().Bold(true).Foreground(m.theme.Amber)
	bodySt := m.styles.wave

	// 3-zone hardware LED VU gradient across rows (Red/Pink peak -> Amber mid -> Phosphor body).
	hotRows := 0
	if len(rows) >= 3 {
		hotRows = 1
	}
	if len(rows) >= 7 {
		hotRows = 2
	}
	midEnd := len(rows) / 2
	if len(rows) == 2 {
		hotRows = 0
		midEnd = 1
	}

	styled := make([]string, len(rows))
	for i, row := range rows {
		var rowSt lipgloss.Style
		switch {
		case i < hotRows:
			rowSt = peakHotSt
		case i < midEnd:
			rowSt = peakMidSt
		default:
			rowSt = bodySt
		}

		prefix := ""
		if showScale {
			switch {
			case i == 0:
				prefix = scaleSt.Render(" 0dB ") + " "
			case i == len(rows)/2:
				prefix = scaleSt.Render("-12  ") + " "
			case i == len(rows)-1:
				prefix = scaleSt.Render("-24  ") + " "
			default:
				prefix = "      "
			}
		}
		styled[i] = prefix + rowSt.Render(row)
	}
	return strings.Join(styled, "\n")
}

// RenderBrailleWave renders the Braille dot-matrix wave visualiser matching WaveVisualizer in app.py.
func RenderBrailleWave(history []float64, width, height int) string {
	if width < 5 || height < 1 || len(history) < 2 {
		return ""
	}
	type pair struct{ h1, h2 float64 }
	var dotMatrix []pair
	maxCols := width * 2
	if len(history) < maxCols {
		maxCols = len(history)
	}
	for c := 0; c+1 < maxCols; c += 2 {
		dotMatrix = append(dotMatrix, pair{history[c], history[c+1]})
	}

	rows := make([]string, 0, height)
	for r := 0; r < height; r++ {
		bThresh := float64(height-r-1) / float64(height)
		tThresh := float64(height-r) / float64(height)
		var sb strings.Builder
		for _, p := range dotMatrix {
			code := brailleCode(p.h1, p.h2, bThresh, tThresh)
			if code != 0 {
				sb.WriteRune(rune(0x2800 + code))
			} else {
				sb.WriteByte(' ')
			}
		}
		rows = append(rows, sb.String())
	}
	return strings.Join(rows, "\n")
}

func brailleCode(h1, h2, bThresh, tThresh float64) int {
	getDots := func(val float64) [4]bool {
		rel := (val - bThresh) / (tThresh - bThresh)
		if rel <= 0 {
			return [4]bool{false, false, false, false}
		}
		if rel > 0.75 {
			return [4]bool{true, true, true, true}
		}
		if rel > 0.5 {
			return [4]bool{false, true, true, true}
		}
		if rel > 0.25 {
			return [4]bool{false, false, true, true}
		}
		return [4]bool{false, false, false, true}
	}

	d1 := getDots(h1)
	d2 := getDots(h2)
	code := 0
	if d1[0] {
		code |= 0x01
	}
	if d1[1] {
		code |= 0x02
	}
	if d1[2] {
		code |= 0x04
	}
	if d1[3] {
		code |= 0x40
	}
	if d2[0] {
		code |= 0x08
	}
	if d2[1] {
		code |= 0x10
	}
	if d2[2] {
		code |= 0x20
	}
	if d2[3] {
		code |= 0x80
	}
	return code
}

// View renders the TUI screen.
func (m *Model) View() tea.View {
	if m.width < 60 || m.height < 15 {
		gateStyle := lipgloss.NewStyle().
			Width(m.width).
			Height(m.height).
			Align(lipgloss.Center, lipgloss.Center).
			Bold(true).
			Foreground(m.theme.AlertRed).
			Background(m.theme.Bg)
		view := tea.NewView(gateStyle.Render("Terminal too small! Please resize your pane.\n(Min 60x15 required)"))
		view.AltScreen = true
		return view
	}

	if m.themeOpen {
		view := tea.NewView(m.renderThemeModal())
		view.AltScreen = true
		return view
	}

	if m.libraryOpen {
		view := tea.NewView(m.renderLibraryModal())
		view.AltScreen = true
		return view
	}

	if m.searchOpen {
		view := tea.NewView(m.renderSearchModal())
		view.AltScreen = true
		return view
	}

	breadcrumb := m.renderBreadcrumbBar(m.width)

	// Exact vertical budget so View() is always m.height rows (Bubble Tea v2 clips > m.height).
	// Radio-first Hi-Fi layout: Hero Cassette + Visualizer takes ~64% of main area,
	// with a sleek compact Up Next queue strip underneath and tactile 0-9 preset buttons below.
	presetStripHeight := 1
	if m.height >= 22 && m.width >= 80 {
		presetStripHeight = 3
	}
	availHeight := m.height - 2 - presetStripHeight // 1 row top status + 1 row bottom control bar + preset strip
	heroHeight := (availHeight * 64) / 100
	if heroHeight < 9 {
		heroHeight = 9
	}
	if heroHeight > 22 {
		heroHeight = 22
	}
	queueHeight := availHeight - heroHeight
	if queueHeight < 3 {
		queueHeight = 3
		heroHeight = availHeight - queueHeight
	}

	heroDeck := m.renderHeroDeck(m.width, heroHeight)
	queueStrip := m.renderQueuePanel(m.width, queueHeight)
	presetStrip := m.renderPresetStrip(m.width, presetStripHeight)
	statusBar := m.renderControlBar(m.width)

	view := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, breadcrumb, heroDeck, queueStrip, presetStrip, statusBar))
	view.AltScreen = true
	return view
}

func (m *Model) renderBreadcrumbBar(totalWidth int) string {
	th := m.theme
	themeTag := ""
	if totalWidth >= 72 && m.theme.Name != "" {
		themeTag = "[" + strings.ToUpper(m.theme.Name) + "]"
	}
	innerW := max(4, totalWidth-2)
	leftMax := innerW
	if themeTag != "" {
		leftMax = max(10, innerW-lipgloss.Width(themeTag)-2)
	}
	leftTxt := truncateStr(m.breadcrumb, leftMax)
	if themeTag == "" {
		return m.styles.breadcrumb.Width(totalWidth).MaxHeight(1).Render(leftTxt)
	}
	gap := max(1, innerW-lipgloss.Width(leftTxt)-lipgloss.Width(themeTag))
	bar := lipgloss.NewStyle().Background(th.HeaderBg).Foreground(th.Cyan).Italic(true).Render(leftTxt) +
		lipgloss.NewStyle().Background(th.HeaderBg).Render(strings.Repeat(" ", gap)) +
		lipgloss.NewStyle().Background(th.HeaderBg).Foreground(th.Amber).Bold(true).Render(themeTag)
	return lipgloss.NewStyle().Background(th.HeaderBg).Padding(0, 1).Width(totalWidth).MaxHeight(1).Render(bar)
}

func (m *Model) renderControlBar(totalWidth int) string {
	type controlBtn struct {
		key    string
		label  string
		active bool
		accent bool
	}

	playLabel := "Play"
	if m.isPlaying {
		playLabel = "Pause"
	}

	quitBtn := controlBtn{key: "Q", label: "Quit", accent: true}
	buttons := []controlBtn{
		{key: "/", label: "Search"},
		{key: "SPACE", label: playLabel},
		{key: "N/P", label: "Track"},
		{key: "M", label: "Library"},
		{key: "T", label: "Theme"},
		{key: "R", label: "Radio", active: m.autoRadio},
		{key: "F", label: "Fav"},
		{key: "L", label: "Lyrics", active: m.showLyrics},
		{key: "S", label: "Shuffle"},
		{key: "-/+", label: "Vol"},
	}

	th := m.theme
	keyBase := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Purple)
	keyActive := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Phosphor)
	keyAccent := lipgloss.NewStyle().Bold(true).Foreground(th.BadgeFg).Background(th.Pink)
	labelStyle := lipgloss.NewStyle().Bold(true).Foreground(th.Cyan).Background(th.HeaderBg)
	sepStyle := lipgloss.NewStyle().Background(th.HeaderBg)

	renderBtn := func(b controlBtn) (string, int) {
		ks := keyBase
		if b.active {
			ks = keyActive
		} else if b.accent {
			ks = keyAccent
		}
		keyText := "[" + b.key + "]"
		lblText := " " + b.label + " "
		rendered := ks.Render(keyText) + labelStyle.Render(lblText)
		return rendered, lipgloss.Width(keyText) + lipgloss.Width(lblText)
	}

	quitRendered, quitWidth := renderBtn(quitBtn)
	sep := sepStyle.Render(" ")

	var parts []string
	used := 1 + quitWidth // leading space + quit button
	for _, b := range buttons {
		rendered, w := renderBtn(b)
		needed := w + 1 // button + 1 separator space
		if used+needed > totalWidth-1 {
			break
		}
		parts = append(parts, rendered)
		used += needed
	}
	parts = append(parts, quitRendered)

	row := sep + strings.Join(parts, sep)
	rowWidth := lipgloss.Width(row)
	if rowWidth < totalWidth {
		row += sepStyle.Render(strings.Repeat(" ", totalWidth-rowWidth))
	}
	return lipgloss.NewStyle().MaxWidth(totalWidth).MaxHeight(1).Render(row)
}

func (m *Model) renderQueuePanel(totalWidth, totalHeight int) string {
	th := m.theme
	innerHeight := max(1, totalHeight-2)
	innerWidth := max(4, totalWidth-2)
	listRows := max(0, innerHeight-1)

	queueBoxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(th.Purple).
		Width(totalWidth).
		Height(totalHeight).
		MaxHeight(totalHeight)

	content := m.renderQueueList(innerWidth, listRows, m.styles.paneHeaderActive)
	return queueBoxStyle.Render(content)
}

func (m *Model) renderQueueList(width, listHeight int, hdrStyle lipgloss.Style) string {
	th := m.theme
	radioTag := "RADIO:OFF"
	if m.autoRadio {
		radioTag = "RADIO:ON"
	}
	leftHdr := fmt.Sprintf("󰎆 UPCOMING QUEUE (%d • %s)", len(m.queue.Items), radioTag)
	rightHint := ""
	if width >= 54 {
		rightHint = "[M] Library & Mixtape"
	}
	var header string
	if rightHint != "" {
		innerW := max(4, width-2)
		lTxt := truncateStr(leftHdr, max(8, innerW-lipgloss.Width(rightHint)-2))
		gap := max(1, innerW-lipgloss.Width(lTxt)-lipgloss.Width(rightHint))
		hdrBody := lipgloss.NewStyle().Bold(true).Foreground(th.Amber).Background(th.HeaderBg).Render(lTxt) +
			lipgloss.NewStyle().Background(th.HeaderBg).Render(strings.Repeat(" ", gap)) +
			lipgloss.NewStyle().Foreground(th.Cyan).Background(th.HeaderBg).Render(rightHint)
		header = lipgloss.NewStyle().Background(th.HeaderBg).Padding(0, 1).Width(width).MaxHeight(1).Render(hdrBody)
	} else {
		header = hdrStyle.Width(width).MaxHeight(1).Render(truncateStr(leftHdr, width-2))
	}

	if listHeight < 1 {
		return header
	}
	if len(m.queue.Items) == 0 {
		emptyMsg := truncateStr(" (Queue is empty — press [0-9] for a Radio Station, [/] to Search, or [M] for Library)", width)
		return header + "\n" + lipgloss.NewStyle().Foreground(th.Muted).Render(emptyMsg)
	}

	start, end := visibleWindow(m.queueIndex, len(m.queue.Items), listHeight)
	rows := make([]string, 0, listHeight+1)
	rows = append(rows, header)

	for i := start; i < end; i++ {
		item := m.queue.Items[i]
		prefix := "   "
		if i == m.queue.CurrentIndex {
			prefix = " ▶ "
		}
		favStar := ""
		if library.IsFavorite(m.favorites, item) {
			favStar = "★ "
		}
		srcBadge := "[YT] "
		if item.IsLocal {
			srcBadge = "[NAS] "
		}
		line := truncateStr(fmt.Sprintf("%s%s%s%s - %s", prefix, favStar, srcBadge, item.Title, item.Artist), width)
		switch {
		case i == m.queueIndex:
			line = m.styles.cursorRow.Width(width).MaxHeight(1).Render(line)
		case i == m.queue.CurrentIndex:
			line = m.styles.currentTrack.Render(line)
		}
		rows = append(rows, line)
	}
	return strings.Join(rows, "\n")
}

func (m *Model) renderHeroDeck(totalWidth, totalHeight int) string {
	th := m.theme
	innerWidth := max(20, totalWidth-2)
	innerHeight := max(5, totalHeight-2)

	// Lip Gloss v2 uses border-box sizing: Width and Height include DoubleBorder.
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(th.Phosphor).
		Width(totalWidth).
		Height(totalHeight).
		MaxHeight(totalHeight)

	// Compute shared Now Playing metadata & badges.
	stateBadge := "[PAUSED]"
	stateColor := th.Amber
	if m.isPlaying {
		stateBadge = "[PLAYING]"
		stateColor = th.Phosphor
	}
	radioBadge := "[RADIO:OFF]"
	radioColor := th.Muted
	if m.autoRadio {
		radioBadge = "[RADIO:ON]"
		radioColor = th.Cyan
	}
	favBadge := ""
	if cur, ok := m.queue.Current(); ok && library.IsFavorite(m.favorites, cur) {
		favBadge = " ★"
	}
	volBadge := fmt.Sprintf("[VOL:%d%%]", int(math.Round(m.volume)))

	var pct float64
	if m.duration > 0 {
		pct = math.Max(0, math.Min(100, (m.timePos/m.duration)*100))
	}

	// Ultra-compact fallback (e.g. 60x15 where innerHeight < 9): 50/50 split without top header divider.
	if innerHeight < 9 {
		leftW := innerWidth / 2
		rightW := innerWidth - leftW - 1
		leftBay := m.renderCassetteDeck(leftW, innerHeight)
		titleLine := m.styles.title.Render(truncateStr(m.trackTitle+favBadge, rightW-1))
		artistLine := m.styles.artist.Render(truncateStr(nonEmpty(m.trackArtist, "Unknown Artist"), rightW-1))
		vizH := max(2, innerHeight-3)
		wave := m.renderWaveVisualizer(max(10, rightW-1), vizH)
		prog := m.renderCompactProgressBar(pct, max(10, rightW-1))
		rightParts := []string{titleLine, artistLine, wave, prog}
		rightBay := lipgloss.NewStyle().PaddingLeft(1).Width(rightW).MaxHeight(innerHeight).Render(
			lipgloss.JoinVertical(lipgloss.Left, rightParts...),
		)
		divCol := lipgloss.NewStyle().Foreground(th.Muted).Render(strings.Repeat("│\n", innerHeight-1) + "│")
		return boxStyle.Render(lipgloss.JoinHorizontal(lipgloss.Top, leftBay, divCol, rightBay))
	}

	// Full-width top receiver readout strip above the symmetric 50/50 twin bays.
	rightBadgesPlain := stateBadge + " " + radioBadge + " " + volBadge
	rightBadges := lipgloss.NewStyle().Bold(true).Foreground(stateColor).Render(stateBadge) + " " +
		lipgloss.NewStyle().Foreground(radioColor).Render(radioBadge) + " " +
		lipgloss.NewStyle().Foreground(th.Amber).Render(volBadge)

	artistStr := nonEmpty(m.trackArtist, "Unknown Artist")
	albumStr := nonEmpty(m.trackAlbum, "Unknown Album")
	titleStr := m.trackTitle + favBadge

	readoutMaxW := max(12, innerWidth-lipgloss.Width(rightBadgesPlain)-4)
	fullMetaPlain := fmt.Sprintf("%s  •  %s — %s", titleStr, artistStr, albumStr)
	metaTrunc := truncateStr(fullMetaPlain, readoutMaxW)
	// Style Title, Artist, and Album cleanly in the receiver strip.
	var leftReadout string
	if sepIdx := strings.Index(metaTrunc, "  •  "); sepIdx != -1 {
		tPart := metaTrunc[:sepIdx]
		rest := metaTrunc[sepIdx+len("  •  "):]
		if dashIdx := strings.Index(rest, " — "); dashIdx != -1 {
			leftReadout = m.styles.title.Render(tPart) +
				lipgloss.NewStyle().Foreground(th.Muted).Render("  •  ") +
				m.styles.artist.Bold(true).Render(rest[:dashIdx]) +
				lipgloss.NewStyle().Foreground(th.Muted).Render(" — ") +
				m.styles.album.Render(rest[dashIdx+len(" — "):])
		} else {
			leftReadout = m.styles.title.Render(tPart) +
				lipgloss.NewStyle().Foreground(th.Muted).Render("  •  ") +
				m.styles.artist.Bold(true).Render(rest)
		}
	} else {
		leftReadout = m.styles.title.Render(metaTrunc)
	}
	readoutGap := max(1, innerWidth-2-lipgloss.Width(metaTrunc)-lipgloss.Width(rightBadgesPlain))
	readoutLine := " " + leftReadout + strings.Repeat(" ", readoutGap) + rightBadges + " "

	headerRows := []string{readoutLine}
	if m.showLyrics {
		headerRows = append(headerRows, " "+m.renderActiveLyrics(innerWidth-2))
	}

	// Symmetric 50/50 split between Cassette Bay (left) and Visualizer Bay (right).
	leftW := (innerWidth - 1) / 2
	rightW := innerWidth - 1 - leftW

	dividerRule := lipgloss.NewStyle().Foreground(th.Muted).Render(
		strings.Repeat("─", leftW) + "┬" + strings.Repeat("─", rightW),
	)
	headerRows = append(headerRows, dividerRule)

	bayH := max(6, innerHeight-len(headerRows))

	// Left 50% Bay: Centered Hi-Fi Cassette Deck.
	leftBay := m.renderCassetteDeck(leftW, bayH)

	// Center vertical chassis divider.
	divLines := make([]string, bayH)
	for i := range divLines {
		divLines[i] = "│"
	}
	divCol := lipgloss.NewStyle().Foreground(th.Muted).Render(strings.Join(divLines, "\n"))

	// Right 50% Bay: Centered tall 3-zone VU Visualizer + sleek compact Tape Counter underneath.
	vizInnerW := max(12, rightW-2)
	vizH := bayH - 2
	if bayH >= 12 {
		vizH = bayH - 3
	}
	if vizH < 3 {
		vizH = 3
	}
	if vizH > 10 {
		vizH = 10
	}
	waveBlock := m.renderWaveVisualizer(vizInnerW, vizH)
	progLine := m.renderCompactProgressBar(pct, vizInnerW)

	var rightStack string
	if bayH >= 12 {
		rightStack = lipgloss.JoinVertical(lipgloss.Center, waveBlock, "", progLine)
	} else {
		rightStack = lipgloss.JoinVertical(lipgloss.Center, waveBlock, progLine)
	}
	rightBay := lipgloss.Place(rightW, bayH, lipgloss.Center, lipgloss.Center, rightStack)

	twinBays := lipgloss.JoinHorizontal(lipgloss.Top, leftBay, divCol, rightBay)
	allRows := append(headerRows, twinBays)
	return boxStyle.Render(lipgloss.JoinVertical(lipgloss.Left, allRows...))
}

func (m *Model) renderCompactProgressBar(percent float64, maxWidth int) string {
	th := m.theme
	curStr := FormatTime(m.timePos)
	durStr := FormatTime(m.duration)
	pctStr := fmt.Sprintf("%3.0f%%", percent)

	// Keep the progress bar compact and proportional (capped at 22 columns).
	overhead := len(curStr) + len(durStr) + len(pctStr) + 6
	barW := min(22, max(8, maxWidth-overhead))
	filled := int(math.Round((percent / 100.0) * float64(barW)))
	if filled > barW {
		filled = barW
	}
	if filled < 0 {
		filled = 0
	}
	empty := barW - filled

	bar := lipgloss.NewStyle().Foreground(th.Phosphor).Render(strings.Repeat("━", filled)) +
		lipgloss.NewStyle().Foreground(th.Muted).Render(strings.Repeat("─", empty))
	timeSt := lipgloss.NewStyle().Foreground(th.Cyan)
	mutedSt := lipgloss.NewStyle().Foreground(th.Muted)

	return fmt.Sprintf("%s [%s] %s  %s", timeSt.Render(curStr), bar, timeSt.Render(durStr), mutedSt.Render(pctStr))
}

func (m *Model) renderActiveLyrics(width int) string {
	if m.lyricsLoading {
		return lipgloss.NewStyle().Foreground(m.theme.Muted).Italic(true).Render(truncateStr("♪ Fetching synced lyrics...", width))
	}
	if len(m.lyricsLines) == 0 {
		return lipgloss.NewStyle().Foreground(m.theme.Muted).Italic(true).Render(truncateStr("♪ (No synced lyrics found for this track)", width))
	}

	activeIdx := 0
	for i, l := range m.lyricsLines {
		if l.TimeSec >= 0 && l.TimeSec <= m.timePos+0.25 {
			activeIdx = i
		}
	}
	lineText := "♪ " + m.lyricsLines[activeIdx].Text
	return lipgloss.NewStyle().Bold(true).Foreground(m.theme.Phosphor).Render(truncateStr(lineText, width))
}

func (m *Model) renderProgressBar(percent float64, barWidth int) string {
	if barWidth < 10 {
		barWidth = 10
	}
	filled := int(math.Round((percent / 100.0) * float64(barWidth)))
	if filled > barWidth {
		filled = barWidth
	}
	if filled < 0 {
		filled = 0
	}
	empty := barWidth - filled
	barStr := lipgloss.NewStyle().Foreground(m.theme.Phosphor).Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(m.theme.Muted).Render(strings.Repeat("░", empty))
	return fmt.Sprintf("%s %5.1f%%", barStr, percent)
}

func (m *Model) renderSearchModal() string {
	th := m.theme
	modalWidth := (m.width * 80) / 100
	if modalWidth < 50 {
		modalWidth = m.width - 4
	}
	modalHeight := (m.height * 80) / 100
	if modalHeight < 12 {
		modalHeight = 12
	}

	innerWidth := max(20, modalWidth-4)
	resultInnerWidth := max(16, innerWidth-2)

	title := lipgloss.NewStyle().Bold(true).Foreground(th.Pink).Render(
		truncateStr("󰍉 SEARCH YOUTUBE MUSIC (PRIMARY STREAMING + AUTO-RADIO)", innerWidth),
	)
	inputView := m.searchInput.View()
	statusView := lipgloss.NewStyle().Foreground(th.Amber).Render(truncateStr(m.searchStatus, innerWidth))

	var resultLines []string
	maxResults := modalHeight - 10
	if maxResults < 3 {
		maxResults = 3
	}
	start, end := visibleWindow(m.searchCursor, len(m.searchResults), maxResults)
	for i := start; i < end; i++ {
		r := m.searchResults[i]
		albumSuffix := ""
		if r.Album != "" && r.Album != "YouTube Music" {
			albumSuffix = " • " + r.Album
		}
		line := truncateStr(fmt.Sprintf("[%s] %s - %s%s", r.Duration, r.Title, r.Artist, albumSuffix), resultInnerWidth-2)
		if i == m.searchCursor {
			line = m.styles.cursorRow.Width(resultInnerWidth).MaxHeight(1).Render("▶ " + line)
		} else {
			line = "  " + line
		}
		resultLines = append(resultLines, line)
	}
	if len(resultLines) == 0 {
		resultLines = append(resultLines, lipgloss.NewStyle().Foreground(th.Muted).Render("  No results yet."))
	}
	resultsBox := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(th.Cyan).
		Width(innerWidth).
		Height(maxResults + 2).
		MaxHeight(maxResults + 2).
		Render(strings.Join(resultLines, "\n"))

	help := lipgloss.NewStyle().Foreground(th.Phosphor).Render(
		truncateStr("󰐊 [ENTER] Search / Play + Radio | [TAB] Queue Only | 󰒭 [UP/DOWN] Select | 󰈆 [ESC] Close", innerWidth),
	)

	content := lipgloss.JoinVertical(lipgloss.Left, title, "", inputView, statusView, resultsBox, help)
	modalBox := lipgloss.NewStyle().
		Border(lipgloss.ThickBorder()).
		BorderForeground(th.Pink).
		Padding(1, 1).
		Width(modalWidth).
		Render(content)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modalBox)
}

// FormatTime formats seconds into MM:SS matching app.py's format_time.
func FormatTime(seconds float64) string {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return "00:00"
	}
	total := int(seconds)
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

func visibleWindow(cursor, total, height int) (int, int) {
	if total <= height {
		return 0, total
	}
	start := cursor - height/2
	if start < 0 {
		start = 0
	}
	end := start + height
	if end > total {
		end = total
		start = end - height
	}
	return start, end
}

func truncateStr(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxCols {
		return s
	}
	if maxCols <= 1 {
		return "…"
	}
	target := maxCols - 1
	var sb strings.Builder
	cols := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if cols+rw > target {
			break
		}
		sb.WriteRune(r)
		cols += rw
	}
	return sb.String() + "…"
}

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
