# system module

Checks this computer's setup.

| Operation | What it does |
|---|---|
| `doctor` | Checks ffmpeg, ffprobe, the data folder (required) and whisper-cli plus a speech model (optional). Returns a report with a fix per problem for this operating system. CLI exit code 1 when a required check fails. |

- **Config:** `CUTLINE_FFMPEG_PATH`, `CUTLINE_FFPROBE_PATH`, `CUTLINE_WHISPER_PATH`, `CUTLINE_WHISPER_MODEL`.
- **Deps:** the app's data folder.
- **Tables:** none.

Layout: `internal/domain` holds the rules (which checks exist, which are required, the fixes) and is pure. `internal/probe` looks at the computer. `internal/transport` defines the operation.
