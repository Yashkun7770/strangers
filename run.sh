#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

for command in go node npm; do
  if ! command -v "$command" >/dev/null 2>&1; then
    printf 'Missing required command: %s\n' "$command" >&2
    exit 1
  fi
done

if [[ ! -d "$ROOT_DIR/web/node_modules" ]]; then
  npm --prefix "$ROOT_DIR/web" install
fi

npm --prefix "$ROOT_DIR/web" run build
cd "$ROOT_DIR"
go run .
