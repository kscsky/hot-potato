#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

confirm="no"
if [[ "${1:-}" == "--yes" ]]; then
  confirm="yes"
  shift
fi

backup="${1:-}"
target="${2:-${HP_RESTORE_DB:-}}"
if [[ -z "$backup" || -z "$target" ]]; then
  echo "usage: $0 [--yes] <backup-file> <target-database>" >&2
  exit 1
fi
if [[ ! -f "$backup" ]]; then
  echo "backup file not found: $backup" >&2
  exit 1
fi
if [[ ! "$target" =~ ^[A-Za-z0-9_]+$ ]]; then
  echo "target database must contain only letters, digits and underscores" >&2
  exit 1
fi
if [[ "$confirm" != "yes" ]]; then
  read -r -p "This will replace database '${target}'. Type RESTORE to continue: " answer
  if [[ "$answer" != "RESTORE" ]]; then
    echo "restore cancelled" >&2
    exit 1
  fi
fi

work_file="$backup"
temp_file=""
cleanup() { [[ -n "$temp_file" ]] && rm -f "$temp_file"; }
trap cleanup EXIT

case "$backup" in
  *.age)
    command -v age >/dev/null || { echo "age is not installed" >&2; exit 1; }
    identity="${HP_BACKUP_AGE_IDENTITY:?set HP_BACKUP_AGE_IDENTITY to the age private key path}"
    temp_file="$(mktemp)"
    age -d -i "$identity" -o "$temp_file" "$backup"
    work_file="$temp_file"
    ;;
  *.gpg)
    command -v gpg >/dev/null || { echo "gpg is not installed" >&2; exit 1; }
    temp_file="$(mktemp)"
    gpg --batch --decrypt --output "$temp_file" "$backup"
    work_file="$temp_file"
    ;;
esac

compose_file="${HP_COMPOSE_FILE:-compose.prod.yml}"
compose_service="${HP_COMPOSE_SERVICE:-db}"
db_user="${HP_DB_USER:-hotpotato}"

compose_args=(-f "$compose_file")
if [[ -n "${HP_COMPOSE_ENV_FILE:-}" ]]; then
  compose_args+=(--env-file "$HP_COMPOSE_ENV_FILE")
fi

if [[ -n "$(docker compose "${compose_args[@]}" ps -q "$compose_service" 2>/dev/null)" ]]; then
  docker compose "${compose_args[@]}" exec -T "$compose_service" \
    psql -U "$db_user" -d postgres -c \
    "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '$target' AND pid <> pg_backend_pid()"
  docker compose "${compose_args[@]}" exec -T "$compose_service" \
    sh -c "dropdb -U '$db_user' --if-exists --force '$target' && createdb -U '$db_user' '$target'"
  docker compose "${compose_args[@]}" exec -T "$compose_service" \
    pg_restore -U "$db_user" -d "$target" --no-owner --no-privileges < "$work_file"
  docker compose "${compose_args[@]}" exec -T "$compose_service" \
    psql -U "$db_user" -d "$target" -c "ANALYZE"
  docker compose "${compose_args[@]}" exec -T "$compose_service" \
    psql -U "$db_user" -d "$target" -Atc \
    "SELECT 'users=' || count(*) FROM users UNION ALL SELECT 'workspaces=' || count(*) FROM workspaces UNION ALL SELECT 'issues=' || count(*) FROM issues"
elif [[ -n "${HP_RESTORE_DATABASE_URL:-}" ]]; then
  pg_restore --clean --if-exists --no-owner --no-privileges \
    -d "$HP_RESTORE_DATABASE_URL" < "$work_file"
  psql "$HP_RESTORE_DATABASE_URL" -c "ANALYZE"
  psql "$HP_RESTORE_DATABASE_URL" -Atc \
    "SELECT 'users=' || count(*) FROM users UNION ALL SELECT 'workspaces=' || count(*) FROM workspaces UNION ALL SELECT 'issues=' || count(*) FROM issues"
else
  echo "no running compose database and HP_RESTORE_DATABASE_URL is not set" >&2
  exit 1
fi

echo "restore complete: $target"
