#!/bin/sh
# Build and start the local source checkout without changing upstream deployment.
set -eu
cd "$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
umask 077

if [ ! -e .env.local ]; then
  password=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
  printf 'POSTGRES_PASSWORD=%s\n' "$password" > .env.local
fi
mkdir -p .local-runtime data
if [ ! -e .local-runtime/jwt.key ]; then
  od -An -N32 -tx1 /dev/urandom | tr -d ' \n' > .local-runtime/jwt.key
fi
if [ ! -s .env.local ] || [ ! -s .local-runtime/jwt.key ]; then
  printf 'Existing .env.local or JWT key is empty; restore it instead of rotating credentials.\n' >&2
  exit 1
fi
# The first-run setup page asks for this token; it only matters until the admin password is set.
if ! grep -q '^ARTEX_SETUP_TOKEN=' .env.local; then
  printf 'ARTEX_SETUP_TOKEN=%s\n' "$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')" >> .env.local
fi
chmod 600 .env.local .local-runtime/jwt.key

set -- --env-file .env.local -f docker-compose.local.yml
if [ -f .local-runtime/attack-range/bridge/compose.env ]; then
  set -- "$@" --env-file .local-runtime/attack-range/bridge/compose.env -f docker-compose.range-bridge.yml
fi
docker compose "$@" config --quiet
docker compose "$@" up -d --build --wait --wait-timeout 180
printf 'First-run setup token: ARTEX_SETUP_TOKEN in .env.local (needed only until the admin password is set).\n'
