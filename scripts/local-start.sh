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
  mkdir -p data/tasks data/sessions data/.tools data/runner-ca data/cmd-output data/cmd-output/tasks data/cmd-output/sessions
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
  if [ -n "${ARTEX_RUNNER_RUNTIME:-}" ]; then
    case "$ARTEX_RUNNER_RUNTIME" in
      *[!A-Za-z0-9._/-]*)
        printf 'Invalid ARTEX_RUNNER_RUNTIME: %s\n' "$ARTEX_RUNNER_RUNTIME" >&2
        exit 1
        ;;
    esac
    avail_runtimes=$(docker info --format '{{range $k,$v := .Runtimes}}{{$k}} {{end}}' 2>/dev/null || true)
    case " $avail_runtimes " in
      *" $ARTEX_RUNNER_RUNTIME "*) ;;
      *)
        printf 'ARTEX_RUNNER_RUNTIME=%s is not registered in Docker daemon (available: %s).\n' \
          "$ARTEX_RUNNER_RUNTIME" "${avail_runtimes:-none}" >&2
        exit 1
        ;;
    esac
    set -- "$@" -f docker-compose.runner-runtime.yml
  fi
  if [ "${ARTEX_BROWSER_RUNNER:-}" = 1 ]; then
    set -- "$@" -f docker-compose.browser-runner.yml
  fi
  if [ "${ARTEX_TASK_CONTAINERS:-}" = 1 ]; then
    mkdir -p .local-runtime/launcher-tokens .local-runtime/launcher-auth .local-runtime/runner-auth data/cmd-output/tasks data/cmd-output/sessions
    chmod 700 .local-runtime/launcher-tokens .local-runtime/launcher-auth .local-runtime/runner-auth
    if [ ! -s .local-runtime/launcher-auth/token ]; then
      od -An -N32 -tx1 /dev/urandom | tr -d ' \n' > .local-runtime/launcher-auth/token
    fi
    if [ ! -s .local-runtime/runner-auth/token ]; then
      od -An -N32 -tx1 /dev/urandom | tr -d ' \n' > .local-runtime/runner-auth/token
    fi
    chmod 600 .local-runtime/launcher-auth/token .local-runtime/runner-auth/token
    if [ "$(id -u)" -eq 0 ]; then
      chown -R "$ARTEX_UID:$ARTEX_GID" .local-runtime/launcher-tokens .local-runtime/launcher-auth .local-runtime/runner-auth data/cmd-output
    fi
    ARTEX_HOST_ROOT="$(pwd)"
    if [ -z "${ARTEX_SANDBOX_NETWORK:-}" ]; then
      proj=$(basename "$ARTEX_HOST_ROOT" | tr '[:upper:]' '[:lower:]' | tr -cd 'a-z0-9_-')
      ARTEX_SANDBOX_NETWORK="${proj}_sandbox"
    fi
    if [ -z "${ARTEX_DOCKER_GID:-}" ]; then
      if [ -S /var/run/docker.sock ]; then
        ARTEX_DOCKER_GID=$(stat -c '%g' /var/run/docker.sock 2>/dev/null || stat -f '%g' /var/run/docker.sock 2>/dev/null || printf '%s' "$ARTEX_GID")
      else
        ARTEX_DOCKER_GID="$ARTEX_GID"
      fi
    fi
    export ARTEX_HOST_ROOT ARTEX_SANDBOX_NETWORK ARTEX_DOCKER_GID
    set -- "$@" -f docker-compose.launcher.yml
  fi
fi
if [ -f .local-runtime/attack-range/bridge/compose.env ]; then
  set -- "$@" --env-file .local-runtime/attack-range/bridge/compose.env -f docker-compose.range-bridge.yml
fi
docker compose "$@" config --quiet
docker compose "$@" up -d --build --wait --wait-timeout 180
if [ "${ARTEX_OFFENSIVE:-}" = 1 ] && [ -n "${ARTEX_RUNNER_RUNTIME:-}" ]; then
  runner_cid=$(docker compose "$@" ps -q runner)
  actual_runtime=$(docker inspect -f '{{.HostConfig.Runtime}}' "$runner_cid" 2>/dev/null || true)
  if [ -z "$runner_cid" ] || [ "$actual_runtime" != "$ARTEX_RUNNER_RUNTIME" ]; then
    printf 'runner runtime verification failed: expected ARTEX_RUNNER_RUNTIME=%s, actual=%s (container=%s). Stopping the runner.\n' \
      "$ARTEX_RUNNER_RUNTIME" "${actual_runtime:-unknown}" "${runner_cid:-missing}" >&2
    # Do not leave commands running on a weaker runtime than the one asked for.
    docker compose "$@" stop runner >&2 || true
    exit 1
  fi
fi
printf 'First-run setup token: ARTEX_SETUP_TOKEN in .env.local (needed only until the admin password is set).\n'
