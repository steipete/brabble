# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.8] - 2026-12-22

**Highlights:** Blank inputs can no longer overwrite saved microphone or model settings. `--no-wake=false` now keeps wake detection enabled as configured.

### Fixed
- Reject blank config paths, microphone and model selections, WAV paths, metrics addresses and service environment entries before changing files.
- Show command-specific help, respect `--no-wake=false` on start and serve, and return all 50 lines from newline-terminated logs.

### Changed
- Use GoReleaser 2.20.7 for release archives and snapshots.

## [0.1.7] - 2026-12-21

**Highlights:** Brabble now uses the system microphone on first launch, keeps queued speech with the right hook, decodes 32-bit float WAV files correctly, and includes the Go 1.27.5 security fixes.

### Fixed
- Follow the system input device by default while preserving explicit microphone indices, including zero.
- Keep each queued utterance bound to its selected hook instead of a later selection. Thanks @SebTardif.
- Decode 32-bit IEEE float WAV samples before downmixing and resampling. Thanks @SebTardif.
- Apply environment overrides on first launch and keep them out of microphone and model configuration edits.
- Wait for the new daemon’s PID before reporting startup success when an old PID file remains.
- Measure silence from daemon start until the first transcript, instead of from 1970. Thanks @SebTardif.

### Changed
- Update the matching whisper.cpp runtime and Go bindings and remove an unused shell parsing dependency.
- Update PortAudio bindings to keep callback handles out of Go pointer conversion and use Go 1.27.5 for builds while retaining the Go 1.27.0 minimum.

## [0.1.6] - 2026-11-15

**Highlights:** Correct WAV transcription across PCM bit depths, honor wake aliases, report failed daemon startup, and fix GO-2026-6859 in release binaries.

### Fixed
- Normalize 8-, 16-, 24-, and 32-bit PCM WAV samples at their source bit depth. Thanks @SebTardif.
- Honor configured wake aliases in file transcription hooks. Thanks @SebTardif.
- `start` returns an error when the daemon exits or never writes its pid file. If that child is still running, the error says to stop its pid before retrying. Thanks @SebTardif.
- Build with Go 1.27.4 to address GO-2026-6859 while retaining the Go 1.27.0 source minimum.

## [0.1.5] - 2026-10-23

**Highlights:** Preserve the startup environment and keep installed services in the foreground.

### Fixed
- `start` keeps the parent environment when `--no-wake` or `--metrics-addr` is set. Thanks @SebTardif.
- Installed service units run `serve` instead of `start --foreground`. Thanks @SebTardif.

## [0.1.4] - 2026-10-20

**Highlights:** Fix certificate validation vulnerability GO-2026-6809 in release binaries.

### Fixed
- Build with Go 1.27.3 to fix certificate validation vulnerability GO-2026-6809.

### Changed
- Build macOS release archives on Xcode 27 runners while preserving the macOS 14 minimum; verify release builds on pull requests and support non-publishing dry runs.
- Use the patched Go 1.27.2 build toolchain while retaining the Go 1.27.0 source minimum.

## [0.1.3] - 2026-09-13

**Highlights:** Release binaries launch cleanly from a quarantined download, and source builds keep a valid signature layout.

### Fixed
- Release binaries: bundled whisper.cpp libraries are signed and notarized so quarantined launches no longer hang.
- Source builds with signed Go toolchains keep a valid code-signature layout by placing the runtime search path in the linker flags.

## [0.1.2] - 2026-09-13

**Highlights:** Protect private voice data, restore reproducible macOS builds, and manage Linux systemd user services.

### Added
- Add systemd user-service management and Linux whisper.cpp runtime linkage. (#11, #12)

### Fixed
- Sign and notarize macOS release executables so quarantined downloads can run; set the release minimum to macOS 14.
- Protect local voice data with private transcript, control-socket, and launchd-plist permissions; omit hook environment values from logs.
- Restore documented single-hook configs and `test-hook` routing through the per-wake dispatcher; validate every configured hook in `doctor`.
- Bound metrics request headers to prevent slow-client resource exhaustion.
- Restore reproducible macOS releases by building the binding-matched whisper.cpp revision and bundling its runtime libraries.
- Keep systemd unit tests inside temporary directories on macOS.
- Fix macOS tests failing to load whisper.cpp with signed Go toolchains by linking the native runtime search path into test binaries.

### Changed
- Build with Go 1.27.1 by default while retaining Go 1.27.0 source compatibility.
- Update to Go 1.27 and refresh whisper.cpp with upstream inference fixes; keep its Go binding and native runtime pinned together and update GoReleaser and CI tooling.

## [0.1.1] - 2026-06-11
### Fixed
- Clean up interrupted model downloads, honor configured model state paths, report control and transcript I/O errors, and wait for ASR and control workers during shutdown. (#1, thanks @Wang200935)

### Changed
- Update Go dependencies and make the macOS release build reproducible with pinned whisper.cpp and GoReleaser versions.

## [0.1.0] - 2025-12-03
### Added
- Daemon with PID + UNIX socket; lifecycle commands (`start|stop|restart|status|tail-log|test-hook`).
- Audio pipeline: PortAudio capture, WebRTC VAD, whisper.cpp transcription, wake word (“clawd”), partial flush segments (flagged, not hooked).
- Mic management via `mic list|set` (aliases `mics`/`microphone`, supports `--index`); model management (`models list|download|set`), setup downloads default model.
- Hook runner to `../warelay send` with prefix, envs, cooldown, timeout, queue, PII redaction toggle.
- Config defaults + logging level/format, metrics endpoint, transcript logging toggle.
- Doctor checks deps/model/portaudio; service command writes launchd plist with env; health check.
- Rich, colored Go help output with examples; pnpm scripts for build/run.

[Unreleased]: https://github.com/steipete/brabble/compare/v0.1.8...HEAD
[0.1.8]: https://github.com/steipete/brabble/compare/v0.1.7...v0.1.8
[0.1.7]: https://github.com/steipete/brabble/compare/v0.1.6...v0.1.7
[0.1.6]: https://github.com/steipete/brabble/compare/v0.1.5...v0.1.6
[0.1.5]: https://github.com/steipete/brabble/compare/v0.1.4...v0.1.5
[0.1.4]: https://github.com/steipete/brabble/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/steipete/brabble/releases/tag/v0.1.3
[0.1.2]: https://github.com/steipete/brabble/releases/tag/v0.1.2
[0.1.1]: https://github.com/steipete/brabble/releases/tag/v0.1.1
[0.1.0]: https://github.com/steipete/brabble/releases/tag/v0.1.0
