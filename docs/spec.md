# Brabble Specification (macOS and Linux, Go)

## Purpose
Always-on local voice daemon that listens via microphone, detects a wake word, transcribes speech, and triggers a configurable shell hook (user-defined). Optimized for offline use with a strong machine; runs as a controllable daemon with CLI surface.

## Scope
- **Targets**: macOS (Apple Silicon/Intel). Linux with systemd user service support.
- **ASR**: whisper.cpp via Go bindings using quantized medium/large models (required).
- **VAD**: WebRTC VAD (current default); Silero VAD via onnxruntime remains optional future work.
- **Wake word**: Configurable, default “clawd” with alias “claude”.
- **Hook**: Local shell command with prefix, env vars, cooldown, and payload on argv.
- **Control**: Start/stop/restart/status/tail-log/mic list|set/test-hook via CLI; status over UNIX socket.

## Architecture
1. **Daemon process** (`brabble serve` launched by `start`):
   - Writes PID file and owns a UNIX domain socket for control.
   - Captures audio from selected mic via PortAudio → WebRTC VAD segments speech (partial flush every `partial_flush_ms` for live feedback; partial segments are not sent to the hook).
   - Wake-word gate (string match) before dispatch.
   - ASR (whisper.cpp) transcribes segments; finished segments sent to hook runner and transcript log.
2. **CLI client**:
   - Subcommands send JSON requests over the UNIX socket or manage lifecycle (start/stop).
3. **State & logs** (macOS defaults):
   - State dir: `~/Library/Application Support/brabble/`
   - PID: `.../brabble.pid`
   - Socket: `.../brabble.sock`
   - Main log (rotating): `.../brabble.log`
   - Transcript log: `.../transcripts.log`

## Commands and configuration

See the [command reference and TOML example](../README.md#cli-surface). Use `serve` for foreground operation. On Linux the default state directory is `~/.local/state/brabble/`. Set `ui.status_tail` to control the number of transcripts returned by `status` (default 10).

Rules:
- Wake word must be present (case-insensitive); it is stripped before hook text.
- `min_chars` gate prevents firing on very short utterances.
- `silence_ms` ends a segment when no speech is detected for that long.
- `cooldown_sec` prevents rapid successive hook invocations.
- `partial_flush_ms` emits interim transcripts; marked `Partial=true` and skipped by the hook.
- `prefix` supports `${hostname}` substitution.

## Hook Execution
- Command: `hook.command` with `hook.args` plus final payload argument = `prefix + text`.
- Env vars: inherited plus `BRABBLE_TEXT`, `BRABBLE_PREFIX`.
- Runs asynchronously; stdout/stderr are logged.
- Cooldown enforced globally.

## Status & Logging
- Status reply: running flag, uptime seconds, last `status_tail` transcripts (text + timestamp).
- Logging: stdlib slog + rotating file (20 MB, 3 backups, 30 days); also to stdout when `logging.stdout` is true.
- Transcript log: tab-separated RFC3339 timestamp and text for history.

## Daemon Lifecycle
- `start` checks for a live PID before spawning and waits for the child’s own PID in the file. The daemon removes the file on clean exit.
- SIGTERM/SIGINT trigger graceful shutdown: stop audio and hook workers and close the socket.
- Control socket is removed on startup and shutdown to avoid stale sockets.
- Doctor command checks config/model/hook binary presence and PortAudio availability.
- launchd helper writes a user plist for autostart on macOS.
- launchd supports custom env via `brabble service install --env KEY=VAL`; helper prints kickstart/bootout commands.
- CI: GitHub Actions runs formatting, lint, and tests on Linux with PortAudio + whisper.cpp installed; the release workflow builds Apple Silicon (`arm64`) artifacts. Intel remains a supported source build.
- Setup command fetches default whisper model if missing.
- Models command supports listing known models, downloading into state dir, and setting `asr.model_path`.
- Optional `/metrics` endpoint (Prometheus text) gated by config.
- Health op exposed on the control socket; env overrides `BRABBLE_WAKE_ENABLED`, `BRABBLE_METRICS_ADDR`.
- Logging config (level/format) with env overrides `BRABBLE_LOG_LEVEL`, `BRABBLE_LOG_FORMAT`.
- Hook PII redaction toggle; transcript logging toggle.
