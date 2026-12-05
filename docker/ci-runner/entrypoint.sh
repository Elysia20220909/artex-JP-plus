#!/usr/bin/env bash
set -euo pipefail

: "${REPO_URL:?REPO_URL is required (e.g. https://github.com/Elysia20220909/artex-JP-plus)}"
: "${RUNNER_TOKEN:?RUNNER_TOKEN is required (registration token from GitHub Repo Settings -> Actions -> Runners)}"

RUNNER_NAME="${RUNNER_NAME:-artex-$(hostname)}"
RUNNER_LABELS="${RUNNER_LABELS:-self-hosted,linux,x64}"
RUNNER_WORKDIR="${RUNNER_WORKDIR:-/var/lib/artex-runner/_work}"

# Fail-closed guard against accidentally attaching this runner to a public repository.
# Unauthenticated GitHub API returns 200 with "private": false only for public repos (private repos return 404).
if [ "${ALLOW_PUBLIC_REPO:-false}" != "true" ]; then
  repo_slug="${REPO_URL#https://github.com/}"
  repo_slug="${repo_slug%.git}"
  repo_slug="${repo_slug%/}"
  if [[ "${repo_slug}" == */* ]]; then
    vis="$(curl -fsSL --max-time 5 "https://api.github.com/repos/${repo_slug}" 2>/dev/null | jq -r 'if has("private") then (.private | tostring) else "" end' 2>/dev/null || true)"
    if [ "${vis}" = "false" ]; then
      echo "ERROR: ${repo_slug} is a PUBLIC repository. Refusing to start a persistent Docker self-hosted runner." >&2
      echo "       Use ephemeral VMs for public repos, or set ALLOW_PUBLIC_REPO=true if you explicitly accept the risk." >&2
      exit 1
    fi
  fi
fi

# Align host docker.sock group permissions when using host Docker socket mode.
if [ -S /var/run/docker.sock ]; then
  SOCK_GID="$(stat -c '%g' /var/run/docker.sock)"
  if ! getent group "${SOCK_GID}" >/dev/null 2>&1; then
    groupadd -g "${SOCK_GID}" dockerhost
  fi
  usermod -aG "${SOCK_GID}" runner
fi

# When using a DinD sidecar (DOCKER_HOST set), wait briefly until its daemon is ready.
if [ -n "${DOCKER_HOST:-}" ]; then
  for _ in $(seq 1 30); do
    if docker info >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done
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

child=""
cleanup() {
  if [ -n "${child}" ] && kill -0 "${child}" 2>/dev/null; then
    kill -TERM "${child}" 2>/dev/null || true
    wait "${child}" 2>/dev/null || true
  fi
  if [ "${RUNNER_DEREGISTER_ON_EXIT:-false}" = "true" ] && [ -f .runner ]; then
    runuser -u runner -- ./config.sh remove --token "${RUNNER_TOKEN}" || true
  fi
}
trap cleanup TERM INT

runuser -u runner -- ./run.sh &
child=$!
wait "${child}"
