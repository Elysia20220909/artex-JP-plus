#!/bin/sh
# Build and start the local source checkout without changing upstream deployment.
set -eu
cd "$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
umask 077

if [ ! -e .env.local ]; then
  password=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
  printf 'POSTGRES_PASSWORD=%s\n' "$password" > .env.local
fi
mkdir -p .local-runtime .local-runtime/ice-lock data
# ARTEX_OFFENSIVE=1: the attack-simulation build. Agent commands run in a second container that
# sees only these folders (RFC 0004). Made here so that they belong to this user, not to root.
if [ "${ARTEX_OFFENSIVE:-}" = 1 ]; then
  mkdir -p data/tasks data/sessions data/.tools data/runner-ca data/cmd-output
fi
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

# The container does not run as root. Give it this user's UID so it can use data/ and the JWT key.
ARTEX_UID=$(id -u) ARTEX_GID=$(id -g)
if [ "$ARTEX_UID" -eq 0 ]; then
  ARTEX_UID=1000 ARTEX_GID=1000
  chown -R 1000:1000 data .local-runtime
fi
export ARTEX_UID ARTEX_GID
# Files written by the earlier root container are not writable any more; do not guess, ask.
if [ -n "$(find data ! -user "$ARTEX_UID" -print -quit)" ]; then
  printf 'data/ has files not owned by UID %s (written by an earlier root container).\nRun this, then start again: sudo chown -R %s:%s data\n' \
    "$ARTEX_UID" "$ARTEX_UID" "$ARTEX_GID" >&2
  exit 1
fi

set -- --env-file .env.local -f docker-compose.local.yml
if [ "${ARTEX_OFFENSIVE:-}" = 1 ]; then
  set -- "$@" -f docker-compose.runner.yml
fi
if [ -f .local-runtime/attack-range/bridge/compose.env ]; then
  set -- "$@" --env-file .local-runtime/attack-range/bridge/compose.env -f docker-compose.range-bridge.yml
fi
docker compose "$@" config --quiet
docker compose "$@" up -d --build --wait --wait-timeout 180
printf 'First-run setup token: ARTEX_SETUP_TOKEN in .env.local (needed only until the admin password is set).\n'
