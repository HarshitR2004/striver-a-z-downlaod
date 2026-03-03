# Striver A2Z DSA Playlist Downloader

A fast, concurrent downloader for the **Striver A2Z DSA Sheet playlist** written in Go. The playlist URL is hardcoded — just run and go.

**Playlist:** https://www.youtube.com/playlist?list=PLgUwDviBIf0oF6QL8m22w1hIDC1vJ_BHz

## Prerequisites

- **Go 1.21+** — [Install Go](https://go.dev/dl/)
- **yt-dlp** — the underlying download engine

### Install yt-dlp

```bash
# Windows
winget install yt-dlp

# macOS
brew install yt-dlp

# Linux / pip
pip install yt-dlp
```

> **Optional:** Install [FFmpeg](https://ffmpeg.org/download.html) for merging video+audio streams and format conversion.

## Build

```bash
cd "Striver Script"
go build -o playlist-downloader.exe .
```

On Linux/macOS:

```bash
go build -o playlist-downloader .
```

## Usage

```bash
./playlist-downloader [options]
```

### Examples

**Download the full playlist (default settings):**

```bash
./playlist-downloader
```

**Download with 8 parallel workers for maximum speed:**

```bash
./playlist-downloader -workers 8
```

**Download only videos 10–20:**

```bash
./playlist-downloader -start 10 -end 20
```

**Download 720p quality to a custom folder:**

```bash
./playlist-downloader -format 720 -out "my_videos"
```

**Extract audio only (MP3):**

```bash
./playlist-downloader -format audio
```

**Dry run — list all videos without downloading:**

```bash
./playlist-downloader -dry-run
```

### All Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-out` | `downloads` | Output directory |
| `-workers` | `4` | Number of concurrent downloads (1–16) |
| `-format` | `best` | Quality: `best`, `1080`, `720`, `480`, `audio` |
| `-start` | `0` | Start from this video index (1-based) |
| `-end` | `0` | Stop at this video index (1-based) |
| `-dry-run` | `false` | List videos without downloading |
| `-verbose` | `false` | Show full yt-dlp output per video |

## How It Works

1. **Playlist extraction** — Uses `yt-dlp --flat-playlist` to quickly fetch all video URLs and titles without downloading anything.
2. **Concurrent downloads** — Spawns a pool of worker goroutines (default: 4) that download videos in parallel.
3. **Per-video acceleration** — Each `yt-dlp` instance uses `--concurrent-fragments 4` to download video fragments in parallel within a single video.
4. **Auto-retry** — Failed downloads are retried up to 3 times automatically.

## Output Structure

Videos are saved with numbered prefixes to maintain playlist order:

```
downloads/
  001 - Introduction to Arrays.mp4
  002 - Binary Search Explained.mp4
  003 - Sorting Algorithms.mp4
  ...
```

## Troubleshooting

| Issue | Fix |
|-------|-----|
| `yt-dlp is not installed` | Install yt-dlp (see Prerequisites) |
| Merge errors / no audio | Install FFmpeg |
| 403 / rate limiting | Reduce `-workers` to 2 |
| Incomplete downloads | Re-run the same command — `--no-overwrites` skips completed files |
