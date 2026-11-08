#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG_PREFIX="${HP_SANDBOX_TAG_PREFIX:-hotpotato-sandbox}"

docker build -f "$ROOT/deploy/sandbox/claude.Dockerfile" -t "$TAG_PREFIX:claude" "$ROOT/deploy/sandbox"
docker build -f "$ROOT/deploy/sandbox/codex.Dockerfile" -t "$TAG_PREFIX:codex" "$ROOT/deploy/sandbox"

echo "built $TAG_PREFIX:claude and $TAG_PREFIX:codex"
