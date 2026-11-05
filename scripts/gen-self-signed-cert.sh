#!/usr/bin/env bash
set -euo pipefail

domain="${1:-localhost}"
directory="${2:-deploy/certs}"
mkdir -p "$directory"

openssl req -x509 -nodes -newkey rsa:2048 -days 365 \
  -keyout "$directory/privkey.pem" \
  -out "$directory/fullchain.pem" \
  -subj "/CN=${domain}" \
  -addext "subjectAltName=DNS:${domain},IP:127.0.0.1"

echo "generated ${directory}/fullchain.pem and ${directory}/privkey.pem for ${domain}"
