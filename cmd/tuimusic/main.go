package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"tui-music/internal/library"
	"tui-music/internal/player"
	"tui-music/internal/ui"
	"tui-music/internal/youtube"
)

func printUsage() {
	fmt.Fprint(os.Stdout, `tuimusic - Retro CRT terminal music player (YouTube Music + NAS)

Usage:
  tuimusic [flags]
  tuimusic scan [--root <dir>] [--limit <n>] [--out <file>]

Commands:
  scan        Scan a music directory for audio files and write songs.json

Flags:
  --songs string   Path to songs.json library index (default "songs.json")
  --root string    NAS/music root directory for cross-OS path resolution (default auto-detected or $TUI_MUSIC_ROOT)
  --theme string   Color theme ID (mocha, vfd, synthwave, amber, gruvbox, tokyo, dracula, latte)
  -h, --help       Show this help message

Keybindings:
  /                Search YouTube Music (ENTER to play + radio, TAB to queue)
  SPACE            Toggle Play/Pause
  n / p            Next / Previous Track
  s                Shuffle Queue
  r                Toggle YouTube Music Auto-Radio
  f                Save / Remove Track in Favorites Mixtape
  l                Toggle Synced Lyrics (LRCLIB)
  t                Open Theme Picker (live preview + saved to config)
  d / x            Remove Selected Track from Queue
  - / +            Volume Down / Up (5%)
  , / .            Seek Backward / Forward (5s)
  0-9              Genre (1-5) & Decade (6-0) Preset Stations
  m                Switch Left Pane: YT Mixtape / NAS Library Tree
  TAB              Switch focus between Left Pane and Upcoming Queue
  ENTER            Expand/collapse folder or play selected track
  q                Quit
`)
}

func runScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	root := fs.String("root", "", "Root directory to scan for audio files (default auto-detected)")
	limit := fs.Int("limit", 0, "Optional maximum number of songs to index (0 = no limit)")
	out := fs.String("out", "songs.json", "Output JSON file path")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	// Support optional positional limit argument matching `python scanner.py [limit]`
	if *limit == 0 && fs.NArg() > 0 {
		if parsed, err := strconv.Atoi(fs.Arg(0)); err == nil && parsed > 0 {
			*limit = parsed
		}
	}

	scanRoot := *root
	if scanRoot == "" {
		scanRoot = library.DetectMusicRoot()
	}
	if _, err := os.Stat(scanRoot); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: %s not found. Please ensure your NAS (e.g. smb://nasa.local/music) is mounted or pass --root <path>.\n", scanRoot)
		return 1
	}

	songs, err := library.ScanLibrary(scanRoot, *limit)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error scanning library: %v\n", err)
		return 1
	}

	// Safety guard: never wipe an existing populated songs.json when 0 audio files were found
	if len(songs) == 0 {
		if existing, loadErr := library.Load(*out); loadErr == nil && len(existing) > 0 {
			fmt.Fprintf(os.Stderr, "Error: 0 audio files found in %s; refusing to overwrite existing %s (%d songs).\n", scanRoot, *out, len(existing))
			return 1
		}
	}

	if err := library.Save(*out, songs); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", *out, err)
		return 1
	}

	fmt.Printf("Successfully indexed %d songs into %s\n", len(songs), *out)
	return 0
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "scan" {
		os.Exit(runScan(os.Args[2:]))
	}

	var songsPath string
	var musicRoot string
	var themeName string
	var showHelp bool
	flag.StringVar(&songsPath, "songs", "songs.json", "Path to songs.json library index")
	flag.StringVar(&musicRoot, "root", "", "Active NAS/music mount directory (default auto-detected or $TUI_MUSIC_ROOT)")
	flag.StringVar(&themeName, "theme", "", "Color theme ID ("+strings.Join(ui.ThemeIDs(), ", ")+")")
	flag.BoolVar(&showHelp, "help", false, "Show help")
	flag.BoolVar(&showHelp, "h", false, "Show help")
	flag.Usage = printUsage
	flag.Parse()

	if showHelp {
		printUsage()
		return
	}

	if themeName != "" {
		if _, _, ok := ui.FindTheme(themeName); !ok {
			fmt.Fprintf(os.Stderr, "Unknown theme %q. Available themes: %s\n", themeName, strings.Join(ui.ThemeIDs(), ", "))
			os.Exit(2)
		}
	}

	// Verify external binaries at startup with actionable installation instructions
	if _, err := player.CheckBinary(); err != nil {
		fmt.Fprintf(os.Stderr, "Startup check failed: %v\n", err)
		os.Exit(1)
	}
	if _, err := youtube.CheckBinary(); err != nil {
		fmt.Fprintf(os.Stderr, "Startup check failed: %v\n", err)
		os.Exit(1)
	}

	type mpvResult struct {
		client *player.Client
		err    error
	}
	mpvCh := make(chan mpvResult, 1)
	go func() {
		c, err := player.Start()
		mpvCh <- mpvResult{client: c, err: err}
	}()

	if musicRoot == "" {
		musicRoot = library.DetectMusicRoot()
	}

	var songs []library.Song
	if _, err := os.Stat(songsPath); err == nil {
		if loaded, loadErr := library.Load(songsPath); loadErr == nil {
			songs = library.ResolveSongs(loaded, musicRoot)
		}
	}
	nasMounted := library.IsNASAvailable(songs, musicRoot)

	mpvRes := <-mpvCh
	if mpvRes.err != nil {
		fmt.Fprintf(os.Stderr, "Failed to start mpv backend: %v\n", mpvRes.err)
		os.Exit(1)
	}
	mpvClient := mpvRes.client
	defer func() {
		_ = mpvClient.Close()
	}()

	// Ensure clean shutdown on SIGINT/SIGTERM
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		_ = mpvClient.Close()
	}()

	model := ui.NewModelWithNAS(mpvClient, songs, youtube.Search, nasMounted)
	if themeName != "" {
		model.SetTheme(themeName)
	}

	prog := tea.NewProgram(model)
	if _, err := prog.Run(); err != nil {
		_ = mpvClient.Close()
		fmt.Fprintf(os.Stderr, "Application error: %v\n", err)
		os.Exit(1)
	}
}
