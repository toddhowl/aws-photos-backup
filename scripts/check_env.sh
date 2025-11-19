#!/usr/bin/env bash
# Simple environment check script for aws-photos-backup
# Usage: ./scripts/check_env.sh [path-to-config]

set -euo pipefail

CONFIG_PATH=${1:-config.yaml}

echo "Using config file: $CONFIG_PATH"
if [[ "$CONFIG_PATH" == examples/* ]]; then
  echo "WARNING: You are running the check against an example config ($CONFIG_PATH). Example files may contain placeholder paths." >&2
fi

echo "Checking environment for aws-photos-backup"

# Check Go is installed
if ! command -v go >/dev/null 2>&1; then
  echo "ERROR: 'go' not found in PATH. Install Go to continue." >&2
  exit 2
fi

# Check AWS credentials available in env or shared credentials
if [[ -n "${AWS_ACCESS_KEY_ID:-}" && -n "${AWS_SECRET_ACCESS_KEY:-}" ]]; then
  echo "AWS credentials found in environment."
else
  if [[ -f "$HOME/.aws/credentials" ]]; then
    echo "AWS credentials file found at ~/.aws/credentials"
  else
    echo "WARNING: No AWS credentials found in environment or ~/.aws/credentials"
    echo "  - Set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY, or"
    echo "  - configure ~/.aws/credentials via 'aws configure'"
  fi
fi

# If config exists, try to parse photos_library_path
PHOTOS_PATH=""
if [[ -f "$CONFIG_PATH" ]]; then
  # Prefer using the Go YAML helper if available
  if command -v go >/dev/null 2>&1; then
    TMPBIN=$(mktemp -t parsecfg.XXXX)
    if go build -o "$TMPBIN" ./scripts/parse_config.go >/dev/null 2>&1; then
      PHOTOS_PATH=$("$TMPBIN" "$CONFIG_PATH" ) || true
    else
      # fallback to grep-based parse
      PHOTOS_PATH=$(grep -E '^photos_library_path:\s*' "$CONFIG_PATH" | sed -E 's/^photos_library_path:\s*//') || true
      PHOTOS_PATH=$(echo "$PHOTOS_PATH" | sed -E "s/^['\"]|['\"]$//g")
    fi
    rm -f "$TMPBIN" || true
  else
    # fallback to grep-based parse
    PHOTOS_PATH=$(grep -E '^photos_library_path:\s*' "$CONFIG_PATH" | sed -E 's/^photos_library_path:\s*//') || true
    PHOTOS_PATH=$(echo "$PHOTOS_PATH" | sed -E "s/^['\"]|['\"]$//g")
  fi
fi

if [[ -n "$PHOTOS_PATH" ]]; then
  if [[ -e "$PHOTOS_PATH" ]]; then
    echo "Found photos path: $PHOTOS_PATH"
  else
    if [[ "$CONFIG_PATH" == examples/* ]]; then
      echo "WARNING: photos_library_path set to '$PHOTOS_PATH' but the path does not exist. (example config)" >&2
      echo "  Example configs contain placeholder paths; copy to config.yaml and update the path to your environment." >&2
    else
      echo "ERROR: photos_library_path set to '$PHOTOS_PATH' but the path does not exist." >&2
      echo "  Update $CONFIG_PATH or create the path. On macOS Photos library, use the Originals path under the .photoslibrary package." >&2
      exit 3
    fi
  fi
else
  echo "Note: photos_library_path not found in $CONFIG_PATH. You can pass a custom path directly to the CLI or add it to the config."
fi

# Basic check: can we run the CLI in mock mode?
if go run ./cmd/photos_backup.go --mock-s3 --config="$CONFIG_PATH" --help >/dev/null 2>&1; then
  echo "CLI invoked successfully in mock mode (help). To run a test, try:"
  echo "  go run ./cmd/photos_backup.go --mock-s3 --config=$CONFIG_PATH"
else
  echo "WARNING: Couldn't invoke CLI in mock mode. Ensure dependencies are installed and code builds." >&2
fi

echo "Environment check complete."
