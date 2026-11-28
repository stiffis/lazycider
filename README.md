# lazycider

Terminal UI client for Cider (Apple Music) built with Go and Bubble Tea.

[![Repository](https://img.shields.io/badge/repository-github-181717?logo=github)](https://github.com/stiffis/lazycider)
[![License: GPL v3](https://img.shields.io/badge/license-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)
[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go)](https://go.dev/)
[![Bubble Tea](https://img.shields.io/badge/Bubble%20Tea-TUI-ffb86c)](https://github.com/charmbracelet/bubbletea)
[![Lip Gloss](https://img.shields.io/badge/Lip%20Gloss-styling-8be9fd)](https://github.com/charmbracelet/lipgloss)
[![Kitty](https://img.shields.io/badge/Kitty-inline%20art-7aa2f7)](https://sw.kovidgoyal.net/kitty/)

## Screenshots

![Playlist and playback view](assets/main.png)

| Lyrics fallback | Synchronized karaoke |
| :---: | :---: |
| ![Lyrics fallback view](assets/lyrics.png) | ![Synchronized karaoke view](assets/karaoke.png) |

## Features

- Three-pane layout (left navigation, center content, right now-playing/lyrics)
- Cider-inspired playlist header and compact playback controls
- Gruvbox-aware colors inherited from the terminal's ANSI palette
- Cider integration for playback, queue, playlists, volume, shuffle, repeat, autoplay
- Search mode (`Ctrl+s`) with grouped modules (`Songs`, `Artists`, `Albums`, `Playlists`)
- Navigable artist, album and catalog-playlist pages with artwork and playable songs
- Collapsible modules in search results (`h`/`l` or `Enter` on module headers)
- Lyrics view with provider fallback chain:
  1. Cider local API
  2. LRCLIB
  3. lyrics.ovh
- Karaoke-style line following when synchronized lyrics are available
- Cover and playlist artwork in Kitty, with a full-color block fallback in other terminals
- Local state persistence in `~/.config/lazycider/state.json`

## Requirements

- Go 1.25+
- Running Cider client with RPC enabled (compatibility target: paid Cider 3.1.8)
- Terminal of at least 60 columns × 12 rows

Kitty 0.28+ provides native inline artwork. Other terminals use a color-cell rendering automatically; set `LAZYCIDER_ARTWORK=blocks` to force that fallback.

## Configuration

Environment variables:

- `CIDER_API_BASE` (default: `http://localhost:10767`)
- `CIDER_API_TOKEN` (required if Cider RPC auth is enabled; sent as `apptoken`)
- `CIDER_API_TOKEN_HEADER` (default: `apptoken`; set to `apitoken` only if your installation explicitly requires that older header)
- `CIDER_STOREFRONT` (default: `us`, used for catalog search)

## Cider compatibility

The RPC contract was checked against the installed Linux build of **Cider 3.1.8** and the [official client RPC documentation](https://github.com/ciderapp/docs/blob/main/docs/1.client/rpc.md). This targets the purchased client; it does not claim compatibility with every Cider release or the discontinued 1.x API.

Generate an application token in Cider's external application access settings and provide it through `CIDER_API_TOKEN`. Authentication uses `apptoken`, and volume writes use a JSON number between 0 and 1. Unit tests simulate these contracts. Opt-in live checks exercise a running instance; authentication settings and API behavior can still vary by release.

`n` / `p`, shuffle, repeat and autoplay use Cider's playback queue. Browsing search results or another playlist does not replace that queue. Enter plays the selected song; it does not enqueue every row of the visible list.

## Build and Run

```bash
go mod tidy
go build ./...
go run ./cmd/lazycider
```

## Keybindings

### Global

- `Ctrl+c`: save state and quit from any input mode
- `:`: command mode (`:q` saves state and quits)

### Focus

- `Ctrl+h` / `Ctrl+k`: move focus left
- `Ctrl+l` / `Ctrl+j`: move focus right

When search is active, focus order is:

`left -> center results -> center detail -> right`

### Navigation

- `j` / `k` (or arrows): move selection/scroll in focused panel
- `gg`: jump to top
- `G`: jump to bottom

### Playback

- `Enter` or `l` on `PLAY`: play the complete open playlist
- `Enter` on a song row: play selected track
- `Space`: play/pause
- `n` / `p`: next/previous
- `+` / `-`: volume up/down
- `s`: toggle shuffle
- `e`: toggle repeat
- `a`: toggle autoplay

### Right Panel

- `y`: toggle queue/lyrics subpanel
- `j` / `k`: scroll lyrics manually
- `f`: resume automatic lyric following
- `r`: refresh playback, artwork, queue and playlists (also lyrics when visible)

### Search

- `Ctrl+s`: open search input (top-left bar)
- `Enter` in search mode: execute query
- `Esc` in search mode: cancel
- `h` / `l` in center results: collapse/expand result modules
- `Enter` or `l` on an artist, album or playlist result: open its artwork, metadata and songs
- `j` / `k` and `Enter` inside that page: select and play a song
- `h` or `Esc`: return to the search results at the previous selection

## Security Notes

- State is loaded before network requests start, and saved with atomic replacement and restrictive permissions (`0700` directory, `0600` file). Unreadable or unsupported state is preserved rather than overwritten.
- Authenticated API redirects are restricted to the original origin; API response bodies are limited to 8 MiB.
- Text from Cider, lyrics providers and saved state is stripped of control, format and private-use characters before it is shown; tests feed hostile strings through every view.
- Artwork downloads are restricted to `http/https`, limited to 20 MiB and 25 million pixels, and cached privately in the OS user cache directory (`~/.cache/lazycider/artwork` on Linux).

## Project Structure

```text
cmd/lazycider/        # entrypoint
internal/cider/       # Cider API client (playback, library, lyrics, search)
internal/tui/         # Bubble Tea model/update/view logic
internal/artwork/     # cover cache/downloader
internal/term/kitty/  # kitty image rendering helpers
internal/music/       # shared domain types
```

## Development

```bash
gofmt -w cmd internal
go test -race ./...
go vet ./...
go build ./...
```

Tests cover authentication, redirects, pagination, volume, lyrics, concurrent cache/state writes, stale responses, queue navigation, terminal bounds and exit behavior. GitHub Actions runs them on Go 1.25 and the current stable Go release. Tests use temporary directories and mocked HTTP; they do not require a running Cider instance or modify your music library.

To repeat the live read checks with Cider open:

```bash
LAZYCIDER_LIVE_TEST=1 go test ./internal/cider -run TestLiveReadAPI -v -count=1
```

To also exercise playback and volume, set `LAZYCIDER_LIVE_CONTROLS=1` and run `TestLiveReversibleControls`. This may briefly play a library track when Cider is stopped with an empty queue; cleanup restores the volume and stops/clears only the queue created by the test. These checks are excluded from normal test runs.

The Cider 3.x RPC bridge uses shared response channels. Requests from one lazycider client are serialized, writes get a short settling period, and GET responses with impossible types are retried. Playback writes are never automatically retried.

## License

This project is licensed under GNU GPL v3.0 (`GPL-3.0`).
See `LICENSE` for details.
