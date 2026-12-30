#!/bin/sh
set -e

if [ "${1#-}" != "$1" ]; then
  set -- /app/vitoolbox "$@"
fi

DATA_DIR="${VITOOLBOX_DATA_DIR:-/data}"
mkdir -p "$DATA_DIR"

if [ "$(id -u)" = "0" ]; then
  chown -R vitoolbox:vitoolbox "$DATA_DIR"
  exec su-exec vitoolbox "$@"
fi

exec "$@"
