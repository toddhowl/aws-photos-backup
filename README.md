# AWS Photos & Videos Backup Utility

Small Go CLI that zips photos and videos grouped by EXIF year-month and uploads monthly archives to S3. Includes a mock S3 mode for safe local testing and CI.

## Summary

- Scans a macOS Photos library (or a configured folder) for new photos/videos since the last run.
- Groups media by year-month (YYYY-MM), zips each month's new files, and uploads the zip to an S3 bucket.
- Supports resume, test mode, and concurrent uploads. (Checksum helpers exist but verification is not currently performed in the main upload flow.)
- Safe local testing via `--mock-s3` (no real AWS calls).

## Features

- Find new media by EXIF date (fallback: file modification time).
- Configurable allowed file extensions in `config.yaml`.
- Skip non-media files and report a summary.
- One zip per year-month; zip names include a timestamp to avoid collisions.
- Configurable S3 key format and storage class (STANDARD, GLACIER, DEEP_ARCHIVE, ...).
- Tracks uploaded months in `upload_state.json` (or `upload_state_test.json` in test mode) for safe resumption.
- SHA256 checksum helpers are available in the codebase, but the main upload flow does not currently perform automatic checksum verification. When verification is implemented it should be skipped for archive storage classes (GLACIER/DEEP_ARCHIVE).
- Retries failed uploads up to 3 times.
- Concurrent uploading (configurable `max_concurrent_uploads`); zipping is currently performed sequentially before uploads.

## Quickstart

1. Copy the sample config and edit it:

	```sh
	cp config.sample.yaml config.yaml
	# edit config.yaml to set your S3 bucket, region, and local paths
	```

1. Install dependencies (from the repo root):

	```sh
	go mod tidy
	```

1. Run a safe local test (mock S3):

	```sh
	go run ./cmd/photos_backup.go --mock-s3 --config=config.yaml
	```

1. Run a real backup:

	```sh
	go run ./cmd/photos_backup.go --config=config.yaml
	```

Notes:
- For CI or local development, prefer `--mock-s3` to avoid touching your real S3 bucket.
- Do not store AWS credentials in `config.yaml`. Use environment variables or `~/.aws/credentials`.

## Files

- `cmd/photos_backup.go` — main CLI
- `cmd/testupload/main.go` — test uploader CLI (mock/test harness)
- `internal/photosbackup/` — core library and unit tests
- `config.sample.yaml` — example configuration


## Dev tools & examples

- `scripts/check_env.sh` — quick environment checker. Defaults to `config.yaml` but accepts a config path as an argument; it will print the config file it is using and warn if you pass an `examples/*` file (those contain placeholder paths). The script prefers a small Go helper for robust YAML parsing but falls back to a grep-based parse if needed.
- `scripts/parse_config.go` — small Go helper that extracts `photos_library_path` from a YAML config (uses `gopkg.in/yaml.v3`). The `check_env.sh` script will build and run this helper when available.
- `examples/macos_photos_config.yaml` — macOS Photos Library example (placeholder path).
- `examples/simple_folder_config.yaml` — simple folder-based example (placeholder path).

## Examples


Run the small Go parse helper directly to print `photos_library_path` from a config:

```sh
# prints the value or nothing if missing
go run ./scripts/parse_config.go config.yaml
```


## Example minimal config

Below is a minimal `config.yaml` snippet showing the primary fields the CLI needs to run. Copy any other fields you need from `config.sample.yaml`.

```yaml
s3_bucket: your-s3-bucket-name
region: us-east-1
photos_library_path: /path/to/your/Photos Library.photoslibrary/originals
# Optional but recommended
storage_class: STANDARD
max_concurrent_uploads: 4
```

Ensure the `photos_library_path` points to the folder containing your original photos/videos (or to the Photos library originals path on macOS).

## Troubleshooting

- "No credentials found" or "access denied": make sure AWS credentials are set in environment variables or `~/.aws/credentials`. Do not put credentials in `config.yaml`.
- "No files found": confirm `photos_library_path` is correct and `allowed_extensions` include your file types. Run in verbose mode by setting `log_level: debug`.
- Uploads failing intermittently: enable `--mock-s3` for safe local testing, then try a small `test_mode_limit` in `config.yaml` to verify logic.
- Checksum mismatch errors: the repository contains checksum helper functions, but the main upload flow does not currently verify uploads via checksum. Uploads are retried up to 3 times on failure.

To run in mock mode (does not touch real AWS):

```sh
go run ./cmd/photos_backup.go --mock-s3 --config=config.yaml
```

## How it works (brief)

1. Finds media files newer than the last successful upload time.
2. Groups files by EXIF-derived year-month (fallback to file mod time).
3. Zips each group into `{year-month}_{timestamp}.zip`.
4. Uploads each zip to S3 using the configured key format.
5. Uploads each zip to S3 using the configured key format and updates `upload_state.json` on success. (Checksum verification is not currently performed by the main flow.)

## Development & Tests

- Build and run locally:

```sh
go run ./cmd/photos_backup.go
```

- Run unit tests:

```sh
go test ./... -v
```

- Use the `--mock-s3` flag when running tests or CI to avoid live AWS calls.

## License

MIT
