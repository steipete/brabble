# Brabble

Brabble listens for a wake word on macOS and Linux, transcribes speech locally with whisper.cpp, and runs a command you configure. Audio stays on the machine. The command receives the transcript and controls what happens to it.

## Linux / Omarchy

Install Go, CMake, a C++ compiler, pkg-config and PortAudio. Build the commit in
`WHISPER_CPP_REF` with `-DBUILD_SHARED_LIBS=ON -DGGML_METAL=OFF`, install it under
`~/.local/opt/whisper`, then run `make test build`. The Makefile discovers this
prefix and embeds the library search path on Linux as well as macOS.

`brabble service install` writes `~/.config/systemd/user/brabble.service` (or under
`XDG_CONFIG_HOME`) and prints the commands to reload and enable it. Installation
does not start microphone capture. Use `journalctl --user -u brabble.service` for
service output. Select/download a model before starting the service.

## Quick start
- Requirements: Go 1.27.0+ (Go 1.27.5 is the preferred build toolchain), `brew install cmake portaudio pkg-config`, whisper.cpp headers/libs, and a whisper.cpp model.
- Build with `make build` after installing the [native dependencies](#development--testing). Run `bin/brabble setup` to download the default model and create the config.
- Set `hook.command` in the config or add a `[[hooks]]` entry. Check your settings with `bin/brabble doctor`, then run `bin/brabble start`.
- Foreground run: `bin/brabble serve` (mic + PortAudio required).

## CLI surface
- `start | stop | restart` — daemon lifecycle (PID + UNIX socket).
- `status [--json]` — uptime + last transcripts; `tail-log` shows recent logs.
- `mic list|set [--index N]` — enumerate or select microphone (aliases: `mics`, `microphone`).
- `models list|download|set` — manage whisper.cpp models under `~/Library/Application Support/brabble/models`.
- `setup` — download default model and update config; `doctor` — check deps/model/hook/portaudio.
- `test-hook "text"` — invoke hook manually; `health` — ping daemon; `service install|uninstall|status` — manage a launchd or systemd user service.
- `transcribe <wav>` — run whisper on a WAV file; add `--hook` to send it through your configured hook (respects wake/min_chars unless `--no-wake`).
- Hidden internal: `serve` runs the foreground daemon (used by `start`, launchd, and systemd). Runtime flags on `start` preserve the inherited environment, including `HOME` and `PATH`.
- `--metrics-addr` enables Prometheus text endpoint; `--no-wake` bypasses wake word.

Use `brabble <command> --help` for that command's arguments and flags. Omit `--config` to use the default file. Explicit config paths, model selections, microphone names and metrics addresses must have a value. Use `--no-wake=false` to keep the configured wake behavior.

## PNPM helpers (all build Go, no JS runtime)
- `pnpm brabble` — build then start daemon (default); extra args pass through, e.g. `pnpm brabble --help`, `pnpm brabble status`.
- `pnpm start|stop|restart` — lifecycle wrappers.
- `pnpm build` — build to `bin/brabble`; `pnpm lint` — `golangci-lint run`; `pnpm format` — `gofmt -w .`; `pnpm test` — `go test ./...`.
- Lint deps: `brew install golangci-lint`; CI runs gofmt+golangci-lint+tests (see `.github/workflows/ci.yml`).

## File-based testing
- Transcribe without the daemon: `pnpm brabble transcribe samples/clip.wav`
- Send through your hook (wake+min_chars enforced): `pnpm brabble transcribe samples/clip.wav --hook`
- Ignore wake gating for a file: `pnpm brabble transcribe samples/clip.wav --hook --no-wake`
- Input: integer PCM WAV (8/16/24/32-bit) or 32-bit IEEE float WAV; we downmix to mono and resample to 16 kHz internally.

## Config (auto-created at `~/.config/brabble/config.toml`)
```toml
[audio]
device_name = ""
device_index = -1
sample_rate = 16000
channels = 1
frame_ms = 20          # 10/20/30 only

[vad]
enabled = true
silence_ms = 1000      # end-of-speech detector
aggressiveness = 2
energy_threshold = -35.0  # dBFS gate; raise (e.g., -30) to suppress low-noise hallucinations
min_speech_ms = 300
max_segment_ms = 10000
partial_flush_ms = 4000  # emit partial segments (not sent to hook)

[asr]
# setup writes the absolute model_path here
language = "auto"
compute_type = "q5_1"
device = "auto"       # auto/metal/cpu

[wake]
enabled = true
word = "clawd"
aliases = ["claude"]
sensitivity = 0.6

[hook]
command = ""                       # set to your executable path
args = []                          # e.g., ["heartbeat", "--message"]
prefix = "Voice brabble from ${hostname}: "
cooldown_sec = 1
min_chars = 24
max_latency_ms = 5000
queue_size = 16
timeout_sec = 30
redact_pii = false
env = {}

[logging]
level = "info"   # debug|info|warn|error
format = "text"  # text|json
stdout = false   # also log to stdout (defaults to file-only)

[daemon]
stop_timeout_sec = 5     # wait for PID to clear on restart

[metrics]
enabled = false
addr = "127.0.0.1:9317"

[transcripts]
enabled = true
```
State, logs and models live under `~/Library/Application Support/brabble/` on macOS and `~/.local/state/brabble/` on Linux. A fresh config follows the system input device. An explicit `device_index`, including 0, takes precedence over the name.

## Models
- Registry: `ggml-small-q5_1.bin`, `ggml-medium-q5_1.bin`, `ggml-large-v3-q5_0.bin`, `ggml-large-v3-turbo-q8_0.bin` (default), and `ggml-large-v3-turbo.bin`.
- `brabble models download <name>` fetches to the models dir; `brabble models set <name|path>` updates config.
- `brabble setup` fetches the default model and writes `asr.model_path`; reruns `doctor` afterward.

## Audio & wake
- PortAudio capture → WebRTC VAD → partial segments every `partial_flush_ms` (suppressed from hook) → final segment; retries device open on failure.
- Wake word (case-insensitive) is stripped before dispatch; disable with `--no-wake` or `BRABBLE_WAKE_ENABLED=0`. If wake word is “clawd”, “Claude” is also accepted.
- Partial transcripts are logged with `Partial=true` and skipped by the hook. Full segments respect `hook.min_chars` and cooldown.

## Hook
- Set `hook.command` to an executable and `hook.args` to its argument list. Brabble appends the prefixed text as a single argument. There is no default command.
- For multiple commands, use an array of tables. If the generated file contains `hooks = []`, remove that line before adding entries. The first matching entry wins, with the first entry as fallback. The global wake check runs first.

```toml
[[hooks]]
wake = ["clawd", "claude"]
command = "/bin/echo"
prefix = "Voice brabble from ${hostname}: "
min_chars = 16
cooldown_sec = 1
timeout_sec = 5
```

- Extra env: `BRABBLE_TEXT`, `BRABBLE_PREFIX` plus any `hook.env`; redaction toggle masks obvious emails/phones.
- Each queued utterance keeps its selected hook.
- The queue, timeout and cooldown limit invocations. `test-hook` executes the command with your sample text.

## Service (launchd)
- `brabble service install --env KEY=VAL` writes `~/Library/LaunchAgents/com.brabble.agent.plist` and prints:
  - `launchctl load -w <plist>`
  - `launchctl kickstart gui/$(id -u)/com.brabble.agent`
  - `launchctl bootout gui/$(id -u)/com.brabble.agent`
- `service status` reports whether the plist exists; `service uninstall` removes the plist file.

## Env overrides
Overrides apply on the first run too. Editing the model or microphone through the CLI keeps these overrides out of the saved config.

`BRABBLE_WAKE_ENABLED`, `BRABBLE_METRICS_ADDR`, `BRABBLE_LOG_LEVEL`, `BRABBLE_LOG_FORMAT`, `BRABBLE_TRANSCRIPTS_ENABLED`, `BRABBLE_REDACT_PII` (1/0).

## Development / testing
- Go style: gofmt tabs (default). `golangci-lint` config lives at `.golangci.yml`.
- Tests: `go test ./...` plus config/env/hook coverage.
- Build: build whisper.cpp once. On macOS the Makefile auto-detects a user-local install at `~/.local/opt/whisper`; this avoids relying on Homebrew's `whisper-cpp` formula, which may not ship the `ggml.h` header required by the Go binding. It embeds the runtime library path in builds and test binaries so signed Go toolchains can load whisper.cpp without `DYLD_LIBRARY_PATH`.
  ```sh
  WHISPER_CPP_REF="$(tr -d '\n' < WHISPER_CPP_REF)"
  WHISPER_CPP_SRC="$(mktemp -d)"
  git -C "$WHISPER_CPP_SRC" init
  git -C "$WHISPER_CPP_SRC" remote add origin https://github.com/ggml-org/whisper.cpp.git
  git -C "$WHISPER_CPP_SRC" fetch --depth 1 origin "$WHISPER_CPP_REF"
  git -C "$WHISPER_CPP_SRC" checkout --detach FETCH_HEAD
  cmake -S "$WHISPER_CPP_SRC" -B "$WHISPER_CPP_SRC/build" \
    -DGGML_METAL=ON -DGGML_BLAS=ON -DBUILD_SHARED_LIBS=ON \
    -DWHISPER_BUILD_EXAMPLES=OFF -DWHISPER_BUILD_TESTS=OFF
  cmake --build "$WHISPER_CPP_SRC/build" --parallel
  cmake --install "$WHISPER_CPP_SRC/build" --prefix "$HOME/.local/opt/whisper"
  make test build
  ```
- Models: defaults to `ggml-large-v3-turbo-q8_0.bin`; best quality `ggml-large-v3-turbo.bin`; lighter option `ggml-medium-q5_1.bin`. Use `brabble models download <name>` then `brabble models set <name>`.
- CI: GitHub Actions (`.github/workflows/ci.yml`) runs gofmt check, golangci-lint, and go test.

## Release archives
- macOS archives for release 0.1.2 and later require macOS 14 or newer and ship a Developer ID signed, notarized executable.
- Release CI uses the `xcode-27` Apple Silicon runner with an explicit macOS 14 deployment target. Pull requests and main-branch pushes build unsigned snapshot archives and verify their deployment targets. To verify merged main manually, dispatch `release.yml` with `dry_run: true` and the current release tag; dry runs build the selected branch without publishing or checking out the tag.
- Apple Silicon (`arm64`) release archives include the binding-matched whisper.cpp runtime libraries under `lib/`; keep that directory beside the `brabble` binary. Intel Macs currently build from source using the requirements above.
- Install the remaining system runtime dependency with `brew install portaudio`.
