package ui

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"

	"tui-music/internal/library"
	"tui-music/internal/youtube"
)

// Preset defines one static hardware-style station button (keys 1-9, 0) on the command strip.
// Each preset filters the local NAS library using embedded genre/year tags plus curated
// artist/album/path keywords, deals tracks round-robin by artist for maximum variety,
// and falls back to a curated YouTube Music search query when the NAS is offline.
type Preset struct {
	Key                string
	Label              string
	ShortLabel         string
	FullName           string
	Group              string // "genre" (1-5) or "decade" (6-0)
	YTQuery            string
	Genres             []string // Optional ID3/MP4 genre tag substrings (case-insensitive)
	YearMin            int      // Optional inclusive start year for decade presets
	YearMax            int      // Optional inclusive end year for decade presets
	Keywords           []string // Artist keywords matched strictly against normalized Artist (never titles/paths)
	CompilationFolders []string // Exact compilation album/folder names matched only when Year == 0
}

const (
	maxPresetQueueTracks    = 50
	defaultMaxTracksPerArtist = 2
)

// DefaultPresets defines the 10 static command-strip presets arranged in keyboard order (1-9, 0):
//   - Keys 1-5: Genre / Style bank (Rock, Metal, Indie, Beats, Lounge)
//   - Keys 6-0: Decade bank (60s, 70s, 80s, 90s, 00s) matching the decade digit directly
var DefaultPresets = []Preset{
	{
		Key:        "1",
		Label:      "ROCK",
		ShortLabel: "RCK",
		FullName:   "Alt & Modern Rock",
		Group:      "genre",
		YTQuery:    "alternative modern rock greatest hits",
		Genres:     []string{"rock", "alternative", "alt-rock", "alt rock", "post-hardcore", "progressive rock", "hard rock", "grunge"},
		Keywords: []string{
			"foo fighters", "incubus", "coheed and cambria", "thrice", "dredg",
			"muse", "radiohead", "the mars volta", "circa survive", "the dear hunter",
			"sparta", "steve vai", "ac/dc", "ac_dc", "a perfect circle",
			"rage against the machine", "nine inch nails", "red hot chili peppers",
			"tenacious d", "the killers", "weezer",
		},
	},
	{
		Key:        "2",
		Label:      "METAL",
		ShortLabel: "MTL",
		FullName:   "Metal & Heavy",
		Group:      "genre",
		YTQuery:    "heavy metal hard rock playlist",
		Genres:     []string{"metal", "heavy metal", "metalcore", "nu-metal", "nu metal", "hardcore", "thrash", "death metal"},
		Keywords: []string{
			"metallica", "pantera", "tool", "deftones", "sevendust", "korn",
			"limp bizkit", "killswitch engage", "atreyu", "underoath",
			"system of a down", "mudvayne", "linkin park", "slipknot",
			"august burns red", "every time i die", "periphery", "dream theater",
			"protest the hero", "dethklok", "p.o.d.", "staind", "poison the well",
			"marilyn manson", "austrian death machine", "glassjaw", "cave in",
		},
	},
	{
		Key:        "3",
		Label:      "INDIE",
		ShortLabel: "IND",
		FullName:   "Indie, Jam & Chill",
		Group:      "genre",
		YTQuery:    "indie acoustic jam band chill mix",
		Genres:     []string{"indie", "acoustic", "jam", "folk", "singer-songwriter", "singer/songwriter", "americana", "chill"},
		Keywords: []string{
			"dave matthews", "dave matthews band", "john mayer", "death cab for cutie",
			"minus the bear", "coldplay", "copeland", "mutemath", "the fray",
			"the derek trucks band", "ben folds five", "jack's mannequin",
			"margot & the nuclear so and so's", "counting crows", "hootie & the blowfish",
			"the rocket summer", "anthony green", "bryan shelton",
		},
	},
	{
		Key:        "4",
		Label:      "BEATS",
		ShortLabel: "BTS",
		FullName:   "Hip-Hop & Electronic",
		Group:      "genre",
		YTQuery:    "classic hip hop electronic groove mix",
		Genres:     []string{"hip-hop", "hip hop", "rap", "electronic", "electronica", "dance", "house", "techno", "edm", "r&b", "funk"},
		Keywords: []string{
			"daft punk", "kanye west", "outkast", "prodigy", "snoop dogg",
			"the notorious b.i.g.", "lupe fiasco", "head automatica",
			"the secret handshake", "cobra starship",
		},
	},
	{
		Key:        "5",
		Label:      "LOUNGE",
		ShortLabel: "LNG",
		FullName:   "Jazz, Blues & Crooners",
		Group:      "genre",
		YTQuery:    "classic crooners jazz blues lounge mix",
		Genres:     []string{"jazz", "blues", "swing", "lounge", "soul", "easy listening", "vocal", "big band", "bossa nova"},
		Keywords: []string{
			"frank sinatra", "dean martin", "michael buble", "b.b. king",
			"chuck berry", "the derek trucks band", "santana",
		},
	},
	{
		Key:        "6",
		Label:      "60s",
		ShortLabel: "60s",
		FullName:   "60s Classics",
		Group:      "decade",
		YTQuery:    "60s classic rock oldies hits",
		YearMin:            1960,
		YearMax:            1969,
		CompilationFolders: []string{"60's music", "60s music", "60's hits", "60s hits"},
		Keywords: []string{
			"the beatles", "jimi hendrix", "the rolling stones", "chuck berry",
			"frank sinatra", "dean martin", "b.b. king",
		},
	},
	{
		Key:                "7",
		Label:              "70s",
		ShortLabel:         "70s",
		FullName:           "70s Classic Rock",
		Group:              "decade",
		YTQuery:            "70s classic rock greatest hits",
		YearMin:            1970,
		YearMax:            1979,
		CompilationFolders: []string{"70's music", "70s music", "70's hits", "70s hits"},
		Keywords: []string{
			"led zeppelin", "ac/dc", "aerosmith", "boston", "queen",
			"pink floyd", "santana", "the rolling stones", "eagles",
			"fleetwood mac", "lynyrd skynyrd",
		},
	},
	{
		Key:                "8",
		Label:              "80s",
		ShortLabel:         "80s",
		FullName:           "80s Hits & Rock",
		Group:              "decade",
		YTQuery:            "80s rock pop greatest hits",
		YearMin:            1980,
		YearMax:            1989,
		CompilationFolders: []string{"80's music", "80s music", "80's hits", "80s hits"},
		Keywords: []string{
			"van halen", "michael jackson", "prince", "the police", "u2",
			"huey lewis & the news", "genesis", "metallica", "weird al yankovic",
			"steve vai", "bon jovi", "journey", "def leppard", "guns n' roses",
		},
	},
	{
		Key:                "9",
		Label:              "90s",
		ShortLabel:         "90s",
		FullName:           "90s Alt & Rock",
		Group:              "decade",
		YTQuery:            "90s alternative rock greatest hits",
		YearMin:            1990,
		YearMax:            1999,
		CompilationFolders: []string{"90's music", "90s music", "90's hits", "90s hits"},
		Keywords: []string{
			"foo fighters", "green day", "hootie & the blowfish",
			"counting crows", "third eye blind", "weezer", "sublime",
			"red hot chili peppers", "smashing pumpkins", "nine inch nails",
			"rage against the machine", "offspring", "dave matthews band",
			"ben folds five", "nirvana", "pearl jam", "soundgarden",
		},
	},
	{
		Key:                "0",
		Label:              "00s",
		ShortLabel:         "00s",
		FullName:           "00s Emo & Pop-Punk",
		Group:              "decade",
		YTQuery:            "2000s pop punk emo alternative rock hits",
		YearMin:            2000,
		YearMax:            2009,
		CompilationFolders: []string{"00's music", "00s music", "2000s music", "2000s hits"},
		Keywords: []string{
			"blink-182", "fall out boy", "jimmy eat world", "dashboard confessional",
			"paramore", "taking back sunday", "the killers", "all time low",
			"yellowcard", "new found glory", "motion city soundtrack",
			"the starting line", "anberlin", "the used", "hawthorne heights",
			"senses fail", "cartel", "the academy is...", "the all-american rejects",
			"bayside", "story of the year", "say anything", "emery", "finch",
			"saosin", "armor for sleep", "further seems forever", "thursday",
			"the maine", "four year strong", "set your goals", "angels & airwaves",
		},
	},
}

// FindPreset looks up a preset by its single-digit key ("0"-"9").
func FindPreset(key string) (Preset, bool) {
	for _, p := range DefaultPresets {
		if p.Key == key {
			return p, true
		}
	}
	return Preset{}, false
}

// isExcludedFromPresets filters out karaoke / sound-alike tribute acts so
// automatic station presets stay focused on original artists.
func isExcludedFromPresets(norm library.Song) bool {
	artist := strings.ToLower(strings.TrimSpace(norm.Artist))
	if artist == "countdown singers" || strings.Contains(artist, "karaoke") ||
		strings.Contains(artist, "sound-alike") || strings.Contains(artist, "soundalike") {
		return true
	}
	return false
}

func normalizeArtistToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "’", "'")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func stripLeadingThe(s string) string {
	return strings.TrimPrefix(s, "the ")
}

// artistMatchesKeyword matches a preset artist keyword strictly against the
// normalized Artist field (never song titles, albums, or file paths). It handles
// optional leading "The " and collaboration credits (e.g., "Eric Clapton & B.B. King").
func artistMatchesKeyword(artist, keyword string) bool {
	a := normalizeArtistToken(artist)
	kw := normalizeArtistToken(keyword)
	if a == "" || kw == "" {
		return false
	}
	if a == kw || stripLeadingThe(a) == stripLeadingThe(kw) {
		return true
	}

	// Split common collaboration delimiters and check each participating artist exactly.
	replacer := strings.NewReplacer(
		" featuring ", "|",
		" feat. ", "|",
		" feat ", "|",
		" ft. ", "|",
		" ft ", "|",
		" with ", "|",
		" & ", "|",
		" + ", "|",
		", ", "|",
		"(", "|",
		")", "|",
	)
	for _, part := range strings.Split(replacer.Replace(a), "|") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if p == kw || stripLeadingThe(p) == stripLeadingThe(kw) {
			return true
		}
	}
	return false
}

func matchesCompilationFolder(norm library.Song, folders []string) bool {
	if len(folders) == 0 {
		return false
	}
	albumLower := strings.ToLower(strings.TrimSpace(norm.Album))
	if strings.Contains(albumLower, "punk goes") || strings.Contains(albumLower, "tribute") {
		return false
	}
	for _, folder := range folders {
		f := strings.ToLower(strings.TrimSpace(folder))
		if albumLower == f {
			return true
		}
	}
	return false
}

func presetMatchesSong(norm library.Song, preset Preset) bool {
	if isExcludedFromPresets(norm) {
		return false
	}

	// Decade presets trust an explicit Year tag (or filename year) when present.
	if preset.YearMin > 0 && preset.YearMax > 0 && norm.Year > 0 {
		return norm.Year >= preset.YearMin && norm.Year <= preset.YearMax
	}

	// Genre presets match embedded Genre tags directly when present.
	if len(preset.Genres) > 0 && norm.Genre != "" {
		genreLower := strings.ToLower(norm.Genre)
		for _, g := range preset.Genres {
			if strings.Contains(genreLower, g) {
				return true
			}
		}
	}

	// Fallback/boost: match curated artist keywords strictly against Artist (never titles/paths).
	for _, kw := range preset.Keywords {
		if artistMatchesKeyword(norm.Artist, kw) {
			return true
		}
	}

	// Optional decade compilation folder fallback (only reached when Year == 0).
	if matchesCompilationFolder(norm, preset.CompilationFolders) {
		return true
	}
	return false
}

// MatchPresetSongs filters songs matching preset (via Year/Genre tags and static keywords),
// normalizes NAS metadata, and deals tracks round-robin by artist with a per-artist cap and
// back-to-back artist separation so large discographies cannot dominate a station.
func MatchPresetSongs(songs []library.Song, preset Preset, rng *rand.Rand, limit int) []library.Song {
	if len(songs) == 0 || (len(preset.Keywords) == 0 && len(preset.Genres) == 0 && preset.YearMin == 0) {
		return nil
	}

	buckets := make(map[string][]library.Song)
	for _, s := range songs {
		norm := library.NormalizeSong(s)
		if !presetMatchesSong(norm, preset) {
			continue
		}
		artistKey := strings.ToLower(strings.TrimSpace(norm.Artist))
		if artistKey == "" {
			artistKey = "unknown artist"
		}
		buckets[artistKey] = append(buckets[artistKey], norm)
	}
	if len(buckets) == 0 {
		return nil
	}

	// Deterministic baseline order before shuffling with rng.
	artistKeys := make([]string, 0, len(buckets))
	for k := range buckets {
		artistKeys = append(artistKeys, k)
	}
	sort.Strings(artistKeys)

	for _, k := range artistKeys {
		tracks := buckets[k]
		if rng != nil && len(tracks) > 1 {
			rng.Shuffle(len(tracks), func(i, j int) {
				tracks[i], tracks[j] = tracks[j], tracks[i]
			})
		}
	}

	// Cap tracks per artist (default 2) when enough unique artists exist to fill the station;
	// scale up automatically when fewer unique artists matched so the station stays full.
	maxPerArtist := 0
	if limit > 0 {
		maxPerArtist = defaultMaxTracksPerArtist
		if len(artistKeys)*maxPerArtist < limit {
			maxPerArtist = (limit + len(artistKeys) - 1) / len(artistKeys)
		}
	}

	var result []library.Song
	lastArtist := ""

	for round := 0; ; round++ {
		if maxPerArtist > 0 && round >= maxPerArtist {
			break
		}
		if limit > 0 && len(result) >= limit {
			break
		}

		// Collect artists that still have a track available for this round.
		active := make([]string, 0, len(artistKeys))
		for _, k := range artistKeys {
			if round < len(buckets[k]) {
				active = append(active, k)
			}
		}
		if len(active) == 0 {
			break
		}

		if rng != nil && len(active) > 1 {
			rng.Shuffle(len(active), func(i, j int) {
				active[i], active[j] = active[j], active[i]
			})
		}

		// Prevent back-to-back artist repeats across round boundaries.
		if lastArtist != "" && len(active) > 1 && active[0] == lastArtist {
			swapIdx := 1
			if rng != nil && len(active) > 2 {
				swapIdx = 1 + rng.Intn(len(active)-1)
			}
			active[0], active[swapIdx] = active[swapIdx], active[0]
		}

		for _, k := range active {
			result = append(result, buckets[k][round])
			lastArtist = k
			if limit > 0 && len(result) >= limit {
				break
			}
		}
	}

	return result
}

// renderPresetStrip renders the 0-9 hardware preset command strip.
// When height >= 3 and width >= 80, it renders tactile 3-row CRT push-buttons with
// glowing active LEDs and distinct Genre (1-5) vs. Decade (6-0) color accents.
// On compact terminals it gracefully falls back to a 1-row pill bar so all 10 presets stay visible.
func (m *Model) renderPresetStrip(totalWidth, stripHeight int) string {
	if stripHeight < 3 || totalWidth < 80 {
		return m.renderPresetStripCompact(totalWidth)
	}
	return m.renderPresetStripButtons(totalWidth)
}

func (m *Model) renderPresetStripButtons(totalWidth int) string {
	count := len(DefaultPresets)
	// Distribute exact totalWidth across all 10 buttons with 0 overflow.
	baseW := totalWidth / count
	rem := totalWidth % count

	buttons := make([]string, 0, count)
	for i, p := range DefaultPresets {
		btnW := baseW
		if i < rem {
			btnW++
		}
		isActive := m.activePreset == p.Key
		isLoading := m.presetLoading == p.Key

		// Bank color theme: Genres (1-5) use Cyan/Purple; Decades (6-0) use Amber/Pink.
		borderColor := colorPurple
		keyBg := colorPurple
		labelFg := colorCyan
		if p.Group == "decade" {
			borderColor = colorPink
			keyBg = colorAmber
			labelFg = colorAmber
		}

		led := "─"
		ledColor := borderColor
		if isLoading {
			borderColor = colorAmber
			keyBg = colorAmber
			labelFg = colorAmber
			led = "◌"
			ledColor = colorAmber
		} else if isActive {
			borderColor = colorPhosphor
			keyBg = colorPhosphor
			labelFg = colorPhosphor
			led = "●"
			ledColor = colorPhosphor
		}

		innerW := max(4, btnW-2) // inside left & right box borders

		// Top border: ╭●[7]──╮  or ╭─[7]──╮
		keyBadge := lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDarkBg).
			Background(keyBg).
			Render("[" + p.Key + "]")

		borderSt := lipgloss.NewStyle().Foreground(borderColor)
		ledSt := lipgloss.NewStyle().Bold(true).Foreground(ledColor)

		// Inner top occupies: led (1) + "[X]" (3) + trailing dashes
		dashCount := innerW - 4
		if dashCount < 0 {
			dashCount = 0
		}
		topLine := borderSt.Render("╭") + ledSt.Render(led) + keyBadge + borderSt.Render(strings.Repeat("─", dashCount)+"╮")

		// Middle label row: centered inside box, highlighted background when active
		lbl := p.Label
		if lipgloss.Width(lbl) > innerW {
			lbl = p.ShortLabel
		}
		lbl = truncateStr(lbl, innerW)
		padTotal := innerW - lipgloss.Width(lbl)
		padL := padTotal / 2
		padR := padTotal - padL

		midText := strings.Repeat(" ", padL) + lbl + strings.Repeat(" ", padR)
		midSt := lipgloss.NewStyle().Bold(isActive || isLoading).Foreground(labelFg)
		if isActive {
			midSt = midSt.Background(colorHeaderBg)
		}
		midLine := borderSt.Render("│") + midSt.Render(midText) + borderSt.Render("│")

		// Bottom border: ╰──────╯
		botLine := borderSt.Render("╰" + strings.Repeat("─", innerW) + "╯")

		btn := strings.Join([]string{topLine, midLine, botLine}, "\n")
		buttons = append(buttons, btn)
	}

	row := lipgloss.JoinHorizontal(lipgloss.Top, buttons...)
	return lipgloss.NewStyle().MaxWidth(totalWidth).MaxHeight(3).Render(row)
}

func (m *Model) renderPresetStripCompact(totalWidth int) string {
	sepStyle := lipgloss.NewStyle().Background(colorDarkBg)
	sep := sepStyle.Render(" ")

	var parts []string
	used := 1 // leading space
	for _, p := range DefaultPresets {
		isActive := m.activePreset == p.Key
		isLoading := m.presetLoading == p.Key

		keyBg := colorPurple
		lblFg := colorCyan
		if p.Group == "decade" {
			keyBg = colorAmber
			lblFg = colorAmber
		}
		if isLoading {
			keyBg = colorAmber
			lblFg = colorAmber
		} else if isActive {
			keyBg = colorPhosphor
			lblFg = colorPhosphor
		}

		keyStyle := lipgloss.NewStyle().Bold(true).Foreground(colorDarkBg).Background(keyBg)
		lblStyle := lipgloss.NewStyle().Bold(isActive).Foreground(lblFg).Background(colorHeaderBg)

		lbl := p.ShortLabel
		if totalWidth >= 90 {
			lbl = p.Label
		}
		keyTxt := p.Key
		if isActive {
			keyTxt = "●" + p.Key
		}
		btn := keyStyle.Render(keyTxt) + lblStyle.Render(lbl)
		w := lipgloss.Width(keyTxt) + lipgloss.Width(lbl)
		if used+w+1 > totalWidth {
			break
		}
		parts = append(parts, btn)
		used += w + 1
	}

	row := sep + strings.Join(parts, sep)
	if w := lipgloss.Width(row); w < totalWidth {
		row += sepStyle.Render(strings.Repeat(" ", totalWidth-w))
	}
	return lipgloss.NewStyle().MaxWidth(totalWidth).MaxHeight(1).Render(row)
}

// presetResultsMsg carries async YouTube Music search results for a preset when NAS is offline.
type presetResultsMsg struct {
	preset  Preset
	results []youtube.Result
	err     error
}

func formatPresetBreadcrumb(p Preset, count int, isLocal bool) string {
	src := "NAS"
	if !isLocal {
		src = "YT MUSIC"
	}
	return fmt.Sprintf("󰎆 PRESET [%s] %s • %d %s TRACKS", p.Key, strings.ToUpper(p.FullName), count, src)
}
