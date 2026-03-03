package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	playlistURL    = "https://www.youtube.com/playlist?list=PLgUwDviBIf0oF6QL8m22w1hIDC1vJ_BHz"
	defaultWorkers = 4
	defaultOutput  = "downloads"
	defaultFormat  = "best"
)

type Config struct {
	OutputDir  string
	Workers    int
	Format     string
	StartIndex int
	EndIndex   int
	DryRun     bool
	Verbose    bool
}

type VideoInfo struct {
	Index int
	URL   string
	Title string
}

func main() {
	cfg := parseFlags()

	if err := checkDependencies(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		fmt.Fprintln(os.Stderr, "\nInstall yt-dlp:")
		if runtime.GOOS == "windows" {
			fmt.Fprintln(os.Stderr, "  winget install yt-dlp")
			fmt.Fprintln(os.Stderr, "  # or: pip install yt-dlp")
		} else {
			fmt.Fprintln(os.Stderr, "  pip install yt-dlp")
			fmt.Fprintln(os.Stderr, "  # or: brew install yt-dlp (macOS)")
		}
		os.Exit(1)
	}

	if err := os.MkdirAll(cfg.OutputDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output directory: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("=== Striver A2Z DSA Playlist Downloader ===")
	fmt.Printf("Playlist : %s\n", playlistURL)
	fmt.Printf("Output   : %s\n", cfg.OutputDir)
	fmt.Printf("Workers  : %d\n", cfg.Workers)
	fmt.Printf("Format   : %s\n", cfg.Format)
	fmt.Println()

	// Fetch video list from the playlist
	fmt.Println("[1/2] Fetching playlist info...")
	videos, err := fetchPlaylistVideos(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching playlist: %v\n", err)
		os.Exit(1)
	}

	if len(videos) == 0 {
		fmt.Println("No videos found in the playlist.")
		os.Exit(0)
	}

	fmt.Printf("Found %d videos.\n\n", len(videos))

	if cfg.DryRun {
		fmt.Println("Dry run — videos that would be downloaded:")
		for _, v := range videos {
			fmt.Printf("  [%3d] %s\n", v.Index, v.Title)
		}
		return
	}

	// Download concurrently
	fmt.Printf("[2/2] Downloading with %d workers...\n\n", cfg.Workers)
	downloadAll(cfg, videos)
}

func parseFlags() Config {
	var cfg Config
	flag.StringVar(&cfg.OutputDir, "out", defaultOutput, "Output directory")
	flag.IntVar(&cfg.Workers, "workers", defaultWorkers, "Number of concurrent downloads")
	flag.StringVar(&cfg.Format, "format", defaultFormat, "Video format (best, 720, 480, audio)")
	flag.IntVar(&cfg.StartIndex, "start", 0, "Start index (1-based, 0 = from beginning)")
	flag.IntVar(&cfg.EndIndex, "end", 0, "End index (1-based, 0 = to end)")
	flag.BoolVar(&cfg.DryRun, "dry-run", false, "List videos without downloading")
	flag.BoolVar(&cfg.Verbose, "verbose", false, "Show detailed yt-dlp output")
	flag.Parse()

	if cfg.Workers < 1 {
		cfg.Workers = 1
	}
	if cfg.Workers > 16 {
		cfg.Workers = 16
	}

	return cfg
}

func checkDependencies() error {
	_, err := exec.LookPath("yt-dlp")
	if err != nil {
		return fmt.Errorf("yt-dlp is not installed or not in PATH")
	}
	return nil
}

func fetchPlaylistVideos(cfg Config) ([]VideoInfo, error) {
	// Use yt-dlp to extract video URLs and titles from the playlist
	args := []string{
		"--flat-playlist",
		"--print", "%(playlist_index)s|||%(title)s|||%(url)s",
		"--no-warnings",
		playlistURL,
	}

	cmd := exec.Command("yt-dlp", args...)
	cmd.Stderr = os.Stderr

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("yt-dlp failed: %w", err)
	}

	var videos []VideoInfo
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	idx := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|||", 3)
		idx++

		title := fmt.Sprintf("Video %d", idx)
		url := ""

		if len(parts) >= 3 {
			title = parts[1]
			url = parts[2]
		} else if len(parts) == 2 {
			title = parts[0]
			url = parts[1]
		} else {
			url = line
		}

		// Build full URL if only ID is returned
		if !strings.HasPrefix(url, "http") {
			url = "https://www.youtube.com/watch?v=" + url
		}

		v := VideoInfo{
			Index: idx,
			URL:   url,
			Title: title,
		}

		// Apply start/end filters
		if cfg.StartIndex > 0 && idx < cfg.StartIndex {
			continue
		}
		if cfg.EndIndex > 0 && idx > cfg.EndIndex {
			continue
		}

		videos = append(videos, v)
	}

	return videos, nil
}

func formatSelector(format string) []string {
	switch strings.ToLower(format) {
	case "audio", "mp3":
		return []string{"-x", "--audio-format", "mp3"}
	case "720", "720p":
		return []string{"-f", "bestvideo[height<=720]+bestaudio/best[height<=720]", "--merge-output-format", "mp4"}
	case "480", "480p":
		return []string{"-f", "bestvideo[height<=480]+bestaudio/best[height<=480]", "--merge-output-format", "mp4"}
	case "1080", "1080p":
		return []string{"-f", "bestvideo[height<=1080]+bestaudio/best[height<=1080]", "--merge-output-format", "mp4"}
	case "best":
		return []string{"-f", "bestvideo+bestaudio/best", "--merge-output-format", "mp4"}
	default:
		return []string{"-f", format}
	}
}

func sanitizeFilename(name string) string {
	// Remove or replace characters that are invalid in file names
	re := regexp.MustCompile(`[<>:"/\\|?*]`)
	name = re.ReplaceAllString(name, "_")
	if len(name) > 200 {
		name = name[:200]
	}
	return strings.TrimSpace(name)
}

func downloadAll(cfg Config, videos []VideoInfo) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, cfg.Workers)

	var completed int64
	total := int64(len(videos))
	var failed int64
	startTime := time.Now()

	for _, video := range videos {
		wg.Add(1)
		sem <- struct{}{} // Acquire semaphore slot

		go func(v VideoInfo) {
			defer wg.Done()
			defer func() { <-sem }() // Release slot

			err := downloadVideo(cfg, v)
			done := atomic.AddInt64(&completed, 1)

			if err != nil {
				atomic.AddInt64(&failed, 1)
				fmt.Printf("  FAIL [%3d/%d] %s — %v\n", done, total, v.Title, err)
			} else {
				elapsed := time.Since(startTime).Round(time.Second)
				fmt.Printf("  DONE [%3d/%d] %s  (%s elapsed)\n", done, total, v.Title, elapsed)
			}
		}(video)
	}

	wg.Wait()

	elapsed := time.Since(startTime).Round(time.Second)
	fmt.Println()
	fmt.Println("=== Complete ===")
	fmt.Printf("Downloaded : %d / %d\n", total-atomic.LoadInt64(&failed), total)
	if f := atomic.LoadInt64(&failed); f > 0 {
		fmt.Printf("Failed     : %d\n", f)
	}
	fmt.Printf("Time       : %s\n", elapsed)
	fmt.Printf("Output     : %s\n", cfg.OutputDir)
}

func downloadVideo(cfg Config, v VideoInfo) error {
	filename := fmt.Sprintf("%03d - %s", v.Index, sanitizeFilename(v.Title))
	outputTemplate := filepath.Join(cfg.OutputDir, filename+".%(ext)s")

	args := []string{
		"--no-playlist",
		"-o", outputTemplate,
		"--no-overwrites",
		"--retries", "3",
		"--fragment-retries", "3",
		"--concurrent-fragments", "4",
	}

	args = append(args, formatSelector(cfg.Format)...)
	args = append(args, v.URL)

	cmd := exec.Command("yt-dlp", args...)

	if cfg.Verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	} else {
		// Suppress output for clean progress display
		cmd.Stdout = nil
		cmd.Stderr = nil
	}

	return cmd.Run()
}
