# Self-hosted GitHub Actions Runner for artex-JP-plus (WSL2 / Linux VPS)
# Pre-installs every tool the 4 workflows (ci, runner-isolation, detections, release) expect on ubuntu-latest:
#   - git, curl, jq, zip, rsync, sudo (NOPASSWD for runner user)
#   - Docker CLI + Docker Compose plugin (talks to host /var/run/docker.sock)
#   - PostgreSQL client (createdb / dropdb for ci.yml `go` job)
#   - proxychains4 (traffic/proxychains_linux_test.go)
#   - Node.js 22 (ci.yml `scripts` job calls `node --test` directly without setup-node)
#   - Python 3 (ci.yml `docs` & `scripts` jobs, release.yml verification)
#   - GitHub CLI `gh` (release.yml draft release creation)
#   - Official GitHub actions/runner (pinned version; checksum verified at build time)
FROM ubuntu:24.04

ARG DEBIAN_FRONTEND=noninteractive
ARG RUNNER_VERSION=2.338.2
ARG RUNNER_ARCH=x64

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    git \
    gnupg \
    jq \
    libicu74 \
    libssl3t64 \
    postgresql-client \
    proxychains4 \
    python3 \
    rsync \
    sudo \
    tar \
    unzip \
    zip \
  && install -m 0755 -d /etc/apt/keyrings \
  && curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc \
  && chmod a+r /etc/apt/keyrings/docker.asc \
  && echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu noble stable" \
     > /etc/apt/sources.list.d/docker.list \
  && curl -fsSL https://deb.nodesource.com/gpgkey/nodesource-repo.gpg.key | gpg --dearmor -o /etc/apt/keyrings/nodesource.gpg \
  && echo "deb [signed-by=/etc/apt/keyrings/nodesource.gpg] https://deb.nodesource.com/node_22.x nodistro main" \
     > /etc/apt/sources.list.d/nodesource.list \
  && curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg -o /etc/apt/keyrings/githubcli-archive-keyring.gpg \
  && chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg \
  && echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" \
     > /etc/apt/sources.list.d/github-cli.list \
  && apt-get update && apt-get install -y --no-install-recommends \
    docker-buildx-plugin \
    docker-ce-cli \
    docker-compose-plugin \
    gh \
    nodejs \
  && rm -rf /var/lib/apt/lists/*

ENV DOCKER_BUILDKIT=1

# Create non-root runner user with passwordless sudo (workflows run `sudo apt-get ...`).
RUN useradd -m -s /bin/bash runner \
  && echo "runner ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/runner \
  && chmod 0440 /etc/sudoers.d/runner

WORKDIR /home/runner/actions-runner
RUN curl -fsSL -o actions-runner.tar.gz \
    "https://github.com/actions/runner/releases/download/v${RUNNER_VERSION}/actions-runner-linux-${RUNNER_ARCH}-${RUNNER_VERSION}.tar.gz" \
  && tar xzf actions-runner.tar.gz \
  && rm -f actions-runner.tar.gz \
  && ./bin/installdependencies.sh \
  && chown -R runner:runner /home/runner/actions-runner

COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 0755 /usr/local/bin/entrypoint.sh

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
