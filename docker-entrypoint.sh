#!/bin/sh
set -e

if [ "${1#-}" != "$1" ]; then
  set -- /app/drop-relay "$@"
fi

DATA_DIR="${DATA_DIR:-/data}"
mkdir -p "$DATA_DIR"

if [ "$(id -u)" = "0" ]; then
  chown -R droprelay:droprelay "$DATA_DIR"
  exec su-exec droprelay "$@"
fi

exec "$@"
