#!/usr/bin/env bash
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

status=0
pnpm --dir web run i18n:check || status=1
go test ./internal/i18n ./internal/form -count=1 || status=1
exit "$status"
