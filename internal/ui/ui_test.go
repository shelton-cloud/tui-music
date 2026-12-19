package ui

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	tea "charm.land/bubbletea/v2"

	"tui-music/internal/library"
	"tui-music/internal/player"
	"tui-music/internal/youtube"
)

type mockPlayer struct {
	playedSources []string
	paused        bool
	closed        bool
	updates       chan player.State
}

func newMockPlayer() *mockPlayer {
	return &mockPlayer{
		updates: make(chan player.State, 8),
	}
}

func (m *mockPlayer) Play(source string) error {
	m.playedSources = append(m.playedSources, source)
	m.paused = false
	return nil
}

func (m *mockPlayer) TogglePause() error {
	m.paused = !m.paused
	return nil
}

func (m *mockPlayer) Stop() error                { return nil }
func (m *mockPlayer) Seek(seconds float64) error { return nil }
func (m *mockPlayer) Duration() float64          { return 180.0 }
func (m *mockPlayer) TimePos() float64           { return 30.0 }
func (m *mockPlayer) Paused() bool               { return m.paused }
func (m *mockPlayer) Title() string              { return "Mock Title" }
func (m *mockPlayer) Artist() string             { return "Mock Artist" }
func (m *mockPlayer) PeakLevel() float64         { return 0.5 }
func (m *mockPlayer) Updates() <-chan player.State {
	return m.updates
}
func (m *mockPlayer) Close() error {
	m.closed = true
	return nil
}

func TestUIKeybindingsAndPlaybackControls(t *testing.T) {
	mp := newMockPlayer()
	songs := []library.Song{
		{Path: "/music/ArtistA/Album1/Song1.mp3", Title: "Song 1", Artist: "Artist A", Album: "Album 1"},
		{Path: "/music/ArtistB/Album2/Song2.mp3", Title: "Song 2", Artist: "Artist B", Album: "Album 2"},
		{Path: "/music/ArtistC/Album3/Song3.mp3", Title: "Song 3", Artist: "Artist C", Album: "Album 3"},
	}

	m := NewModel(mp, songs, func(ctx context.Context, query string) ([]youtube.Result, error) {
		return []youtube.Result{
			{VideoID: "yt123", Title: "YT Track", Artist: "YT Artist", Duration: "03:45"},
		}, nil
	})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if got := m.searchInput.Width(); got != 50 {
		t.Fatalf("expected search input width 50, got %d", got)
	}
	if !m.isPlaying {
		t.Fatalf("expected initial playback state to be playing")
	}

	// Space toggles pause
	m.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	if m.isPlaying || !mp.paused {
		t.Fatalf("expected space to pause playback")
	}

	// While paused, cassette reel index should not advance on tick
	initialReel := m.reelIndex
	for i := 0; i < 6; i++ {
		m.Update(tickMsg(time.Now()))
	}
	if m.reelIndex != initialReel {
		t.Fatalf("expected cassette reel not to spin while paused")
	}

	// Space resumes playback and ticks spin the cassette reels
	m.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	if !m.isPlaying {
		t.Fatalf("expected space to resume playback")
	}
	for i := 0; i < 3; i++ {
		m.Update(tickMsg(time.Now()))
	}
	if m.reelIndex == initialReel {
		t.Fatalf("expected cassette reel to spin while playing")
	}

	// 'n' moves to next track, 'p' moves back to previous track
	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.queue.CurrentIndex != 1 {
		t.Fatalf("expected CurrentIndex 1 after 'n', got %d", m.queue.CurrentIndex)
	}
	m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	if m.queue.CurrentIndex != 0 {
		t.Fatalf("expected CurrentIndex 0 after 'p', got %d", m.queue.CurrentIndex)
	}

	// 's' shuffles queue while preserving current track
	curBefore, _ := m.queue.Current()
	m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	curAfter, _ := m.queue.Current()
	if curBefore.Source != curAfter.Source {
		t.Fatalf("expected current track to remain %q after shuffle, got %q", curBefore.Source, curAfter.Source)
	}

	// '/' opens search modal
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	if !m.searchOpen {
		t.Fatalf("expected '/' to open search modal")
	}
	modalView := m.View()
	if !modalView.AltScreen {
		t.Fatal("expected search modal to remain on the alternate screen")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.searchOpen {
		t.Fatalf("expected ESC to close search modal")
	}

	// View renders Now Playing, cassette, and queue
	view := m.View()
	if !view.AltScreen {
		t.Fatal("expected full-screen UI to request the alternate screen")
	}
	if !strings.Contains(view.Content, "NASA TUI") || !strings.Contains(view.Content, "UPCOMING QUEUE") {
		t.Fatalf("expected View() to render cassette and queue headers")
	}

	// Resize gate when terminal is too small
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	smallView := m.View()
	if !smallView.AltScreen {
		t.Fatal("expected resize-gate view to remain on the alternate screen")
	}
	if !strings.Contains(smallView.Content, "Terminal too small!") {
		t.Fatalf("expected resize gate on 40x10 window, got:\n%s", smallView.Content)
	}

	// 'q' closes player and quits
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if !mp.closed {
		t.Fatalf("expected 'q' to close player backend")
	}
}

func TestYouTubePrimaryAutoRadioFavoritesAndLyrics(t *testing.T) {
	mp := newMockPlayer()
	songs := []library.Song{
		{Path: "/unmounted/nas/Song1.mp3", Title: "Song 1", Artist: "Artist A", Album: "Album 1"},
	}

	m := NewModel(mp, songs, func(ctx context.Context, query string) ([]youtube.Result, error) {
		return []youtube.Result{
			{VideoID: "yt_seed", Title: "Resonance", Artist: "HOME", Album: "Odyssey", Duration: "03:32"},
		}, nil
	})
	m.SetFavoritesPath(t.TempDir() + "/favorites.json")
	m.SetRadioFunc(func(ctx context.Context, videoID string, limit int) ([]youtube.Result, error) {
		return []youtube.Result{
			{VideoID: "yt_radio_1", Title: "SimpsonWave1995", Artist: "FrankJavCee", Duration: "02:21"},
			{VideoID: "yt_radio_2", Title: "Macintosh Plus", Artist: "Vektroid", Duration: "07:20"},
		}, nil
	})
	m.SetLyricsFunc(func(ctx context.Context, title, artist string) ([]youtube.LyricLine, error) {
		return []youtube.LyricLine{
			{TimeSec: 0, Text: "Synth intro"},
			{TimeSec: 25, Text: "Cruising through the CRT glow"},
		}, nil
	})
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 32})

	// Configure with NAS offline -> switches to Mixtape mode and clears unmounted NAS queue
	m.ConfigurePrimaryYTMusic(false)
	if len(m.queue.Items) != 0 {
		t.Fatalf("expected unmounted NAS queue to be cleared when NAS is offline, got %d items", len(m.queue.Items))
	}

	// Simulate search results arriving and pressing ENTER to play + trigger Auto-Radio
	m.searchOpen = true
	m.Update(searchResultsMsg{
		results: []youtube.Result{
			{VideoID: "yt_seed", Title: "Resonance", Artist: "HOME", Album: "Odyssey", Duration: "03:32"},
		},
	})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.trackTitle != "Resonance" || m.trackArtist != "HOME" {
		t.Fatalf("expected YT track to play immediately, got title=%q artist=%q", m.trackTitle, m.trackArtist)
	}
	// Execute the returned Auto-Radio command
	if cmd != nil {
		msg := cmd()
		m.Update(msg)
	}
	if len(m.queue.Items) != 3 {
		t.Fatalf("expected seed track + 2 auto-radio tracks in queue, got %d", len(m.queue.Items))
	}

	// Verify mpv raw stream title does not overwrite clean YT Music metadata
	m.Update(playerStateMsg(player.State{
		TimePos:  28.0,
		Duration: 212.0,
		Title:    "watch?v=yt_seed",
		Artist:   "Unknown Artist",
	}))
	if m.trackTitle != "Resonance" || m.trackArtist != "HOME" {
		t.Fatalf("expected YT metadata to be preserved over mpv fallback, got %q - %q", m.trackTitle, m.trackArtist)
	}

	// Toggle favorite ('f') and synced lyrics ('l')
	m.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	if len(m.favorites) != 1 || m.favorites[0].VideoID != "yt_seed" {
		t.Fatalf("expected track to be saved to favorites, got %+v", m.favorites)
	}

	_, lyrCmd := m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if lyrCmd != nil {
		m.Update(lyrCmd())
	}
	view := m.View()
	if !strings.Contains(view.Content, "Cruising through the CRT glow") {
		t.Fatalf("expected active synced lyric line in View(), got:\n%s", view.Content)
	}
}

func TestNewModelWithNASOfflineAndSearchPaste(t *testing.T) {
	mp := newMockPlayer()
	t.Setenv("TUI_MUSIC_FAVORITES", t.TempDir()+"/favorites.json")
	songs := []library.Song{
		{Path: "/Volumes/music/Artist/Album/Song1.mp3", Title: "Song 1", Artist: "Artist", Album: "Album"},
	}

	m := NewModelWithNAS(mp, songs, nil, false)
	if len(mp.playedSources) != 0 {
		t.Fatalf("expected no NAS playback attempts when nasMounted=false, got %v", mp.playedSources)
	}
	if len(m.queue.Items) != 0 {
		t.Fatalf("expected empty queue when NAS is offline and no favorites exist, got %d", len(m.queue.Items))
	}

	// Open search modal with '/' and verify Bubble Tea v2 PasteMsg updates searchInput
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	if !m.searchOpen {
		t.Fatal("expected search modal to open")
	}
	m.Update(tea.PasteMsg{Content: "synthwave mix"})
	if got := m.searchInput.Value(); got != "synthwave mix" {
		t.Fatalf("expected pasted query 'synthwave mix', got %q", got)
	}
}

func TestViewExactDimensionsAndBottomControlBar(t *testing.T) {
	mp := newMockPlayer()
	var songs []library.Song
	for i := 0; i < 60; i++ {
		songs = append(songs, library.Song{
			Path:   "/music/Some Very Long Artist Folder Name/Some Very Long Album Folder Name/Track.mp3",
			Title:  "A Very Long Synthwave Track Title With Extra Words",
			Artist: "Some Very Long Artist Folder Name",
			Album:  "Some Very Long Album Folder Name",
		})
	}

	m := NewModel(mp, songs, nil)
	sizes := [][2]int{
		{60, 15},
		{80, 24},
		{100, 30},
		{130, 40},
	}

	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		view := m.View()

		gotH := lipgloss.Height(view.Content)
		gotW := lipgloss.Width(view.Content)
		if gotH != h {
			t.Fatalf("size %dx%d: expected exact view height %d (so bottom control bar is never clipped), got %d", w, h, h, gotH)
		}
		if gotW > w {
			t.Fatalf("size %dx%d: expected view width <= %d, got %d", w, h, w, gotW)
		}

		lines := strings.Split(view.Content, "\n")
		bottomLine := lines[len(lines)-1]
		for _, expectedBtn := range []string{"[/]", "[SPACE]", "[Q]"} {
			if !strings.Contains(bottomLine, expectedBtn) {
				t.Fatalf("size %dx%d: expected bottom control bar to contain %q, got %q", w, h, expectedBtn, bottomLine)
			}
		}
	}
}

func TestPresetCommandStripLocalAndYTFallback(t *testing.T) {
	mp := newMockPlayer()
	songs := []library.Song{
		{Path: "/music/Led Zeppelin/IV/Stairway.mp3", Title: "Stairway to Heaven", Artist: "Led Zeppelin", Album: "Led Zeppelin IV"},
		{Path: "/music/Van Halen/1984/Jump.mp3", Title: "Jump", Artist: "Van Halen", Album: "1984"},
		{Path: "/music/Metallica/Master/Battery.mp3", Title: "Battery", Artist: "Metallica", Album: "Master of Puppets"},
		{Path: "/music/Daft Punk/Discovery/One More Time.mp3", Title: "One More Time", Artist: "Daft Punk", Album: "Discovery"},
	}

	var lastQuery string
	m := NewModel(mp, songs, func(ctx context.Context, query string) ([]youtube.Result, error) {
		lastQuery = query
		return []youtube.Result{
			{VideoID: "yt_80s_1", Title: "Take On Me", Artist: "a-ha", Album: "Hunting High and Low", Duration: "03:45"},
		}, nil
	})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Press '7' -> 70s Classic Rock should match Led Zeppelin from static library
	m.Update(tea.KeyPressMsg{Code: '7', Text: "7"})
	if m.activePreset != "7" {
		t.Fatalf("expected activePreset '7', got %q", m.activePreset)
	}
	if len(m.queue.Items) != 1 || m.queue.Items[0].Artist != "Led Zeppelin" {
		t.Fatalf("expected 70s preset to queue Led Zeppelin, got %+v", m.queue.Items)
	}

	view := m.View()
	for _, label := range []string{"ROCK", "METAL", "70s", "80s", "90s", "00s", "●"} {
		if !strings.Contains(view.Content, label) {
			t.Fatalf("expected preset command strip to contain %q", label)
		}
	}

	// Switch to NAS offline and press '8' -> 80s should fall back to YouTube Music search
	m.nasMounted = false
	_, cmd := m.Update(tea.KeyPressMsg{Code: '8', Text: "8"})
	if cmd == nil {
		t.Fatalf("expected async YouTube fallback command when NAS is offline")
	}
	msg := cmd()
	m.Update(msg)
	if lastQuery == "" || !strings.Contains(strings.ToLower(lastQuery), "80s") {
		t.Fatalf("expected YT fallback query for 80s preset, got %q", lastQuery)
	}
	if m.activePreset != "8" {
		t.Fatalf("expected activePreset '8' after YT fallback, got %q", m.activePreset)
	}
	if len(m.queue.Items) != 1 || m.queue.Items[0].Title != "Take On Me" {
		t.Fatalf("expected YT fallback track in queue, got %+v", m.queue.Items)
	}
}

func TestPresetVarietyCapArtistSeparationAndTags(t *testing.T) {
	var songs []library.Song

	// Simulate catalog skew: 100 Dave Matthews Band tracks vs 25 other artists with 3 tracks each.
	for i := 0; i < 100; i++ {
		songs = append(songs, library.Song{
			Path:   fmt.Sprintf("/Volumes/music/Dave Matthews Band/Live/%02d Track.mp3", i+1),
			Title:  fmt.Sprintf("DMB Track %d", i+1),
			Artist: "Dave Matthews Band",
			Album:  "Live",
			Genre:  "Indie",
		})
	}
	for a := 0; a < 25; a++ {
		artist := fmt.Sprintf("Indie Artist %02d", a+1)
		for tr := 0; tr < 3; tr++ {
			songs = append(songs, library.Song{
				Path:   fmt.Sprintf("/Volumes/music/%s/Album/%02d Song.mp3", artist, tr+1),
				Title:  fmt.Sprintf("Song %d", tr+1),
				Artist: artist,
				Album:  "Album",
				Genre:  "Indie Rock",
			})
		}
	}

	preset, ok := FindPreset("3") // INDIE
	if !ok {
		t.Fatal("expected INDIE preset '3' to exist")
	}

	rng := rand.New(rand.NewSource(42))
	picked := MatchPresetSongs(songs, preset, rng, 50)
	if len(picked) != 50 {
		t.Fatalf("expected 50 tracks, got %d", len(picked))
	}

	counts := make(map[string]int)
	for i, s := range picked {
		counts[s.Artist]++
		if i > 0 && picked[i-1].Artist == s.Artist {
			t.Fatalf("found back-to-back repeat of artist %q at indices %d and %d", s.Artist, i-1, i)
		}
	}
	if counts["Dave Matthews Band"] > 2 {
		t.Fatalf("expected DMB to be capped at <= 2 tracks out of 50, got %d", counts["Dave Matthews Band"])
	}
	if len(counts) < 25 {
		t.Fatalf("expected high artist variety (>=25 unique artists), got %d", len(counts))
	}

	// Verify explicit Year tags override artist decade keywords (1998 Metallica -> 90s, not 80s)
	yearSongs := []library.Song{
		{Path: "/Volumes/music/Metallica/Garage Inc/Track.mp3", Title: "Whiskey in the Jar", Artist: "Metallica", Album: "Garage Inc", Year: 1998},
		{Path: "/Volumes/music/Miles Davis/Kind of Blue/So What.mp3", Title: "So What", Artist: "Miles Davis", Album: "Kind of Blue", Genre: "Jazz", Year: 1959},
	}
	p80s, _ := FindPreset("8")
	p90s, _ := FindPreset("9")
	pLounge, _ := FindPreset("5")

	if got := MatchPresetSongs(yearSongs, p80s, rng, 50); len(got) != 0 {
		t.Fatalf("expected 1998 Metallica track not to match 80s preset, got %+v", got)
	}
	if got := MatchPresetSongs(yearSongs, p90s, rng, 50); len(got) != 1 || got[0].Artist != "Metallica" {
		t.Fatalf("expected 1998 Metallica track to match 90s preset by Year tag, got %+v", got)
	}
	if got := MatchPresetSongs(yearSongs, pLounge, rng, 50); len(got) != 1 || got[0].Artist != "Miles Davis" {
		t.Fatalf("expected Jazz-tagged Miles Davis track to match LOUNGE preset by Genre tag, got %+v", got)
	}
}

func TestPresetStrictMatchingExcludesFalsePositivesAndKaraoke(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	p60s, _ := FindPreset("6")
	p70s, _ := FindPreset("7")
	p80s, _ := FindPreset("8")
	p00s, _ := FindPreset("0")

	songs := []library.Song{
		// Previously leaked into 80s via "Atavan Halen" containing "van halen"
		{
			Path:   "/Volumes/music/Fall Out Boy/From Under The Cork Tree/07 7 Minutes In Heaven (Atavan Halen).mp3",
			Title:  "7 Minutes In Heaven (Atavan Halen)",
			Artist: "Fall Out Boy",
			Album:  "From Under The Cork Tree",
			Year:   0,
		},
		// Previously leaked into 70s via "Kings And Queens" containing "queen"
		{
			Path:   "/Volumes/music/30 Seconds To Mars/Kings And Queens - Single/02 Kings And Queens (Album Version).mp3",
			Title:  "Kings And Queens (Album Version)",
			Artist: "30 Seconds To Mars",
			Album:  "Kings And Queens - Single",
			Year:   0,
		},
		// Previously leaked into 80s via "Fuck The Police" containing "the police"
		{
			Path:   "/Volumes/music/N.W.A./Straight Outta Compton/02 Fuck The Police.mp3",
			Title:  "Fuck The Police",
			Artist: "N.W.A.",
			Album:  "Straight Outta Compton",
			Year:   0,
		},
		// Previously leaked into 80s via "Punk Goes 80's" containing "80's"
		{
			Path:   "/Volumes/music/Motion City Soundtrack/Punk Goes 80's/05 Pop Song 89.mp3",
			Title:  "Pop Song 89",
			Artist: "Motion City Soundtrack",
			Album:  "Punk Goes 80's",
			Year:   0,
		},
		// Cover album with its recording year (2005) belongs in 00s, never 80s
		{
			Path:   "/Volumes/music/Emery/Punk Goes 80's/03 Holding Out For A Hero.mp3",
			Title:  "Holding Out For A Hero",
			Artist: "Emery",
			Album:  "Punk Goes 80's",
			Year:   2005,
		},
		// Karaoke / sound-alike tracks must be excluded even with an 80s Year tag
		{
			Path:   "/Volumes/music/Countdown Singers/100 Hits of the 80s/01 Take On Me.mp3",
			Title:  "Take On Me",
			Artist: "Countdown Singers",
			Album:  "100 Hits of the 80s",
			Year:   1985,
		},
		// Partial artist name collision ("Queens of the Stone Age" must not match "queen")
		{
			Path:   "/Volumes/music/Queens of the Stone Age/Songs for the Deaf/02 No One Knows.mp3",
			Title:  "No One Knows",
			Artist: "Queens of the Stone Age",
			Album:  "Songs for the Deaf",
			Year:   0,
		},
		// Legitimate fallback matches when Year == 0
		{
			Path:   "/Volumes/music/Beatles/Help/01 Help!.mp3",
			Title:  "Help!",
			Artist: "Beatles",
			Album:  "Help",
			Year:   0,
		},
		{
			Path:   "/Volumes/music/Eric Clapton & B.B. King/Riding With The King/01 Track.mp3",
			Title:  "Riding With The King",
			Artist: "Eric Clapton & B.B. King",
			Album:  "Riding With The King",
			Year:   0,
		},
		{
			Path:   "/Volumes/music/Van Halen/1984/02 Jump.mp3",
			Title:  "Jump",
			Artist: "Van Halen",
			Album:  "1984",
			Year:   1984,
		},
	}

	got70s := MatchPresetSongs(songs, p70s, rng, 50)
	if len(got70s) != 0 {
		t.Fatalf("expected 0 false-positive matches in 70s, got %+v", got70s)
	}

	got80s := MatchPresetSongs(songs, p80s, rng, 50)
	if len(got80s) != 1 || got80s[0].Artist != "Van Halen" {
		t.Fatalf("expected only Van Halen in 80s (excluding FOB, N.W.A., Punk Goes 80's, Countdown Singers), got %+v", got80s)
	}

	got60s := MatchPresetSongs(songs, p60s, rng, 50)
	if len(got60s) != 2 {
		t.Fatalf("expected Beatles + Eric Clapton & B.B. King in 60s fallback, got %+v", got60s)
	}

	got00s := MatchPresetSongs(songs, p00s, rng, 50)
	artists00s := make(map[string]bool)
	for _, s := range got00s {
		artists00s[s.Artist] = true
	}
	if !artists00s["Fall Out Boy"] || !artists00s["Emery"] || !artists00s["Motion City Soundtrack"] {
		t.Fatalf("expected Fall Out Boy, Emery (2005 cover), and Motion City Soundtrack in 00s, got %+v", got00s)
	}
}

func TestRealSongsJSONDecadeIntegrity(t *testing.T) {
	songs, err := library.Load("../../songs.json")
	if err != nil {
		t.Skipf("skipping real songs.json integrity check: %v", err)
	}
	rng := rand.New(rand.NewSource(1234))

	for _, preset := range DefaultPresets {
		matchedAll := MatchPresetSongs(songs, preset, rng, 0)
		sampled := MatchPresetSongs(songs, preset, rng, maxPresetQueueTracks)

		artists := make(map[string]bool)
		minYr, maxYr := 9999, 0
		for _, s := range matchedAll {
			artists[s.Artist] = true
			if strings.EqualFold(s.Artist, "Countdown Singers") {
				t.Fatalf("preset [%s] %s included excluded karaoke artist Countdown Singers", preset.Key, preset.Label)
			}
			if preset.Group == "decade" && s.Year > 0 {
				if s.Year < preset.YearMin || s.Year > preset.YearMax {
					t.Fatalf("preset [%s] %s included out-of-decade track %q by %q (year=%d)",
						preset.Key, preset.Label, s.Title, s.Artist, s.Year)
				}
				if s.Year < minYr {
					minYr = s.Year
				}
				if s.Year > maxYr {
					maxYr = s.Year
				}
			}
			if preset.Key == "8" && strings.EqualFold(s.Artist, "Fall Out Boy") {
				t.Fatalf("80s station must not include Fall Out Boy, got %+v", s)
			}
			if preset.Key == "7" && strings.EqualFold(s.Artist, "30 Seconds To Mars") {
				t.Fatalf("70s station must not include 30 Seconds To Mars, got %+v", s)
			}
		}

		if len(sampled) == 0 {
			t.Fatalf("preset [%s] %s matched 0 tracks", preset.Key, preset.Label)
		}
		if preset.Group == "decade" {
			t.Logf("[%s] %-6s | pool=%4d tracks (%3d artists) | years=%d-%d | queue=%2d",
				preset.Key, preset.Label, len(matchedAll), len(artists), minYr, maxYr, len(sampled))
		} else {
			t.Logf("[%s] %-6s | pool=%4d tracks (%3d artists) | queue=%2d",
				preset.Key, preset.Label, len(matchedAll), len(artists), len(sampled))
		}
	}
}

func TestThemePickerLivePreviewCancelAndPersistence(t *testing.T) {
	cfgPath := t.TempDir() + "/config.json"
	t.Setenv("TUI_MUSIC_CONFIG", cfgPath)
	t.Setenv("TUI_MUSIC_THEME", "")

	mp := newMockPlayer()
	songs := []library.Song{
		{Path: "/music/Van Halen/1984/Jump.mp3", Title: "Jump", Artist: "Van Halen", Album: "1984", Year: 1984},
	}

	m := NewModel(mp, songs, nil)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Default theme should be Catppuccin Mocha ("mocha")
	if got := m.ActiveTheme().ID; got != "mocha" {
		t.Fatalf("expected default theme 'mocha', got %q", got)
	}

	// Press 't' to open Theme Picker modal
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	if !m.themeOpen {
		t.Fatal("expected 't' to open Theme Picker modal")
	}

	modalView := m.View()
	if !modalView.AltScreen {
		t.Fatal("expected theme modal to remain on alt screen")
	}
	for _, want := range []string{"SELECT DECK THEME", "Catppuccin Mocha", "Hi-Fi VFD", "Synthwave Outrun", "██"} {
		if !strings.Contains(modalView.Content, want) {
			t.Fatalf("expected theme modal view to contain %q", want)
		}
	}

	// Arrow down previews the next theme live ("vfd"), then ESC reverts to "mocha"
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := m.ActiveTheme().ID; got != "vfd" {
		t.Fatalf("expected live preview of 'vfd' on down arrow, got %q", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.themeOpen {
		t.Fatal("expected ESC to close theme modal")
	}
	if got := m.ActiveTheme().ID; got != "mocha" {
		t.Fatalf("expected ESC to revert theme back to 'mocha', got %q", got)
	}
	if saved := LoadSavedTheme(cfgPath); saved != "" {
		t.Fatalf("expected ESC cancel not to write config, got %q", saved)
	}

	// Re-open, arrow down twice to "synthwave", press ENTER -> applies & saves
	m.Update(tea.KeyPressMsg{Code: 't', Text: "t"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if got := m.ActiveTheme().ID; got != "synthwave" {
		t.Fatalf("expected live preview of 'synthwave', got %q", got)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.themeOpen {
		t.Fatal("expected ENTER to close theme modal")
	}
	if got := m.ActiveTheme().ID; got != "synthwave" {
		t.Fatalf("expected active theme 'synthwave' after ENTER, got %q", got)
	}
	if saved := LoadSavedTheme(cfgPath); saved != "synthwave" {
		t.Fatalf("expected saved theme 'synthwave' in %s, got %q", cfgPath, saved)
	}

	// A fresh Model using the same config path should automatically restore "synthwave"
	m2 := NewModel(newMockPlayer(), songs, nil)
	if got := m2.ActiveTheme().ID; got != "synthwave" {
		t.Fatalf("expected new model to restore saved theme 'synthwave', got %q", got)
	}

	// Every built-in theme must render cleanly at standard 100x30 dimensions without overflow
	for _, th := range BuiltInThemes {
		if !m2.SetTheme(th.ID) {
			t.Fatalf("SetTheme(%q) failed", th.ID)
		}
		m2.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		v := m2.View()
		if gotH := lipgloss.Height(v.Content); gotH != 30 {
			t.Fatalf("theme %q rendered height %d, want 30", th.ID, gotH)
		}
		if gotW := lipgloss.Width(v.Content); gotW > 100 {
			t.Fatalf("theme %q rendered width %d > 100", th.ID, gotW)
		}
	}
}

func TestAudioReactiveWaveLoudPeaksVsSilence(t *testing.T) {
	mp := newMockPlayer()
	songs := []library.Song{
		{Path: "/music/Artist/Album/Track.mp3", Title: "Track", Artist: "Artist", Album: "Album"},
	}
	m := NewModel(mp, songs, nil)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Feed live loud beat telemetry (HasAudioLevel = true)
	m.Update(playerStateMsg(player.State{
		Paused:        false,
		PeakLevel:     0.90,
		RMSLevel:      0.55,
		HasAudioLevel: true,
	}))
	for i := 0; i < 6; i++ {
		m.Update(tickMsg(time.Now()))
	}
	loudVal := m.waveHistory[len(m.waveHistory)-1]
	if loudVal < 0.65 {
		t.Fatalf("expected loud audio telemetry to drive wave high (>0.65), got %v", loudVal)
	}

	// Feed live silence telemetry (Peak=0, RMS=0, HasAudioLevel=true) -> must drop flat, not fake sine wave
	m.Update(playerStateMsg(player.State{
		Paused:        false,
		PeakLevel:     0,
		RMSLevel:      0,
		HasAudioLevel: true,
	}))
	for i := 0; i < 12; i++ {
		m.Update(tickMsg(time.Now()))
	}
	silentVal := m.waveHistory[len(m.waveHistory)-1]
	if silentVal > 0.05 {
		t.Fatalf("expected live silence to settle wave flat (<0.05), got %v", silentVal)
	}
}

func TestHiFiDeckLayoutAndLibraryDrawer(t *testing.T) {
	mp := newMockPlayer()
	songs := []library.Song{
		{Path: "/music/Van Halen/1984/02 Jump.mp3", Title: "Jump", Artist: "Van Halen", Album: "1984", Year: 1984},
		{Path: "/music/Led Zeppelin/IV/04 Stairway.mp3", Title: "Stairway to Heaven", Artist: "Led Zeppelin", Album: "Led Zeppelin IV", Year: 1971},
	}

	m := NewModel(mp, songs, nil)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	// Feed a few audio peaks so the hero VU visualizer draws real Braille peaks
	for i := 0; i < 40; i++ {
		lvl := 0.25 + 0.65*float64(i%5)/4.0
		m.Update(playerStateMsg(player.State{
			Paused:        false,
			TimePos:       62,
			Duration:      241,
			PeakLevel:     lvl,
			RMSLevel:      lvl * 0.6,
			HasAudioLevel: true,
		}))
		m.Update(tickMsg(time.Now()))
	}

	mainView := m.View()
	for _, want := range []string{"NASA TUI", "CrO2", "0dB", "-12", "-24", "UPCOMING QUEUE", "[M]"} {
		if !strings.Contains(mainView.Content, want) {
			t.Fatalf("expected Hi-Fi deck main view to contain %q", want)
		}
	}
	// Library tree folders should be tucked away in the [M] drawer, not front-and-center
	if strings.Contains(mainView.Content, "▸ 📁") {
		t.Fatal("expected NAS library tree folders to stay out of the main radio view until [M] is pressed")
	}

	// Press 'm' -> opens Library & Mixtape drawer modal
	m.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	if !m.libraryOpen {
		t.Fatal("expected 'm' to open Library & Mixtape drawer")
	}
	drawerView := m.View()
	if !drawerView.AltScreen {
		t.Fatal("expected Library drawer to remain on alt screen")
	}
	for _, want := range []string{"NAS LIBRARY", "MIXTAPE", "▸ 📁"} {
		if !strings.Contains(drawerView.Content, want) {
			t.Fatalf("expected Library drawer to contain %q", want)
		}
	}

	// TAB switches between NAS Library and Mixtape tabs inside the drawer
	prevMode := m.leftMode
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.leftMode == prevMode {
		t.Fatal("expected TAB inside Library drawer to toggle between NAS Library and Mixtape")
	}
	m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
	if m.leftMode != modeNASTree {
		t.Fatal("expected '1' inside Library drawer to select NAS Library tab")
	}

	// Expand Artist -> Album -> activate Track -> plays immediately and closes drawer
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // expand artist
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})  // album
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // expand album
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})  // track
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) // play track
	if m.libraryOpen {
		t.Fatal("expected playing a track from Library drawer to close drawer back to Hi-Fi deck")
	}

	// Re-open and verify ESC closes cleanly
	m.Update(tea.KeyPressMsg{Code: 'm', Text: "m"})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.libraryOpen {
		t.Fatal("expected ESC to close Library drawer")
	}
}

func TestCassetteDeckUniformGeometryAndTapePacks(t *testing.T) {
	mp := newMockPlayer()
	songs := []library.Song{
		{Path: "/music/Van Halen/1984/02 Jump.mp3", Title: "Jump", Artist: "Van Halen", Album: "1984", Year: 1984},
	}
	m := NewModel(mp, songs, nil)
	m.duration = 200

	// Tape pack unwinds from left (full at 0%) to right (full at 100%)
	lStart, rStart := tapePackRings(0.0, 3)
	lEnd, rEnd := tapePackRings(1.0, 3)
	if lStart != "▓▓▓" || rStart != "   " {
		t.Fatalf("at 0%% expected full left pack and empty right pack, got left=%q right=%q", lStart, rStart)
	}
	if lEnd != "   " || rEnd != "▓▓▓" {
		t.Fatalf("at 100%% expected empty left pack and full right pack, got left=%q right=%q", lEnd, rEnd)
	}

	// Verify every row of Grand (43 cols) and Medium (35 cols) has exact uniform display width
	for _, playing := range []bool{true, false} {
		m.isPlaying = playing
		for frame := 0; frame < 4; frame++ {
			m.reelIndex = frame
			for _, pct := range []float64{0.0, 0.5, 1.0} {
				grand := m.renderGrandCassette(pct, 10)
				for idx, line := range strings.Split(grand, "\n") {
					if w := lipgloss.Width(line); w != 43 {
						t.Fatalf("grand cassette row %d (playing=%v frame=%d pct=%.1f): width=%d, want 43; line=%q",
							idx, playing, frame, pct, w, line)
					}
				}
				med := m.renderMediumCassette(pct)
				for idx, line := range strings.Split(med, "\n") {
					if w := lipgloss.Width(line); w != 35 {
						t.Fatalf("medium cassette row %d (playing=%v frame=%d pct=%.1f): width=%d, want 35; line=%q",
							idx, playing, frame, pct, w, line)
					}
				}
			}
		}
	}
}
