# AGENTS.md

This file contains agent-focused guidance for working on the aws-photos-backup repository.
Agents should follow these instructions before modifying, building, or testing the project.

## Project overview

Small Go-based CLI that zips photos grouped by EXIF date and uploads monthly archives to S3. Key behaviours:

- Group photos/videos by EXIF date (fallback to file mod time) as `YYYY-MM`.
- Zip naming: `{year-month}_{timestamp}.zip` for uniqueness.
- S3 key format is configurable via `s3_key_format` in `config.yaml` (default: `{year}/{zip}`).
- Allowed extensions and concurrency are controlled via `config.yaml`.

## Setup / build

- This is a Go project. Use Go toolchain matching the `go.mod` file.
- To build locally:

```bash
go build ./...
```

## Run / dev/test commands

- Run the main backup CLI (from repository root):

```bash
go run ./cmd/photos_backup.go
```

- A safe, local mock S3 runner exists for testing (`cmd/testupload/main.go`). Use the `--mock-s3` flag to avoid touching real AWS.

## Important agent-focused conventions

- Use the mock S3 mode (`--mock-s3`) for CI and local agent-driven changes unless the user explicitly requests live uploads.
- Resume support: the tool tracks uploaded months in `upload_state.json` or `upload_state_test.json`.
- Checksums: checksum helper functions exist in the codebase, but verification is not currently performed in the main upload flow. The intended behavior is to skip verification for GLACIER/DEEP_ARCHIVE when implemented.
- Retries: uploads should follow existing logic (retry up to 3 times) rather than adding new retry behaviour.
- Logging: use `log.Printf` for errors, warnings, and info to ensure consistent logs.

## Tests

- Unit tests live under `internal/photosbackup`.
- Run tests:

```bash
go test ./... -v
```

## Safety and metadata

- Do not exfiltrate secrets. Never commit AWS credentials or other secrets.
- Photo metadata is saved to `photo_metadata.json` and uploaded to S3; ensure tests use mock mode or test keys.

## PR & commit guidance for agents

- Title format: `[<area>] <short description>` (e.g. `[cmd] fix zip naming`).
- Run `go test ./...` and fix failures before opening a PR.
- Keep changes small and add/update tests for behavioral changes.

## Where to keep Copilot-specific instructions

If you have Copilot-specific rules or flow-control for GitHub Copilot code agents, keep them in `.github/copilot-instructions.md`. Use AGENTS.md for the general, tool-agnostic guidance above.

---

This file is intended to be concise and agent-friendly. Update as needed; agents will prefer the nearest `AGENTS.md` when working inside a subfolder.
