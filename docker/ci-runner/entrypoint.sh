#!/usr/bin/env bash
set -euo pipefail

: "${REPO_URL:?REPO_URL is required (e.g. https://github.com/Elysia20220909/artex-JP-plus)}"
: "${RUNNER_TOKEN:?RUNNER_TOKEN is required (registration token from GitHub Repo Settings -> Actions -> Runners)}"

RUNNER_NAME="${RUNNER_NAME:-artex-$(hostname)}"
RUNNER_LABELS="${RUNNER_LABELS:-self-hosted,linux,x64}"
RUNNER_WORKDIR="${RUNNER_WORKDIR:-/var/lib/artex-runner/_work}"

# Align host docker.sock group permissions so the non-root `runner` user can invoke `docker`.
if [ -S /var/run/docker.sock ]; then
  SOCK_GID="$(stat -c '%g' /var/run/docker.sock)"
  if ! getent group "${SOCK_GID}" >/dev/null 2>&1; then
    groupadd -g "${SOCK_GID}" dockerhost
  fi
  usermod -aG "${SOCK_GID}" runner
fi

mkdir -p "${RUNNER_WORKDIR}"
chown -R runner:runner "${RUNNER_WORKDIR}"

cd /home/runner/actions-runner

# Register once if not already configured (persisted in runner-config volume).
if [ ! -f .runner ]; then
  args=(
    --unattended
    --replace
    --url "${REPO_URL}"
    --token "${RUNNER_TOKEN}"
    --name "${RUNNER_NAME}"
    --labels "${RUNNER_LABELS}"
    --work "${RUNNER_WORKDIR}"
  )
  if [ "${RUNNER_EPHEMERAL:-false}" = "true" ]; then
    args+=(--ephemeral)
  fi
  runuser -u runner -- ./config.sh "${args[@]}"
fi

cleanup() {
  if [ "${RUNNER_DEREGISTER_ON_EXIT:-false}" = "true" ] && [ -f .runner ]; then
    runuser -u runner -- ./config.sh remove --token "${RUNNER_TOKEN}" || true
  fi
}
trap cleanup TERM INT

exec runuser -u runner -- ./run.sh
