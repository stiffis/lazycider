# lazycider

A terminal music client built with Go and Bubble Tea. Use Cider for Apple Music, MPD for a local library, or MPRIS to control a Linux desktop player.

## Install

Requires Go 1.25 or newer and a terminal of at least 60 columns × 12 rows.

```sh
go install github.com/stiffis/lazycider/cmd/lazycider@latest
```

From a checkout, run `./install.sh`. It installs to `~/.local/bin` by default. Set `INSTALL_DIR` to select a different destination. For an existing system-wide install, `sudo chown root:root /usr/local/bin/lazycider` restores root ownership.

## Connect a player

### Cider

Enable the RPC API in Cider and generate an application token if authentication is required. Start `lazycider` with the token in `CIDER_API_TOKEN` or place the token in a private file and set `CIDER_API_TOKEN_FILE` to its absolute path. The default API address is `http://localhost:10767`. Use `CIDER_API_BASE` for a different address and `CIDER_API_TOKEN_HEADER=apitoken` if your server requires that header. Storefront discovery defaults to `auto`. Set `CIDER_STOREFRONT` to a two-letter code to override it. [Cider RPC API](https://github.com/ciderapp/docs/blob/main/docs/1.client/rpc.md)

### MPD

Point MPD at your local music directory and update its database. Start lazycider with MPD selected:

```sh
LAZYCIDER_BACKEND=mpd MPD_HOST=/path/to/mpd/socket lazycider
```

You can also use a loopback `host:port` or leave `MPD_HOST` unset for socket discovery. Set the MPD music directory in Settings to read `.lrc` sidecars alongside tracks. MPD owns the library and queue. Lazycider sends playback commands over the MPD protocol. [MPD protocol documentation](https://mpd.readthedocs.io/en/stable/protocol.html)

### MPRIS

Open an MPRIS-compatible player such as VLC and start a track. Launch lazycider in the same desktop session.

```sh
LAZYCIDER_BACKEND=mpris go run ./cmd/lazycider
```

From an installation, replace `go run ./cmd/lazycider` with `lazycider`. If several players are running, lazycider selects the first bus name in alphabetical order. To select a particular player, set `backend.mpris.player` in Settings or config.json to its name, for example `vlc` or `org.mpris.MediaPlayer2.vlc`. Press `Space` to pause or resume and `>` to skip. Volume, seeking and playback modes depend on the capabilities the player exposes. [MPRIS Player specification](https://specifications.freedesktop.org/mpris/latest/Player_Interface.html)

## Use the interface

| Key | Action |
| --- | --- |
| `j` / `k`, `gg` / `G` | Move or jump within the focused pane |
| `Ctrl+w h/j/k/l` | Focus a neighboring pane |
| `Enter` | Open the selection or play a track |
| `Space`, `>` / `<` | Play/pause, next/previous |
| `g/` | Search the catalog or library |
| `/` / `?`, `n` / `N` | Search within a pane and move between matches |
| `gl` / `gq` | Lyrics or Up Next |
| `Ctrl+o` / `Ctrl+i` | Back or forward in page history |
| `gs` or `:settings` | Open Settings |
| `g?` or `F1` | Show available shortcuts |
| `Ctrl+c` | Save and quit |

The interface adapts its panels to terminal width and backend capabilities. Kitty graphics can display inline artwork. Other terminals can use colored blocks. See the [generated keyboard reference](docs/keybindings.md) for pane-specific shortcuts.

## Settings and privacy

Settings can change the `system`, `dark`, or `light` theme, palette, English or Spanish language, artwork mode, polling profile, layout, and lyrics providers. Environment variables override saved settings, which override defaults. Common overrides are `LAZYCIDER_THEME`, `LAZYCIDER_THEME_FAMILY`, `LAZYCIDER_LANG`, `LAZYCIDER_ARTWORK`, and `LAZYCIDER_POLLING`. Settings displays the source of each effective value. Configuration and session state live under `$XDG_CONFIG_HOME/lazycider`, normally `~/.config/lazycider`.

Cider can supply lyrics through its own API. When enabled, LRCLIB receives title, artist, album, and duration when available. lyrics.ovh receives artist and title. Disable either fallback in Settings. Remote lyrics default to off with MPD and MPRIS. Provider requests carry neither Cider credentials nor Apple Music item IDs.

Authenticated Cider requests are bound to the configured origin. Artwork requests carry no Cider token. Downloads are limited to 20 MiB and PNG or JPEG images up to 2048 × 2048 pixels, with a lower pixel limit for 16-bit color. Each remote artwork host gets a budget of 32 requests that refills at four requests per second. Every redirect hop spends a request from its destination host. Lazycider tracks at most 64 hosts at once. A new host is refused until a tracked host refills its full budget, which takes at most 8 seconds idle. MPD embedded pictures and the local Cider endpoint are exempt. The disk cache stores downscaled thumbnails. Artwork loaded from `file://` stays in memory. State and settings use owner-only directories and atomic writes.

## Development

```sh
go vet ./...
go test -race ./...
go build ./...
```

`cmd/lazycider` assembles the app. `internal/backend` defines capability interfaces for Cider, MPD and MPRIS. `internal/svc` runs requests, playback polling, and persistence. `internal/tui/app` routes input and composes views from `internal/tui/comp`. Theme, layout, text fitting, and the key resolver live under `internal/ui`.

Normal tests use isolated configuration and simulated backends. Run the optional Cider read check against an open instance with `LAZYCIDER_LIVE_TEST=1 go test ./internal/backend/cider -run TestLiveReadAPI -v -count=1`. The playback and volume checks also require `LAZYCIDER_LIVE_CONTROLS=1`. To measure position granularity for is-playing inference, start playback in Cider and run `LAZYCIDER_LIVE_TEST=1 go test ./internal/backend/cider -run TestLiveStatusGranularity -v -count=1`. This check only reads. On 2026-12-11, Cider reported the position in steps of about one second. Playback and a pause one poll later strayed by the same amount, so inference stays off.

Run the MPRIS integration test using an isolated D-Bus session and a fixture player.

```sh
dbus-run-session -- env LAZYCIDER_TEST_PRIVATE_BUS=1 go test -race ./internal/backend/mpris -run '^TestPrivateSession$' -count=1
```

The [security audit](docs/security-audit.md) tracks all findings against the original review. The [render benchmarks](docs/render-performance.md) record the key-navigation and karaoke measurements.

## License

GNU GPL v3.0. See [LICENSE](LICENSE).
