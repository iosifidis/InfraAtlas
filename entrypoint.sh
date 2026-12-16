#!/bin/sh
set -e

PUID="${PUID:-1000}"
PGID="${PGID:-1000}"

mkdir -p /app/data /app/data/backups
chown -R "${PUID}:${PGID}" /app/data

exec su-exec "${PUID}:${PGID}" /usr/local/bin/infraatlas "$@"
