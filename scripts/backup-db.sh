#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

compose_file="${HP_COMPOSE_FILE:-compose.prod.yml}"
compose_service="${HP_COMPOSE_SERVICE:-db}"
db_user="${HP_DB_USER:-hotpotato}"
db_name="${HP_DB_NAME:-hotpotato}"
backup_dir="${HP_BACKUP_DIR:-backups}"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
file="${backup_dir}/hotpotato-${stamp}.dump"

compose_args=(-f "$compose_file")
if [[ -n "${HP_COMPOSE_ENV_FILE:-}" ]]; then
  compose_args+=(--env-file "$HP_COMPOSE_ENV_FILE")
fi

mkdir -p "$backup_dir"

if [[ -n "$(docker compose "${compose_args[@]}" ps -q "$compose_service" 2>/dev/null)" ]]; then
  docker compose "${compose_args[@]}" exec -T "$compose_service" \
    pg_dump -U "$db_user" -Fc "$db_name" > "$file"
elif [[ -n "${HP_DATABASE_URL:-}" ]]; then
  pg_dump -Fc --no-owner --no-privileges "$HP_DATABASE_URL" > "$file"
else
  echo "no running compose database and HP_DATABASE_URL is not set" >&2
  exit 1
fi

if [[ ! -s "$file" ]]; then
  echo "backup file is empty: $file" >&2
  rm -f "$file"
  exit 1
fi

if [[ -n "${HP_BACKUP_AGE_RECIPIENT:-}" ]]; then
  command -v age >/dev/null || { echo "age is not installed" >&2; exit 1; }
  age -r "$HP_BACKUP_AGE_RECIPIENT" -o "${file}.age" "$file"
  rm -f "$file"
  file="${file}.age"
elif [[ -n "${HP_BACKUP_GPG_RECIPIENT:-}" ]]; then
  command -v gpg >/dev/null || { echo "gpg is not installed" >&2; exit 1; }
  gpg --batch --yes --encrypt --recipient "$HP_BACKUP_GPG_RECIPIENT" \
    --output "${file}.gpg" "$file"
  rm -f "$file"
  file="${file}.gpg"
fi

# Keep 7 daily backups and 4 weekly backups.
find "$backup_dir" -maxdepth 1 -type f -name 'hotpotato-*.dump*' -mtime +7 -delete
if [[ "$(date -u +%u)" == "7" ]]; then
  mkdir -p "${backup_dir}/weekly"
  cp "$file" "${backup_dir}/weekly/$(basename "$file")"
  find "${backup_dir}/weekly" -type f -mtime +28 -delete
fi

echo "backup written: $file"
