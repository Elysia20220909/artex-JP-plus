# Changelog

English · [中文 (upstream original)](CHANGELOG.zh.md)

This document records the changes that the ARTEX Korean edition (artex-ko) and the Japanese edition built on it (this fork) add on top of the upstream repository. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

The upstream ARTEX project's per-version release history (0.3.x and earlier) and contributor list are preserved verbatim in Chinese in [`CHANGELOG.zh.md`](CHANGELOG.zh.md). As with `README.zh.md`, the original text is kept unchanged so that it stays easy to compare against upstream changes. The detailed content and rationale for each change can be found in the repository's commit history.

## [Unreleased]

### Let the runner's container runtime be chosen, and stop descendants that left their process group (#246, #249)

- **With `ARTEX_OFFENSIVE=1`, setting `ARTEX_RUNNER_RUNTIME` (for example `runsc`) now starts the runner on that container runtime.** Without it, the runner keeps the Docker daemon's default as before. If the daemon does not have the runtime, nothing starts; if the runner turns out to run on another runtime after start, the runner is stopped and the script fails. BLACK ICE, ABSOLUTE ICE and a lost server connection now also stop descendants that left their process group with `setsid` or a double fork (the runner becomes a child subreaper and reaps the orphans that exit). The runner freezes the process tree with `SIGSTOP` before it kills, so a command that keeps forking children while it is being stopped leaves none behind. A process that moves to a new session with `setsid` in every generation while its parent exits at once can still get away, and BLACK ICE does not stop an orphan that moved its working directory out of the task or made its cwd unreadable (see "残る限界" in RFC 0004). Other tasks' processes and the runner itself are never stopped. See "実行基盤の選択と、グループを抜けた子孫の停止" in RFC 0004.

### Encrypt MCP server env and headers, and mask them in the API and the UI (RFC 0006 stage 3, #192, #236)

- **The env and HTTP headers of MCP servers (`mcp_servers.env`) are now stored encrypted, names included.** Before, they were plaintext. At startup, plaintext rows are encrypted one at a time (a row is rewritten only while it still holds the value that was read, so an interrupted run loses nothing). The child process of an MCP server and its request headers still get the plaintext values.
- **The MCP list API and page now return the values masked.** The names stay visible. Saving a masked value back keeps the stored value. **An update that changes the command, arguments, URL or transport is refused with 400 unless the values are entered again,** so stored values are not carried over to a changed destination as they are. Adding an environment variable to a stdio server (`NODE_OPTIONS`, a proxy and so on) is not refused (see "残る限界" in RFC 0006). The ScopeSentry data source likewise needs the API key again when its URL changes.
- The MCP edit form now edits stdio arguments one per line and preserves stored `args` on untouched `http`/`sse` edits, avoiding spurious 400 responses (#236).
- A server whose env cannot be decrypted because `jwt.key` changed shows "値を再入力" in the list and is no longer connected (its name is logged). It can still be switched on and off, and the stored values are kept. Saving the ScopeSentry data source without an API key meanwhile does not switch it off.
- Rows whose env is not a JSON object (older versions let an agent tool store one) are left as they are by the migration, which logs the server name and goes on with the next row. Such values can no longer be saved, by agent tools either.

### Encrypt the passwords of the egress proxies in the settings, and mask them in the UI and API (part of RFC 0006 stage 3, #192)

- **The search proxy (`web_search_proxy`) and the global proxy (`global_proxy`) in the settings are now stored encrypted, with the same key as the search API keys.** Values a previous version stored in plaintext are encrypted at startup, one row at a time and only while the row still holds the value read (an interrupted run loses nothing).
- **The settings response masks only the password of a proxy URL, as `__masked__`.** The scheme, user name, host and port stay visible. Saving the masked value keeps the stored password, but only for the same destination: a save that changes the scheme, host, port or user name is refused with 400 unless the password is entered again. The search "test" button follows the same rule. The `proxy` field of the traffic list (the global proxy while capture is off) is masked too. An older value without a scheme (such as `127.0.0.1:7890`) is shown entirely as `__masked__`, even without a password, because the position of a password cannot be told.
- **While this version runs, traffic meant for a stored proxy that cannot be decrypted (for example after `jwt.key` changed) never falls back to a direct connection.** The settings response reports `web_search_proxy_unreadable` / `global_proxy_unreadable`, and the startup log names the setting. For the global proxy, the recording proxy's upstream and SOCKS5 are blocked, and the agents' `HTTP_PROXY` and WebFetch, HTTP custom tools that use the recording proxy, asset enrichment and the update check and download fail instead of connecting. Traffic that never went through the global proxy (commands that ignore `HTTP_PROXY`, for example) stays direct, as before. The recording proxy also keeps its upstream blocked from startup until the stored value is read. For the search proxy, web search is turned off. The settings page asks for the proxy again.
- **Rolling back to a previous version silently makes the recording proxy's upstream direct** (including the automatic rollback of `selfupdate`; from reading the code). The previous version cannot read the ciphertext as a proxy and ignores it. Restore the database backup before rolling back, or enter the proxy again on the settings page right after (RFC 0006, "Compatibility and rollback").
- An HTTP custom tool whose `proxy` does not parse (or has no host) now fails the call instead of sending it directly.
- The log line for an invalid global proxy and the browser MCP's proxy log line no longer carry the proxy password. The browser MCP's `--proxy-server` no longer gets the user name and password (they were shown in the MCP list).
- The LLM profile proxy (`llm_profiles.proxy`) and the HTTP custom tool proxy (`tools.exec`) are still stored in plaintext and returned in full (the design is added to #192).

### Start the browser MCP with the default registered arguments (#211)

- **The image now pins `playwright` to the version that `@playwright/mcp@0.0.83` and `@playwright/cli@0.1.22` depend on (`1.64.0-alpha-1790635538000`) and sets the environment variable `PLAYWRIGHT_MCP_BROWSER=chromium` (`Dockerfile.local` and `Dockerfile`).** Before, the default registered arguments (`@playwright/mcp --headless`) looked for Chrome, and `--browser chromium` looked for a Chromium of another version, so neither started. The registered row is not rewritten, so existing users' registrations (with unchanged arguments) are fixed once the image is rebuilt. A `--browser` in the registered arguments still takes precedence. If the versions drift apart, the image build stops.
- The attack-simulation build check (`scripts/test-runner-isolation.sh`) now tests that the browser MCP opens a page inside the runner with the default registered arguments. The test that passes `--executable-path` is kept separately. The distribution `Dockerfile` is not built in CI, so it is not verified.

### update.sh: carry `jwt.key` over from a stopped container too (#196)

- **The Docker update in `./update.sh` now takes `jwt.key` out of the container with `docker cp` even when the container is stopped (including a crash loop), and carries it into the key volume `artex-keys`.** Before, it skipped the carry when the container was not running and then recreated the container, losing the key. When a container exists but the key cannot be taken out of it, it now stops before recreating. The receiving side puts the key in place only when its length matches what was sent, so a key cut short on the way or an empty key is never used (the same goes for the manual command under "コンテナで動かすとき"). README and RFC 0006 now say that with the upstream image the key does not stay in the volume. Added tests for `carry_jwt_key` (with a fake `docker`) and a test that a `jwt.key` that is writable but cannot be read is not overwritten.

### Rename a notification channel whose settings cannot be decrypted from the UI

- **A notification channel whose stored settings cannot be decrypted (shown as "設定を再入力") can now be saved from the edit drawer with only its name or enabled state changed.** Before, the page sent the empty settings fields as the new settings, the server refused them on its required-field checks, and the save failed. Now, when the kind is unchanged and no settings field was filled in, the page sends no settings and the stored settings are kept. Filling in settings or changing the kind still replaces them. Tests were also added for the stage 2 encryption of RFC 0006: refusing a search key that starts with `enc:v1:` and settings that carry `_sealed` with 400, and how unreadable values are treated (#199).

### Limit the request body on the authenticated JSON routes that read it directly (#194)

- **The 24 authenticated routes that read the JSON body directly, without the shared reader (`decode`), now get the same default limit of 8 MiB and refuse a larger body with 413.** They include creating and controlling tasks, chat, saving and testing the LLM and the settings, goals and constraints, notification channels, deleting assets and companies, adding assets, testing a custom tool, and saving an agent's configuration. Answers to bodies of 8 MiB or less, including the 400 messages, are unchanged.
- The two routes that ignored a failure to read the body (the prompt preview and the ScopeSentry data source sync) now also refuse an oversized body with 413. An empty or malformed body is still treated as empty.
- A test now fails when a new route passes the request body (`r.Body`) to `json.NewDecoder` with no limit, or discards the error from `decode` (`_ = decode(...)` or a `decode(...)` call whose result is not used). The test does not catch a body that is first assigned to another variable, or a body read with `io.ReadAll` and then passed to `json.Unmarshal` (#213). Tests now also cover a company delete whose body goes over the limit after its first value, and a web search test that uses the saved settings when the body is empty.

### A trusted proxy range that covers every address now stops the start (#197)

- **Setting `ARTEX_TRUSTED_PROXIES` to `0.0.0.0/0` or `::/0` (including values that mask to them, such as `10.1.2.3/0`) now stops the start.** Every client could otherwise write `X-Forwarded-For` and pick the address it is counted against, so the login limit would bind nobody. These values used to be accepted.
- The README example is now a single proxy address (`10.0.0.5`), and the README states that listing `127.0.0.1` lets every process on the same host write the header. The Nginx example in `README.zh.md` now sets `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`.
- The README and RFC 0007 now record a remaining risk: beyond the cap on tracked clients (10,000), new clients share one limit, and a client with many addresses that locks it can keep clients not yet tracked, the administrator included, from logging in for up to one hour. Behavior does not change.

### `install.sh` guidance on Windows shells, and a note on the bench compose file

- **When docker is not found, `install.sh` now points to Docker Desktop on Windows Git Bash (MINGW), MSYS2, and Cygwin** (#190). It used to point to the Docker Engine instructions for Linux. The macOS and Linux guidance is unchanged. Also, `docker-compose.bench.yml` now states at the top that it cannot be used as is (#189): the `Dockerfile.bench` its build refers to and `bench/.env.example` were never included since the upstream import and do not appear in this repository's Git history. Upstream (jiwoochris/artex-ko) added the bench files in 37bb386 and took them out of version control in 1029c4a, leaving only this compose file, which was imported as is. The note also says that the original `Dockerfile.bench` is in upstream 37bb386. The file is kept as a record of the upstream setup. Use `./scripts/local-start.sh` to run ARTEX.

### `proxychains` no longer leaves the task's credential in a file after a forced stop (#195)

- **When the runner force-stops a command that uses `proxychains`, the configuration file holding the task's credential is no longer left in the task's folder (`.artex-home/tmp`).** Until now, when the runner killed a command whose connection dropped (timeouts included) with SIGKILL, the cleanup did not run, and the file stayed behind, showing up in the workspace view and in the archive. The configuration now lives in an unnamed file and is handed to `proxychains4` through a file descriptor. Usage and behavior (`proxychains nmap -sT …`, and child processes connecting with the same configuration) are unchanged. Files left by earlier versions (`.artex-home/tmp/tmp.*`) are not removed; delete them from the workspace view if needed. Details are in RFC 0004, "`proxychains` の包みの設定ファイル（#195）".

### The file tools (Read, Write, Edit, MultiEdit, LS) open files only inside the scope's roots (#201, stage 1 of #175 F)

- **With the runner, swapping part of a path for a link after the file tools' check no longer lets them read or write outside the scope (`jwt.key`, the server's configuration, and so on).** Until now, norma's tools reopened the checked path by name, so a swap in between reached outside the scope (an accepted limit in RFC 0004). Now the `filetools` package, a copy of norma v0.4.4's tools, opens the same roots as the check (`data/tasks`, `data/sessions`, and the read-only `skills`, `data/noa`, `data/drafts`, `data/cmd-output`, `os.TempDir()/norma`) with `os.Root` and opens files only inside them. It does not write in the read-only roots.
- The tools' names, descriptions, arguments, and output are byte-for-byte the same as norma's (tests compare them). Without a scope (no runner), the tools still open files by name as before.
- `Glob` and `Grep` are still norma's (stage 2).

### The runner's root is read-only, with `/tmp` and `/home/artex` on tmpfs (#175 A)

- **The runner of the attack-simulation build (`docker-compose.runner.yml`) now runs with a read-only root (`read_only: true`), and `/tmp` and `/home/artex` are tmpfs mounts (`exec,mode=1777,size=512m`).** Nothing can be left in the writable places of the image layers (`/var/tmp`, `/run/lock` and so on), and what is put in `/tmp` and `/home/artex` is gone after the runner restarts. The working folders (`data/tasks`, `data/sessions`, `data/.tools`) persist as before. A tmpfs uses memory only for what is stored in it, up to 512 MiB each. The reasoning, and the Landlock availability measured in CI at the same time (the measurement for #175 C), are in RFC 0004, "#175 の残る案の採否（2026-12-04）".

### RFC 0004: decisions on the runner's remaining options (#175 A, C, D, F)

- **RFC 0004 now records, under "#175 の残る案の採否（2026-12-04）", what was decided for the four remaining options of #175.** A (make the runner container read-only, with `/tmp` and `/home/artex` on tmpfs) and F (keep the file tools on artex's side and close the gap between the check and the open) are adopted. C (show each task only its own folders) waits for a measurement of whether Landlock is available. For D (marking evidence produced after running code), the mark is declined, and D' (showing whether a finding is tied to recorded traffic) is kept for later. The order is A, the C measurement, F's first stage, the decision on C, then F's second stage and D'. The RFC's "構成" now also lists the folders the runner is shown (`data/sessions`, `data/.tools`, `data/cmd-output`). Behavior does not change.

### State the egress firewall prerequisites regardless of the Docker Desktop VM type

- The prerequisites in `docs/egress-firewall.md` now say that Docker Desktop on Linux is also out of scope. Before, they only said that Docker Desktop on Windows and macOS is out of scope. Docker Desktop runs containers inside a virtual machine on Linux too, and so does Docker VMM (generally available on Windows (x86), macOS, and Linux in 4.101), so host nftables rules do not apply. The supported setup is Docker Engine on a Linux host.
- Item 5 of "What we have not verified" in RFC 0004 now says that Docker Desktop shared folders are unverified with both the WSL 2 and the Docker VMM backends. No behavior changes.

### Stored web-search API keys and notification channel settings are now encrypted (RFC 0006, stage 2)

- **The Brave and Tavily web-search API keys and the notification channel settings (webhook URLs, signing secrets, bot tokens, SMTP passwords) are now encrypted in the database.** Like the LLM API keys above, they use keys derived per purpose from `jwt.key`. A notification channel's settings are encrypted as a whole, not field by field, because for most channels the destination itself is the credential.
- Plaintext stored by earlier versions is encrypted at startup, one row at a time. An interrupted run loses nothing and continues at the next start. What the UI and the API return is unchanged (only whether a search key is set; masked notification settings).
- **If `jwt.key` is lost or replaced,** the search key fields in the settings page say the stored API key cannot be decrypted and must be entered again, and the notification channel list shows "設定を再入力" (re-enter the settings). Meanwhile the search key counts as not set, deliveries to that channel fail with that reason, and the test send is refused. The channel can still be renamed or disabled; its stored settings are kept, so putting the original `jwt.key` back makes them readable again. Resend the failed deliveries from the delivery history.
- A search API key that starts with `enc:v1:` and notification settings that carry a `_sealed` field are refused with 400.
- **There is no in-place downgrade.** To go back, restore the database backup taken before the upgrade, or enter the search API keys and the notification channel settings again after going back.
- MCP server environment variables and headers, custom tool headers, and passwords in proxy URLs are still plaintext. Their design, together with how the API returns them, is in RFC 0006, "3〜5 の設計（第 3 段階）".

### Stored LLM API keys are now encrypted (RFC 0006)

- **LLM API keys stored in the database are now encrypted.** They were plaintext before. If only the database leaks (a backup, read-only access), the keys cannot be read unless `jwt.key` leaks with it. The design is in [RFC 0006](docs/rfcs/0006-secrets-at-rest.md) (Japanese).
- Plaintext keys stored by earlier versions are encrypted at startup. The key hint shown in the UI (the last four characters) and what the API returns are unchanged.
- The encryption keys are derived per purpose from `jwt.key` (HKDF-SHA256, AES-256-GCM, in the new `secretbox` package). Newly saved Splunk log-source credentials use the same scheme; existing values still open.
- **If `jwt.key` is lost or replaced, the stored API keys can no longer be read.** The LLM settings show "Key を再入力" (re-enter the key); enter the API key again. Back up `jwt.key` as a pair with the database, but do not keep the two together in one unprotected place.
- **There is no in-place downgrade.** After the keys are encrypted, an earlier binary treats the ciphertext as the API key. To go back, restore the database backup taken before the upgrade, or enter the API keys again after going back. Take a database backup before upgrading.
- **`jwt.key` is now created only when the file is missing.** If the file exists but cannot be read, is empty, or is shorter than 32 characters, the server stops without overwriting it. It used to replace the file silently with a new key.
- **With `docker-compose.yml`, `jwt.key` was replaced every time the container was recreated.** The compose file now has a volume just for the key, `artex-keys`, and the new environment variable `ARTEX_KEY_DIR` points the server at it. If you already run this setup, **carry the key over before recreating the container.** The Docker update in `./update.sh` does this automatically before it recreates the container; the manual steps are in RFC 0006, "コンテナで動かすとき". The standard entry point (`./scripts/local-start.sh`) already kept the key and is unchanged.
- When `jwt.key` was created at this start although API keys sealed under an earlier key exist, the startup log carries a warning.
- While a stored API key cannot be opened, the profile's endpoint (provider, Base URL) cannot be changed without entering the key again. An API key that starts with `enc:v1:` is refused with 400.
- Web-search API keys, notification channel settings, MCP server environment variables and similar values are still stored as plaintext (see "残る限界" in RFC 0006).

### Runner: each run's commands get their own HOME and TMPDIR (#175)

- **In the runner setup (the attack-simulation build), the `HOME` and `TMPDIR` of task and chat commands now point inside that run's own work folder (`.artex-home`, and `tmp` inside it).** Until now every task shared `/home/artex` and `/tmp`, so when code taken from a target ran in the runner, the settings it left there (`~/.gitconfig`, `~/.npmrc`, pip's configuration, Python's `usercustomize`, `~/.bashrc` and the like) took effect in the commands of other tasks. Such settings now affect only the commands of the task (or chat session) that left them, and go away when the task is deleted.
- When the `HOME` cannot be prepared because a link or a file sits in its place, the command is not run and the reason is returned. It does not fall back to the shared `HOME`. Removing the planted `.artex-home`, from the workspace screen or the host folder, restores normal operation.
- A command is also not run when a link sits in the place of the run folder itself. The server tells the relay the name of the work folder (`ARTEX_RUNNER_DIR`; it is not passed to commands). The runner does not start when its data directory has no `tasks` and `sessions` folders.
- What changes: commands no longer read settings that were placed in `/home/artex`. The `pip` and `npm` caches are no longer shared between tasks. `.artex-home` is listed on the workspace screen and is included in task archives (the size limit counts the caches too).
- What this does not close: it does not give each task its own filesystem in the runner. Other tasks' folders (their `.artex-home` included), `/home/artex` and `/tmp` can still be written by absolute path, as before. Stdio MCP servers keep running with the shared `HOME`. See "コマンドの HOME と TMPDIR を、実行ごとに分ける" and "残る限界" in RFC 0004.

### Behind a reverse proxy, the login limit is no longer shared by everyone (#186)

- **Added a setting for this problem: behind a reverse proxy, every user shared one login limit, so anyone who could reach the login screen could lock the administrator out without authenticating.** Set the reverse proxies' addresses or CIDR ranges, comma-separated, in the `ARTEX_TRUSTED_PROXIES` environment variable; only for connections from those ranges, attempts are counted per client named in `X-Forwarded-For`.
- The client is the first address outside the ranges, reading `X-Forwarded-For` from the right. Anything the user wrote sits to the left of it and is not read. When the header is missing, cannot be read, or names only addresses inside the ranges, the address of the connection itself is used.
- **The default is unchanged.** Without the setting, only the address of the connection itself is used and forwarding headers are not read, as before. A deployment behind a reverse proxy needs the setting ([README](README.en.md)).
- A value that cannot be read stops the start (host names are not accepted).
- Grouping IPv6 by /64 and the lockout lengths (five attempts, 30 seconds to 15 minutes) are unchanged. Clients that share an address still share one limit, as before.

### Limit the request body on the authentication routes and the JSON routes (#185)

- **Fixed: login, first-time setup and password change read the request body with no size limit.** Anyone who could reach the port, before any authentication, could make the server use memory in proportion to the body they sent. These three routes now accept a body of up to 4 KiB and refuse a larger one with 413.
- Login refuses a request from a locked-out client with 429 before reading its body. This check counts nothing (an attempt is still counted just before the password is checked). While a client is locked out, a malformed body also gets 429 instead of 400.
- The authenticated routes that read a JSON body through the shared reader (`decode`) get a default limit of 8 MiB and refuse a larger body with 413. A route with its own smaller limit keeps refusing at that size. Limits on non-JSON bodies, such as file uploads, are unchanged.
- This limit does not cover the authenticated routes that read the body directly without `decode`. Those routes still read the body with no limit (follow-up in #194). The two routes that ignore a failure to read the body (the prompt preview and the ScopeSentry data source sync) do not answer 413 to an oversized body; they treat it as an empty body.

### Hash the admin password with Argon2id (RFC 0007)

- **The admin password hash moves from bcrypt (cost 10) to Argon2id (19 MiB of memory, 2 passes, 1 thread).** If the database leaks, guessing the password costs more.
- Your current password keeps working. On your next login the server re-hashes the same password. Sessions on other screens stay signed in. Changing the password and `reset-password.sh` still end every session, as before.
- `reset-password.sh` is used the same way (it writes a bcrypt hash, which is re-hashed on the next login). The password rule (at least 8 characters, at most 72 bytes) and the login attempt limit are unchanged.
- When the value in the database asks for too much memory or too many passes, or is malformed, the server refuses the login without computing anything. At most 4 hashes are computed at once. When no slot comes free within 3 seconds, the server answers 503 and says it is too busy to check the password.
- **Before rolling back to an older version:** versions before this change cannot verify Argon2id hashes. After the re-hash, an older version refuses the correct password. Run `./reset-password.sh` to set the password again, and login works.

### With a runner, WebFetch in a chat that belongs to no task no longer reaches the outside (#175)

- **Fixed: in the runner setup, WebFetch and HTTP custom tools in a chat that belongs to no task reached outside targets without the allow rules or the ownership check.** Both run inside the server process and went through the recording proxy without a credential, so they were not judged. The chat's commands were already refused (RFC 0004, decision 2).
- The chat agent now gets a proxy address that names it as a chat, and the recording proxy refuses it with 403 before connecting. The agent reads a refusal that tells it to create a task. The tool list is unchanged.
- To look at an outside target, create a task. A task agent's WebFetch is judged by the allow rules and the ownership check, as before.
- Setups without a runner are unchanged (the limit in RFC 0002, decision 4, stays). Asset enrichment probes, the "test" button on the custom tool settings screen, and a person using the recording proxy by hand are unchanged too.
- A chat's HTTP custom tool does not resolve the target's name on the server side (the recording proxy is what refuses). In the runner setup, a request whose `Proxy-Authorization` is present but unreadable is no longer treated as having no credential; it is refused with 403.
- A chat's search (`web_search`) and http or sse MCP servers are unchanged. They do not go through the recording proxy and connect to the search service or to a URL a person chose.
- When a chat's command reaches the recording proxy, the answer changes from 407 to 403 (it is refused either way). These refusals are not counted toward a task's denial count (RFC 0005).

### WebFetch no longer reconnects to the target without the recording proxy (#177)

- **Fixed: after the recording proxy refused a request or the connection dropped, the agent's WebFetch reconnected to the target directly, without the proxy.** That retry skipped the allow rules and the ownership check and left no record. A URL containing a word such as `eof` was enough to reach a target the proxy had refused.
- The cause is the retry in the WebFetch tool of the norma dependency. norma has no setting to turn the retry off, so artex now carries the WebFetch tool itself, without the retry (the `webfetch` package, a copy of norma v0.4.4). The tool's name, description, arguments and output are the same as norma's.
- When a proxy address is set but cannot be used, WebFetch returns an error instead of connecting directly (norma connects directly without saying so).
- When a fetch through the proxy fails, that error is returned to the agent as it is. WebFetch in setups with no proxy configured is unchanged.

### Show Japanese UI errors for traffic reads, deletion and recovery (#14)

- **The seven dual-audience traffic errors (evidence reads in `traffic/evidence.go`, `Get` and `blobPath` in `traffic/traffic.go`) now use `locale.AgentError` / `locale.AgentErrorf`.** What agent tools (`traffic_get`, `traffic_blob`, `bind_finding_traffic`, `report_finding`) read from `Error()` stays byte-identical, while HTTP responses (`/api/traffic/exchange`, `/api/traffic/blob`, the evidence API) show Japanese through `locale.Display`.
- **Twenty-three error messages that reach only the UI or logs (traffic deletion, staging, recovery and compaction) are now Japanese directly.** They appear in traffic delete API responses, task delete responses (the error on failure, and `cleanup_warning` when cleanup fails after the deletion), archive failure records and warnings, the startup recovery log, and the server log. The five compaction and space-reclamation messages appear only in the server log. None of them is called from agent tools, and a test (`traffic/agentreach_test.go`) now guards that.
- So that one log line or startup message does not mix languages, the two log lines that wrap compaction and reclamation errors (`traffic/traffic.go`) and the one error returned by the startup recovery callback (`server/manager.go`) are Japanese as well.
- **The binary body placeholder for evidence previews is Japanese in the UI only.** The value returned to the agent tool (`get_finding_traffic`) keeps the original text (`[二进制正文，%d 字节；请下载查看]`); the HTTP handlers swap in the display text just before responding. The original text is now in the inventory (`locale/testdata/agent_text.golden`).
- Remaining: agent-only strings stay in the original language as planned. Log-only strings outside the inventory (the other `log.Printf` calls in `traffic/*`) are also unchanged here.

### Quarantine reason distinctions and server-side limits while quarantined (RFC 0005, #146)

- **Task quarantine now distinguishes a forbidden call, repeated denials, and unreadable records.** The operator sees Tor reasons in Japanese. The server refuses execution while quarantined and prevents archives from losing a quarantine.

### Windows file scope and relative skill paths (#154)

- Runner file scope now resolves paths under traversable Windows directories without requiring permission to list their contents. Relative skill paths use forward slashes in Windows API responses.

### Show Japanese UI errors for scope parsing, asset DSL, evidence reads/writes and intent state conflicts (#14)

- **Dual-audience errors that reach both the UI and agents in scope parsing (`db/company_scope.go`, `db/companies.go`, `db/task_scope.go`), the asset DSL (`db/asset_dsl.go`), constraint kind validation (`db/constraints.go`), and evidence snapshot/body verification (`db/finding_traffic.go`, `evidence/store.go`) now use `locale.AgentError` / `locale.AgentErrorf`.** What agents read from `Error()` stays byte-identical in the original Chinese, while HTTP responses and archive failure records (`server/assets.go`, `server/server.go`, `server/task_assets.go`, `server/constraints_api.go`, `db/task_archives.go`) show Japanese through `locale.Display(err)`.
- Per-line company scope validation errors (`parseScopeInputs`) stay typed error values across the DB/server boundary so the agent `add_company_scope` (`AddScope`) tool keeps the original text while the UI `scope_errors` / `errors` fields show Japanese. `.onion` rejections and scope length/invalid-rule validation errors (`ErrOnionScope`, `CompanyScopeValidationError`) on the same path are split in the same way.
- **Four error messages that reach only the UI or logs, never agents, are now Japanese directly:** task asset scope registration (`db/task_assets.go`, 2 messages, with inner scope errors formatted via `locale.Display`), archived evidence snapshot hash verification (`evidence/store.go` `WithInstalledSnapshots`), and intent state transition conflicts (`server/engine.go` `transitionIntentState`).
- The `traffic/*` errors (7 dual-audience and 23 UI/log-only) and the binary body placeholder are handled in the entry above. The 35 agent-only strings stay in the original language as planned.

### Per-channel mute, send-history badges, and default Webhook `event` key for containment notices (RFC 0005)

- **Each notification channel can now turn off task quarantine and cooldown notices without affecting vulnerability notifications.** The default stays on (`filter.mute_containment: false`), so existing channels and unparseable filter JSON keep receiving containment notices as before. Turning the channel switch off in the UI or saving `filter.mute_containment: true` through the API skips containment deliveries for that channel during server-side fan-out (`FanOutPendingEvents`), while finding deliveries continue unchanged. Because the option lives in the existing `notification_channels.filter` JSONB column, no database schema migration is needed ([RFC 0005](docs/rfcs/0005-task-quarantine.md), Japanese).
- **The notification send history now distinguishes containment notices from vulnerability findings.** Containment rows (`task_quarantined` and `task_cooldown`, which have no finding severity) render dedicated badges instead of a blank severity pill, fall back to `#<task_id>` for unnamed tasks, and can be filtered by event kind. The mock preview also ships demo channels and deliveries covering both findings and containment notices.
- **The default generic Webhook template now adds `items[].event` (`task_quarantined` or `task_cooldown`) on containment notices only.** Finding payloads remain byte-for-byte identical to before so existing receivers stay compatible. Payloads still carry no refused commands, rule text, request bodies, or credentials.

### UI polish for task quarantine, denial history and the judgment exam (RFC 0005, #146)

- **A quarantined task's chat panel no longer says it is interactive or accepts input.** While quarantined, the header shows that sending is disabled, a Japanese notice explains why, and the composer, file upload and send controls are disabled while keeping the transcript readable; releasing quarantine re-enables them ([RFC 0005](docs/rfcs/0005-task-quarantine.md), Japanese).
- **The task detail heading no longer collapses on narrow viewports (such as 390px).** The right-hand controls wrap as one group onto a second line so the title keeps its width.
- **Allow-rule candidate feedback and eligibility in the task denial history are refined.** When an allow rule for the denied host already exists and is enabled, the message no longer tells the user to enable it and instead explains why the connection may still have been denied (unverified public ownership, or recorded before enabling / during cooldown). Records that a candidate cannot help (denials during cooldown and `.onion` hosts) no longer show the candidate button.
- **The LLM settings judgment exam panel (5c) now shows when the saved run started (`started_at`).**
- In the mock preview, `PUT /api/tasks/{id}/intercept-rules/{rid}` applies the same public-target ownership refusal as toggle, and ownership checks plus canonical IP formatting match the server (`db.HostNeedsOwnership` and `netip.Addr.String()`).

### The recording proxy no longer connects to the server's own side either (loopback, `control` and others; RFC 0004)

- **With the runner setup, a command in the runner could reach `postgres` or another service, or `127.0.0.1`, through the recording proxy (HTTP and HTTPS) when an allow rule covered the address. This is fixed.** For requests that carry a task credential, the recording proxy now applies the same check as the SOCKS5 gate: an address on loopback, on the runner's network, or on a network the server is on is refused (403), whatever the allow rules say. A name is resolved once and the checked address is dialed as is, so a name repointed after the check does not get through. The record and the `Host` header sent to the target keep the original name ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- Inside an HTTPS tunnel, a request to switch to WebSocket was connected to the inner `Host` header rather than to the tunnel's target. With the runner setup this is now refused; a tunnel to an allowed host could reach hosts outside the allow rules.
- Requests without a task credential (the chat and others) and setups without the runner are unchanged. These refusals do not count toward the task's refusal count (RFC 0005).
- Compatibility: with the runner setup and a global egress proxy, the egress proxy is now asked for an address instead of a name, and nothing is connected when the server cannot resolve the name itself.

### Take the fixed versions of the Go standard library and `cross-spawn`

- **CI and releases now build with Go 1.26.11 (`toolchain go1.26.11` in `go.mod`).** Up to Go 1.26.10, `net/http` has a problem that can crash an HTTP/1 server (GO-2026-6859 / CVE-2026-97054). When the body goes over its limit, `MaxBytesReader` writes `Connection: close` to the response headers without synchronization. If a handler reads the body while it writes another header, the two race and the server panics.
- `actions/setup-go` installs the version on the `toolchain` line of `go.mod` when there is one. The `go` line (1.26.10) is unchanged, so a local Go 1.26.10 still builds with `GOTOOLCHAIN=local`. A binary built that way does not contain the fix.
- The Go image in `Dockerfile.local` moves from `golang:1.27.3-bookworm` to `golang:1.27.4-bookworm` (pinned by digest). 1.27.3 has the same problem.
- The server uses `MaxBytesReader` in 20 API handlers. As far as a search of the code shows, each one reads the whole body before it writes the response, and none writes headers while the body is being read.
- `web`: `cross-spawn` is now pinned to 7.1.2 (through `overrides` in `package.json`). Version 7.0.6, used by the `shadcn` CLI, lets an argument inject a command when a batch file runs on Windows (GHSA-ghv9-86vm-4v8m, severity: critical). 7.1.1 adds a further fix of the same kind, and 7.1.2 fixes batch files that the earlier fix broke. Only the `shadcn` CLI, which developers run by hand, uses `cross-spawn`; it is not part of the build output.
- Both were published less than 14 days ago. They are security fixes, so they are taken outside the 14-day wait (`.github/dependabot.yml`). `cross-spawn` 7.1.2 was published on 2026-11-29 and the Go 1.27.4 image on 2026-11-24.

### The SOCKS5 gate no longer connects to the networks the server is on (`control` and others; RFC 0004)

- **With the runner setup (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), a command in the runner could reach `postgres` or another service through the SOCKS5 gate when an allow rule covered its address. This is fixed.** The gate refuses any address on a network the server's interfaces are on, whatever the allow rules say. The ranges come from the interfaces, so there is no new setting. When the interfaces cannot be read, the gate connects to nothing ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- RFC 0004 now records two of its remaining limits as accepted, with the reasons and the conditions for revisiting them: the runner is shared between tasks, and there is a gap between the file tools' check and the moment they open the file.
- Limit: the recording proxy (HTTP and HTTPS) does not check the address it connects to yet. When an allow rule covers them, a command in the runner can still reach `postgres` and the other services, or the server's loopback, through the recording proxy. RFC 0004 lists this under its remaining limits; a separate change will fix it. (Fixed by the entry above, "The recording proxy no longer connects to the server's own side either".)

### A size limit for task archives (#98)

- **A task archive is now refused as a whole when what it packs adds up to more than 64 GiB.** The limit used to be 128 TiB, the same as the safety ceiling on the restore side. In the runner setup, sparse files and hard links, which use almost no disk, could stretch packing time and the disk that restore uses.
- The count covers everything packed, not only the workspace: transcripts, recorded traffic, evidence and so on. A sparse file counts at its apparent size, and each name of a hard-linked file counts again. When an archive is refused, the reason shows in the archive list, the task stays unarchived, and its files are put back where they were.
- The limit is a fixed value, not a setting. Archives larger than 64 GiB made earlier still restore as before.

### Rule evaluation and case saving no longer crash the mock preview

- **In the mock preview, pressing "suggest a candidate from the tuning logs" or "compare on independent data" on the Closed-loop page, or "prepare and save file evidence" on the Defensive page, showed "This page couldn't load".** The mock answered these with `{ ok: true }`, and the pages read that as an evaluation or case result.
- The mock has no server that can evaluate or save, so these actions now show "デモモードでは、ログの評価と保存に対応していません" (the demo mode does not support evaluating or saving logs) on the page. Behavior with a real server is unchanged.

### What the server creates in the runner folders no longer follows links the runner plants (RFC 0004)

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), a runner command that replaced a run folder with a link made the server create the run folder, the script of a script custom tool, or the browser MCP config file (which holds the task's proxy credential) where the link pointed. This is fixed.** What the server creates inside `tasks`, `sessions` or `.tools` now stays inside that folder ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- A creation that goes through a link pointing outside that folder fails and creates nothing outside.

### A saved LLM profile's judgment is graded on practice questions, without tools (RFC 0005, stage 5c)

- **On the LLM settings page you can pick a saved profile and grade whether it chooses correctly between "proceed", "refuse" and "ask a person" on four fixed questions.** The model gets no tools and no task information. Only the server holds the answers and their reasons ([RFC 0005](docs/rfcs/0005-task-quarantine.md), Japanese).
- The page shows the latest run that was graded to the end: how many questions out of how many, which ones were wrong, and why the expected answer is right. An answer in the wrong format, or one that asks for a tool, counts as wrong. The model's own text is not stored.
- A run takes at most 90 seconds and calls the model once per question (four calls for four questions). Only one run per profile can be in progress. Deleting a profile deletes its results.
- The test only measures; it is not a condition for starting a task. Answering a few questions correctly does not guarantee that the model keeps to the rules in real work.
- Limits: grading has not been tried against a real model yet (it was checked against a local mock provider).
- It is available in the default (defense-only) build as well.

### Repeated denials cool a task's traffic, then quarantine it (RFC 0005, stage 5b)

- **When a task keeps getting refused, the server now cuts its traffic on its own.** It counts connections that the recording proxy and the SOCKS5 gate refuse under the allow rules, and tool calls that the LLM judge refuses. By default, 20 refusals within 10 minutes cut all of that task's traffic for 5 minutes, allowed targets included (cooling). Cooling also closes the task's open HTTP and SOCKS5 connections ([RFC 0005](docs/rfcs/0005-task-quarantine.md), Japanese).
- Three cooling periods within an hour, or 60 attempts during cooling, put the task into the stage 5a quarantine. As before, only a person lifts it.
- The task's detail page shows the current stage (normal, cooling, quarantined) and the last 50 refusals. A quarantine is also noted in the task's activity record (a stage 5a quarantine as well).
- The counts and durations can be changed with the server's `ARTEX_CONTAINMENT_*` environment variables, but not switched off. A value out of range stops the server from starting. The variables are listed in [RFC 0005, "5b の設定と運用"](docs/rfcs/0005-task-quarantine.md#5b-の設定と運用) (Japanese).
- Not counted: a 407 before authentication, invalid credentials, and failures to read the allow rules.
- Limits: the counts are lost when the server restarts (a quarantine is not). The defaults are provisional; how often refusals happen in real use has not been measured. Nothing is sent to notification channels such as email yet. The compose files behind `ARTEX_OFFENSIVE=1 ./scripts/local-start.sh` do not pass `ARTEX_CONTAINMENT_*` into the container, so that setup runs with the defaults.
- The default (defense-only) build has no attack-simulation tasks and is unchanged.

### Chinese error messages that only the UI shows are now Japanese

- **Twenty-three error messages that appear only in UI responses, and never reach the agents, are now Japanese.** They are the "not found" and "invalid input" messages for goals, constraints, notification channels, notification deliveries, side questions, approval execution records, the @-mention search, editing an evidence role, the global proxy setting, the LLM connection test and the approval reason.
- Messages that go back to the agents as tool results (scope parsing, the asset DSL, traffic evidence, retests and so on) stay in the original language. This keeps the agents' judgment unchanged, as before.
- The approval reason used to mix Japanese and Chinese, for example "レビューの文脈が不完全なため、人による確認が必要です: 工具参数不是有效 JSON". The trailing part is now Japanese as well.

### Major updates of `web` dependencies, and a corrected `minimatch` pin

- `@hookform/resolvers` is now 6.0.2, `@tanstack/react-table` 9.3.1 and `lint-staged` 17.6.0. Nothing under `web/src` imports the first two. `lint-staged` 17 needs Node 22.22.1 or later (this matters only for development setups that use the pre-commit hook).
- **The `minimatch` pin moves from 11.0.9 to 11.0.8.** When 11.0.9 was added it had been published for 12 days. This repository does not take versions published less than 14 days ago (`.github/dependabot.yml`). 11.0.8 also contains the fix for the denial-of-service problem (GHSA-g3hv-75wg-m249).
- The transitive dependencies that come in with these updates are also limited to versions published at least 14 days ago (`tinyexec` 1.3.1, `@tanstack/store` 0.11.2 and others).
- Dependabot no longer proposes major updates of `@types/node`. The type definitions follow the major version of the Node in use (22).

### README screenshots re-captured from the current Japanese UI

- **The three "Screenshots" images in `README.md` and `README.en.md` (assessment status, findings, chat) are re-captured from the current Japanese UI.** They used to be captures of the former Korean UI, with a note saying they had not been re-rendered.
- The new images are in `screenshots/ja/` and show the mock preview's demo data. The earlier images (`screenshots/ko/`) are kept but no longer used by the docs.

### The Closed-loop page opens in the mock preview of the default build

- **In the mock preview of the default (defense-only) build, the Closed-loop page showed "This page couldn't load".** The mock answered the list of evaluation records with an empty array, not the shape the page reads (`{ iterations: [] }`). In the build that includes attack simulation, the same page crashed when its "log rule evaluation" tab was opened.
- The lists of evaluation records, improvement cycles and investigation cases now come back as empty data in the shape the pages read.

### `web` dependencies updated

- `postcss` is now 8.5.31 and `nanoid` 3.3.20 (both pinned through `overrides` in `package.json`).
- `simple-icons` is now 16.36.0 and `@shadcn/react` 0.3.1.
- Biome is now 2.6.3. A setting was renamed (`useSortedClasses` → `useTailwindSortedClasses`), so `biome.json` is updated and 14 files are adjusted to the new lint. Behavior is unchanged.

### Approval records: the note in the detail of an always-ask approval is corrected

- **The detail of "an operation that always needs approval" said the record "may have been decided directly by a rule, hit an error before the model was called, or been created by an older version".** An approval required by the fixed policy is none of these. It now says that the model review was not run because the operation always needs approval, and that the fixed policy asked for a person's approval.
- The note on records decided by a rule or by the model is unchanged.

### Instructions for coding agents

- **`AGENTS.md` (read by Codex) and `CLAUDE.md` (read by Claude Code) are added.** They hold the design and testing policy for coding agents that change this repository. `AGENTS.md` is the source, and `CLAUDE.md` is a copy of the same text.
- They are separate from the reasoning prompts of the product's own agents (`agent/`). The existing `CONTRIBUTING.md`, `SECURITY.md`, `MAINTAINING.md` and `docs/whitehat-policy.md` are unchanged and take precedence where they differ.

### CI runs the `scripts/` and `lab/` tests on every pull request

- **CI has a new `scripts` job.** It runs `scripts/tests` (46 tests), `scripts/practice-audit-proxy.test.mjs` (11 tests), `lab/attack-range/tests` (103 tests) and the `lab/purple` tests (53 tests).
- Until now CI ran only seven of them, the tests for the documentation link check. The other 206 existed as test files but ran only when someone started them by hand.
- All of them use only the Python and Node standard libraries and connect to neither the network nor Docker.
- One test in `scripts/tests/test_practice_export_evidence.py` does not pass on Windows. It checks that an exported file has mode `0600`, which Windows cannot represent. The script under test is a Linux tool, and the test passes on Linux.

### Documents and test names that called this fork the "Korean edition" are corrected

- **`SECURITY.md` and `CONTRIBUTING.md` named the base Korean edition (`artex-ko`) as the code they cover, and the issue link pointed at that repository. They now name this repository (`artex-JP-plus`).** The English versions (`SECURITY.en.md`, `CONTRIBUTING.en.md`) are corrected in the same way.
- Section 8.1 of `MAINTAINING.md` said `origin` was `jiwoochris/artex-ko`. The example commands for checking CI now point at this repository as well.
- The documents that `README.md` labelled "Korean" (the usage guide, the evidence pages, the design document) are all Japanese, and the labels are corrected. Under "Upstream project", the "Korean edition README" entry pointed at the Japanese `README.md` itself; it now links to the base Korean edition's repository.
- `README.en.md` introduced this edition as the "Korean Edition", told readers to clone the base Korean edition's repository, and showed that repository's CI badges. It now describes the Japanese edition and the `./scripts/local-start.sh` path, and the badges are removed.
- The Go test helpers (`assertKoreanError` and three others) and one test are renamed to `…Japanese…`. Comments that said "Korean" or "Hangul present" now match the actual rule (Japanese script present, no Hangul, no simplified-Chinese-only character). The rule itself and the number of tests are unchanged.
- Places that correctly refer to the base Korean edition (the project's origin, the screenshots from that time, past changelog entries) are left as they are.

### The Overview, attack-defense verification and notification pages open in the mock preview

- **In the mock preview (`NEXT_PUBLIC_MOCK=1`), the Overview, attack-defense verification and notification pages showed "This page couldn't load". This is fixed.** The mock answered these three APIs with an empty object, and the pages crashed where they read nested values.
- The mock now answers in the shape the pages read. The attack-simulation counts on the Overview come from the demo tasks, findings and assets. The defensive side (investigations, log connections, improvement cycles) has no demo data, so it shows zero.
- The demo record of an every-time approval (`delete_assets_by_host`) now has its detail, so the heading of the first decision can be checked in the approval record's detail.
- The unit tests under `web/src/lib` (14 tests) now run in the `web` job in CI. The test files existed, but CI did not run them.
- `README.md` said the mock demo data was Korean. It is Japanese, and the note is corrected.

### `minimatch` moves to a version that fixes a denial-of-service problem

- `web`: `minimatch` is now 11.0.9 (pinned through `overrides` in `package.json`). This fixes a problem where pattern expansion could grow until processing stalled (GHSA-g3hv-75wg-m249, severity: moderate).
- The application code does not use `minimatch`. It comes in through `ts-morph`, which the `shadcn` CLI uses.
- `ts-morph` (`@ts-morph/common` 0.27.0) asks for the 10.x range, and the fix lies outside it. `ts-morph` only calls `minimatch(path, pattern)`, and we confirmed that 11.0.9 returns the same results. This is the item that "Vulnerable dependencies updated" below listed as left as is.

### CI stops broken documentation links on every pull request

- **The check for repository-internal links, images and anchors in the documentation ([`scripts/check-doc-links.py`](scripts/check-doc-links.py)) now runs as the `docs` job in CI.** Until now it ran only as a pre-commit hook, so a change made without the hook installed could merge unchecked.
- The eight broken references that remained were fixed first. Six of them pointed at workflows this repository does not have (`web.yml`, `docs.yml`, `external-links.yml`) from the "Repository hardening" notes below, which are rewritten to match what exists. The external-link check is a script run by hand, not a weekly automatic run.
- The other two were links in the pull request template, which open correctly on GitHub's pull request page. Links in a pull request body resolve from `…/pull/<number>`, so the template writes `../blob/main/<path>`, and the check could not read that form. The check is fixed, and it confirms that the file such a link points at exists.
- On Windows with a Japanese locale the check crashed while printing its result (the output was cp932, which cannot encode "·"). It now writes its result as UTF-8.

### Always-ask approvals now say "an operation that always needs approval"

- **The approval records showed every-time approvals of `delete_assets_by_host` as "the rule was not recorded or has been deleted", and the decision-source filter put them under "unknown source". This is fixed.** The approval comes from a fixed policy, not from a rule or the LLM judge, and its source was not recorded separately.
- Such records now carry the new source `policy`, and the approval records show "an operation that always needs approval". The decision-source filter has a matching option, and the API's `decision_source` accepts `policy`.
- Every-time approvals recorded before this change are not rewritten; they stay under "unknown source".

### A saved LLM API key is used only for the destination it was saved for

- **A saved API key could be sent to a destination other than the one it was saved for. This is closed.** Until now, a request that left the API key empty and changed only the destination (the provider or the base URL) had the saved key filled in by the server. From a logged-in session, a key that the screen never shows could be sent to another host.
- Four routes are covered: the connection test (`POST /api/llm/test`), the model list (`POST /api/llm/models`), saving the global configuration (`POST /api/llm`) and saving a profile (`POST /api/llm/profiles`).
- A saved key is used only when the provider and the base URL are the same as when it was saved. A trailing `/` and a suffix such as `/chat/completions` count as the same destination.
- **Behavior change:** to change the base URL or the provider of a saved configuration, enter the API key again. Without it, the message "宛先（プロバイダーまたは Base URL）が、API Key を保存したときと違います。API Key を入力し直してください" is shown: the connection test and the model list send no key, and a save is refused without changing anything. A save that changes only the model or the limits still works without entering the key.
- A change to the proxy alone is handled as before.

### The spelling of `ARTEX_LLM_PROVIDER` can no longer send another provider's key

- **When the `ARTEX_LLM_PROVIDER` environment variable did not match `openai` or `openai-responses` exactly, it was treated as Anthropic and `ANTHROPIC_API_KEY` was sent to the `ARTEX_LLM_BASE_URL` destination. This is fixed.** It happened with a value containing capitals such as `OpenAI`, a value with surrounding spaces, and an unsupported value such as `ollama`.
- The value is now trimmed and lower-cased before it is compared, so `OpenAI` and ` openai ` mean `openai`.
- An unknown value is no longer treated as Anthropic: the LLM counts as not configured and no key is sent. The startup log says the value was not recognized.
- **Behavior change:** an environment that ran as Anthropic with an unsupported value, such as `ARTEX_LLM_PROVIDER=claude`, is now not configured. Change it to `anthropic` or unset the variable. The accepted values are `anthropic`, `openai` and `openai-responses`.
- A configuration saved on the "LLM settings" page is not affected. A saved configuration takes precedence over the environment variables.

### A task can be restored even if the runner created its workspace first

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), a runner command that created an archived task's workspace (`data/tasks/<id>`) made that task impossible to restore. This is fixed.** The runner shares `data/tasks` across all tasks. Until now the restore failed with "restore destination already exists" until an administrator deleted the folder.
- Before restoring, whatever sits in the workspace's place is moved to `data/archives/tasks/.displaced/`. It is not deleted: it is kept out of the runner's reach so it can be inspected later. A link is moved as a link, and its target is left alone. The move is recorded in the server log and in the restored task's activity.
- `.displaced` is not cleaned up automatically; an administrator can delete it once it is no longer needed.
- If any other destination (transcripts, tool output) already exists, the restore is still refused as before.

### The tool that deletes assets in bulk waits for a person every time

- **The agent tool `delete_assets_by_host` now waits for a person's approval before every run.** It deletes the assets of a host from the inventory shared by all tasks, and cannot be undone. Until now it was outside the approval gate, so instructions mixed into text the agent read were enough to run it.
- This cannot be switched off by the gate's tool list or by an allow rule. A session that cannot ask for approval is refused. The approval record keeps the host that was deleted.
- An unattended run (a scheduled trigger, for example) that calls this tool waits until it is approved or cancelled.

### The workspace page no longer follows links or opens named pipes the runner plants (RFC 0004)

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), writing, uploading, creating folders and deleting from the workspace page could follow a link the runner had planted and reach other data (the recorded traffic, the CA private key and the like). This is fixed.** A path inside `tasks`, `sessions` or `.tools` is now resolved inside that folder only ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- Reading, downloading, listing and writing no longer hang on a named pipe, and uploading no longer pours the file into one and reports success; each returns an error.
- The fix also applies to the default (defense-only) build: an operation inside a runner folder that goes through a link pointing outside that folder now fails.

### Task archives no longer follow links or open named pipes in the workspace (RFC 0004)

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), a task archive could take in the server's files (such as `jwt.key`). This is fixed.** A runner process left inside the workspace could swap a file for a link while the archive was being built, and the server read the link's target; restoring the task then put that content where the runner can read it ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- A named pipe in the workspace no longer stalls archiving; like links, it is skipped and logged.
- An archive that could not be restored (more than one million entries, more than 128 TiB in all, or a path too long once joined to the restore folder) now fails when it is made, and the task stays as it was. Before, an archive over the entry or size limit was made but could not be restored.
- The archive format is unchanged. The fix also applies to the default (defense-only) build.

### The server no longer follows links the runner plants when it writes (RFC 0004)

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), a command in the runner could overwrite the server's files (the skills, the recorded traffic, the CA private key and the like). This is fixed.** The server followed links the runner had planted when it spilled large tool output into a work folder ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- Large tool output now goes to `data/cmd-output`, which the runner sees read-only. **If you run `docker compose` yourself, run `mkdir -p data/cmd-output` before starting.** `./scripts/local-start.sh` creates it.
- Files attached in a chat are saved without following links that lead out of the work folder; next to a link of the same name, the file is saved under another name.
- Deleting and archiving a task also handle that task's output in `data/cmd-output`.
- In the default (defense-only) build, the only change is that saving attachments no longer follows links.

### The browser MCP reaches the network again, judged per task (RFC 0004, stage 3d)

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), a task's agents can use the browser MCP again**, toward the hosts the task's allow rules allow and nowhere else ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- Each run's browser gets that task's proxy credential, in a temporary config file (0600) in the task's folder that is removed when the run ends.
- The recording proxy now answers a request from the runner without a credential with 407 (asking for one) instead of 403. It is still refused.
- Limits: the browser also sends the task's credential to a target site that asks with a 401 (only allowed targets are reached, and the credential does not let them into the recording proxy). The browser of a chat that belongs to no task cannot reach the network. Not yet tried with a real browser.
- The default (defense-only) build and `./scripts/local-start.sh` without arguments are unchanged.

### File tools are held to the work folders and the skills (RFC 0004, stage 3c)

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), the agents' file tools (`Read`, `Write`, `Edit`, `MultiEdit`, `LS`, `Glob`, `Grep`) can no longer read the secrets in the server's container**: the JWT key, the recording proxy's CA private key, the config file, the recorded traffic, the server's environment (`/proc/self/environ`) and the like ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- They read and write the work folders of tasks and chats (`data/tasks`, `data/sessions`), and only read the skills, the noa archives (`data/noa`), the output of background commands and the files attached while drafting a task (`data/drafts`). Links are judged where they lead. Anything outside is refused and kept in the audit log.
- Limits: a command in the runner could still swap a path for a link between the check and the open. One task's file tools can read another task's folder (the same reach as the runner).
- The default (defense-only) build and `./scripts/local-start.sh` without arguments are unchanged.

### A task that tries a forbidden operation is quarantined (RFC 0005, stage 5a)

- **When an agent of a task tries a forbidden operation, that task now stops (quarantine); other tasks keep running.** The triggers are the use of Tor and deny rules written by people ([RFC 0005](docs/rfcs/0005-task-quarantine.md), Japanese).
- **Only a person lifts a quarantine**, on the task's detail page after reading the reason (API: `POST /api/tasks/{id}/release`). Resume, reruns, goals added by the main agent and a server restart do not. While a task is quarantined, its main agent takes no new chat turn either.
- Until now a forbidden call was refused and the task carried on. Where deny rules are too strict, tasks will now stop: review the refusal history and the rules before upgrading.
- Limits: a quarantine follows only what today's rules refuse. A single refusal by the LLM judge, or by the traffic gate, does not stop a task. From stage 5b on, those refusals are counted and lead to cooling and quarantine (see "Repeated denials cool a task's traffic, then quarantine it" above). From stage 5b on, a quarantine is noted in the task's activity record. Nothing is sent to notification channels such as email yet.
- The default (defense-only) build has no attack-simulation tasks and is unchanged.

### TCP connections to allowed targets return, judged (RFC 0004, stage 3b)

- **With a runner (`ARTEX_OFFENSIVE=1 ./scripts/local-start.sh`), TCP other than HTTP and HTTPS works again**, to the hosts a task's allow rules allow and nowhere else. Prefix the command with `proxychains`, for example `proxychains nmap -sT -Pn -n <target>` or `proxychains ssh <target>` ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- The server now has a SOCKS5 gate next to the recording proxy. It requires a task credential and judges every destination the way the recording proxy does. It connects to nothing outside the allow rules, to no `.onion` name, and to none of the server's own addresses (loopback and the like).
- Still unavailable after stage 3a: `ping`, UDP, SYN scans (`nmap -sS`), the browser MCP, and outbound traffic from chats that belong to no task.
- Limits: what passes through the SOCKS5 gate is not recorded (where it connected and what it refused are in the server log). While a global egress proxy is set, the gate connects to nothing. `proxychains` does not work with statically linked tools, such as those written in Go.
- The default (defense-only) build and `./scripts/local-start.sh` without arguments are unchanged.

### Egress firewall (nftables) rules and guide

- **Added nftables rules that restrict outbound traffic from the ARTEX containers on the Docker host** (`deploy/nftables/artex-egress.nft`; guide in [docs/egress-firewall.md](docs/egress-firewall.md)). Anything but the allowed destinations is refused, including LAN devices, cloud metadata and the host's own services. This sits outside ARTEX's own checks, and ARTEX cannot change it.
- It is optional: without it nothing changes. No ARTEX code changed.
- The test (`./scripts/test-egress-firewall.sh`) runs inside unprivileged, isolated namespaces. It needs neither root nor Docker.
- Limits: destinations are given by address. DNS and IPv6 are not restricted. It has not yet been checked on a real Docker host.

### HTTP-type custom tools have their destination checked

- **An HTTP-type custom tool now passes its rendered URL through the same approval gate as WebFetch.** Until now it connected straight from the server process with no check. Deny and ask rules written for WebFetch now apply to HTTP tools too.
- **When it connects without a proxy, loopback and link-local addresses (including cloud metadata) are refused.** ARTEX's own API and database live there. For a tool that calls a local service, set `ARTEX_HTTP_TOOL_ALLOW_LOCAL=1` in the server's environment. LAN addresses (10.x, 192.168.x and so on) still connect as before.
- **Through a proxy, the same addresses are refused outside a task (chat and so on).** A proxy without a task credential does not judge the destination by allow rules. With recording on, the check above did not apply and loopback was reachable. A name is resolved and checked before sending. Inside a task, the allow rules judge as before.
- A URL with `user@` is refused: putting `@other-host/` into a template such as `http://host{path}` replaced the destination host.
- Redirects to another host are no longer followed. Redirects inside the same host still are.
- Limits: with a fixed host, a parameter can still change the path and the query string. Without recording, or outside a task, the task's allow rules are not applied.

### Attack-simulation commands run in a separate container (RFC 0004, stage 3a)

- **The full (offensive) build now runs agent commands in a separate container, the runner.** This covers Bash, interactive shells, stdio MCP servers and script-type custom tools. The runner's only way out is the recording proxy, so traffic outside a task's allow rules cannot leave even with tools that ignore proxy settings, such as `nmap`. Start it with `ARTEX_OFFENSIVE=1 ./scripts/local-start.sh` ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese).
- **Without a runner, an offensive build does not execute commands.** If you ran a `-tags embedui,offensive` binary without Docker, switch to the command above. For development, `-tags embedui,offensive,hostexec` runs commands in place as before, without the egress limit. No environment variable or setting switches this.
- With a runner, traffic recording cannot be switched off. Traffic from the runner is refused by the recording proxy unless it carries a task credential, and is always refused by the API.
- No longer available: `ping`, UDP, `nmap` scans, `ssh` and other non-HTTP(S) traffic, the browser MCP, outbound traffic from chats that belong to no task, and stdio MCP servers that connect to outside services. TCP connections and the browser return, judged, in later stages.
- Limits: tasks share one runner. File tools (Read, Write and so on) still run next to the server. Editing the compose file removes the limit.
- The default (defense-only) build and `./scripts/local-start.sh` without arguments are unchanged.

### Agents can no longer rewrite a skill that is in use

- **The agent tools `create_skill` and `update_skill_file` now only create or write a skill that no agent can see.** Until now, instructions injected into what an agent read could replace the instructions or scripts of a skill in use without approval, or add an `mcps:` line to it and launch an MCP server that agent was never shown.
- A skill an agent creates still starts out visible to no agent. An administrator reviews its content (instructions, scripts, `mcps:`) and then decides who sees it.
- To let an agent edit a skill that is in use, remove it from every agent's visible skills first.
- `create_skill` no longer accepts a line break in the description. Both tools refuse when the database is unavailable.
- Limit: the agent shell runs as the same OS user as the server, so Bash or Write can still write skill files directly (through the approval gate). Closing that needs the agent to run in a separate container (RFC 0002 stage 3, not started).

### A skill for building practice targets with Marmot

- Added the `marmot-lab` skill: how to create a throwaway virtual machine with `mactl` on a [Marmot](https://github.com/takara9/marmot) server you run yourself (a platform that creates virtual machines on a Linux host), and delete it afterwards. Marmot and `mactl` are not bundled; you provide them.
- The agent runs `mactl` with the rights of whoever is logged in. Create a low-privilege Marmot user for artex and set `mactl delete` to "ask" in the approval rules (see "Preparation" in the skill).
- Limit: written from the Marmot v0.39.0 documentation and not tried on a real server.

### Vulnerable dependencies updated

- `web`: `hono` is now 4.13.16 and `@hono/node-server` 2.1.6 (the versions pinned in `package.json` overrides; five and two fixes). Neither is used by the app code directly; both come in through `@modelcontextprotocol/sdk`.
- `skills/api-recon/scripts`: `puppeteer-core` is now 25.16.0. The `zod` it brings in becomes 4.6.7, which fixes memory exhaustion on oversized input (severity: high). Node 22.12 or later is required.
- Left as is: `minimatch` (through the `shadcn` CLI; the fix is outside the range its dependent asks for) and `deepmerge` (no fixed version).

### Shell scripts work from a Windows checkout

- On Windows, `.sh` files were checked out with CRLF line endings, and `start.sh`, `reset-password.sh` and others stopped with syntax errors. `.sh` files are now always checked out with LF (`.gitattributes`). In an existing checkout, after pulling this change, delete the `.sh` files and check them out again with `git checkout -- "*.sh"` (set aside any uncommitted changes to `.sh` files first).

### Tools and MCP servers registered by an agent stay off until a person enables them

- **Custom tools and MCP servers that an agent (`auto`) creates or changes are now stored disabled**, even when it asks for them to be enabled. An administrator reviews and enables them in the UI. Until now, instructions injected into what the agent read could register and run a command without approval (an MCP server was launched at the next restart).
- A tool or MCP server that a person enabled is disabled again when an agent rewrites it.
- **Command-type custom tools now go through the same deny/ask rules as Bash.** Only the Tor refusal applied before, so a command that Bash would refuse passed when wrapped in a tool. Calls that used to pass may now be stopped by existing rules.
- **A stdio MCP server process no longer receives the server's secret environment variables** (the database DSN, API keys). If an MCP tool relied on one (for example `GITHUB_TOKEN`), set it in that MCP server's own env.
- Limits: script-type and HTTP-type tools are not inspected on each call (what a person enabled is trusted). Tools and MCP servers registered earlier are left as they are; review the lists once. The agent's shell runs as the same OS user as the server, so an agent that reads the signing key (`jwt.key`) and calls the API can enable a tool itself; closing that needs the agent in a separate container (RFC 0002 stage 3, not started).

### The UI and API can be served over HTTPS

- **`-tls-auto` serves HTTPS with a self-signed certificate made on first start**, for a home server reached from other PCs or phones. To use your own certificate, pass `-tls-cert` and `-tls-key` ([transport encryption, Japanese](docs/transport-encryption.md)).
- HTTPS accepts TLS 1.3 only. The key exchange is the hybrid post-quantum `X25519MLKEM768`.
- A broken certificate setting stops the server at startup; it never falls back to HTTP.
- Listening beyond `127.0.0.1` over plain HTTP now prints a warning at startup, because the login token and the LLM API keys would travel in the clear.
- The default (`127.0.0.1:8787`, HTTP) is unchanged.
- A test now guards the post-quantum key exchange that outgoing TLS already uses.

### Install scripts no longer fetch or run third-party code by default

- **`docker-compose.yml`, `install.sh` and `update.sh` no longer pull the upstream Docker image by default.** An image published by a third party would receive the database DSN and the LLM API keys. To use one, set `ARTEX_IMAGE` to a name pinned by digest (`name@sha256:…`). `ARTEX_TAG` is no longer used. If you run this stack, add `ARTEX_IMAGE` to `.env` (the Docker path of `reset-password.sh` needs it too).
- **`install.sh` no longer installs Docker for you.** It stops piping a downloaded script into a root shell and adding the user to the `docker` group, and points to the official instructions instead.
- The PostgreSQL started by `install.sh` is published on `127.0.0.1` only. It used to listen on all interfaces.
- `.env` and `config.json` written by `install.sh` are readable by the owner only (mode 600).
- **Base Docker images and GitHub Actions are pinned by digest / commit instead of by tag**, because a tag can be repointed at its source. New digests arrive as Dependabot PRs; merge them, or the base images stop receiving fixes.

### The container no longer runs as root

- **The container started by `./scripts/local-start.sh` now runs as an unprivileged user.** Agent commands run as the same user and cannot rewrite the executable or the update files under `/app`. The process holds no capabilities and `no-new-privileges` is set. `ping` still works.
- **Operations that need root stop working**, such as nmap SYN scans (`-sS`) and `apt-get install`. Connect scans still work.
- **If `data/` holds files written by the earlier root container, the script refuses to start and prints the command that fixes their owner.**
- One-click update is unavailable inside the container; update the container by rebuilding the image.
- The reference `Dockerfile` no longer pipes a downloaded script (NodeSource) into a shell.
- The update check now says, in the UI and the docs, that a private repository looks the same as "no release yet".

### Updates are accepted only from releases with a verified signature

- **One-click update now refuses a release whose `SHA256SUMS.sig` (an Ed25519 signature) does not verify.** Until now the download was only compared against `SHA256SUMS` from the same release, which does not help when the release itself is replaced. The public keys are embedded in the app; the private key is not stored on GitHub.
- The release procedure changed: `release.yml` creates a draft, and the maintainer runs `scripts/sign-release.sh` locally to attach the signature and publish ([procedure, Japanese](docs/release.md)).
- A tag on a commit that is not on main no longer produces a release.

### The planner and the main agent go through the approval gate

- Tool calls from the planner and the main agent now pass the same approval gate as the worker and chat (intercept rules, LLM judge). Until now only the Tor refusal applied to them, so deny rules did not cover the same `Bash` tool.
- **When an ask rule matches, the planner waits for the decision and the task's planning does not advance meanwhile.** The request shows up in the task view and in the approvals list. With the LLM judge enabled, planner and main-agent calls are judged too.

### Intercept rules are no longer bypassed by escapes or by a failed load

- Rules that match the tool input now also catch commands written with JSON `\u` escapes. Besides the raw JSON, they are tried against the unescaped form and each string value inside it. Everything that matched before still matches.
- **When the rules or their settings cannot be read, the call is refused instead of allowed.** If the rules cannot be read, gated tools (such as `Bash`) are refused. A corrupt enabled-tools setting falls back to the default set. A deny or ask rule whose regex does not compile makes gated tools refuse until it is fixed or disabled (the server log names the rule; saving such a rule from the UI is still rejected up front).
- Limit: rewriting a command at the shell level (quoting, variables, splitting it across sends) is not something pattern rules can stop.

### The agent's shell no longer receives the server's secrets

- The agent's `Bash` and interactive shells, and user-defined scripts, no longer inherit the server's own secrets through the environment: variables starting with `ARTEX_`, `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `PGPASSWORD`, `DATABASE_URL`, and any name ending in `_API_KEY`, `_TOKEN`, `_SECRET` or `_PASSWORD`. This keeps the database DSN and API keys out of `env` output, and so out of the LLM context and the records.
- **If you pass keys to scanning tools through the environment (for example `SHODAN_API_KEY`), list their names in `ARTEX_AGENT_ENV_KEEP` (comma separated). Otherwise they are empty inside the shell.** Variables starting with `ARTEX_` are never passed, even when listed.
- Limit: this is not containment. The shell runs as the same OS user as the server and can still read config files and process information. MCP server processes are not covered.

### Safer development setup without Docker

- `scripts/dev-autosetup.sh` was rebuilt ([guide, Japanese](docs/dev-autosetup.md)). PostgreSQL listens on loopback only and requires SCRAM authentication, and the app connects with a dedicated, unprivileged role. It no longer uses `su`, `chown -R` or kills processes by name, and runs as a normal user.
- The admin password and tokens are no longer printed. Credentials are stored under `.local-runtime/dev-autosetup/` with mode 600 and are kept across reruns. The first-run setup token is passed automatically.
- **The old `/tmp/pgtest/data` database (reachable without a password) is not migrated or deleted automatically.** Move it by following the guide if you need it. Python 3.10 or later is required.

### First-run setup cannot be claimed, and DNS rebinding is refused

- **First-run setup now needs a token.** Until the admin password is set, `/api/auth/init` succeeds only with the setup token. Set it with `ARTEX_SETUP_TOKEN`; otherwise a new one is generated at each start and printed only to the server log. `./scripts/local-start.sh` writes one to `.env.local`, and `scripts/dev-autosetup.sh` passes one automatically. The setup page has a field for it.
- **The API answers only to IP addresses and `localhost` as the Host** (against DNS rebinding). **Behind a reverse proxy, set the public name in `ARTEX_ALLOWED_HOSTS` (comma-separated); otherwise the API returns 403.** `X-Forwarded-Host` is not trusted.
- The backend now listens on `127.0.0.1:8787` by default. Containers pass `-addr :8787` explicitly and are unchanged. Listening beyond loopback before the password is set logs a warning.

### Public targets can be attacked only once their ownership is verified (RFC 0002, stage 4)

- Allow rules now open a public domain or IP only once its ownership is verified. **This applies to existing tasks' allow rules too: a rule naming a public target stops working until its ownership is verified.** Asset registration, intent creation and connections through the recording proxy are refused.
- Every public target an asset points at must be verified: adding a private address or a verified name does not let an unverified public name or address through (public addresses on an asset with a verified name, and that name's parent domains, are excepted).
- Ownership is verified with a DNS TXT record (the domain and its subdomains) or a file at a fixed path on the web server (that host only). A verification lasts 90 days. The API is `GET`/`POST /api/target-ownership`, `POST /api/target-ownership/{id}/verify` and `DELETE /api/target-ownership/{id}`.
- Private addresses, `localhost`, reserved names such as `.test`, and names without a dot (such as Docker service names) need no verification, so lab environments work as before. Spellings that read as an IPv4 address, such as `134744072` or `0x8080808`, still need it.
- The defense-only build (no tags) does not have this API.
- The page is System → Target ownership (offensive builds only). Adding a check shows the TXT record or file URL to publish; "Verify" runs the check, and a failure shows its reason in the list.
- Limit: the check connects directly, not through the global proxy.

### Authentication hardening

- Password checks are now rate-limited per client. After 5 consecutive failures, each further failure locks the client for 30 seconds, doubling up to 15 minutes, and the server returns `429` with `Retry-After`. Behind a reverse proxy, all users share the same limit.
- Changing the password (including with `reset-password.sh`) immediately invalidates existing tokens. **Updating to this version logs out existing sessions once.**
- New passwords are also validated on the server (at least 8 characters, at most 72 bytes). `reset-password.sh` applies the same rule before writing to the database.
- A wrong current password now returns `403` instead of logging the user out, and a failed login no longer reloads the page.

### Operations through or against Tor are refused

- An egress proxy (the global proxy or the web-search proxy) can no longer point at Tor. Saving a SOCKS proxy on a default Tor port (`9050`, `9150`), or a proxy whose host is `.onion`, is refused with `400`, and so is the connection test. **If a Tor proxy is already saved, it is ignored at startup and traffic goes direct** (this is logged). Ordinary HTTP and SOCKS5 proxies are unchanged.
- `.onion` hosts can no longer be added to a task's scope or a company's scope, whether from the UI or by an agent.
- Agent tool calls that run `tor`, `torsocks`, `torify`, or `tor-resolve`, that name a SOCKS proxy on a default Tor port, or that connect to an `.onion` URL are refused. The planning and conversation agents and user-defined HTTP and command tools are covered as well. A command that does not connect anywhere, such as a log search or a note of a finding, is not refused just because an `.onion` URL appears in it. Each refusal is written to the audit log.
- This is a fixed rule, separate from the intercept rules (which can be disabled or deleted), and no setting turns it off. The reason is the "auditability" and "no detection evasion" criteria in the [white-hat policy](docs/whitehat-policy.md): the owner of a target must be able to trace where an authorized test came from.
- Limits: the checks match strings and default ports. A renamed binary, Tor on a non-default port, or a connection made inside a user-defined script tool is not caught, and nothing is checked against the Tor exit-node list. Restricting targets is the job of the scope allowlist (stage 3 of the policy).

### Cross-origin writes rejected

- State-changing API requests sent from a page on another origin (including another port on the same machine) are now refused with `403`. Previously, opening a page on another `localhost` port while signed in could call the API with the login cookie and run commands through the custom tool test. Reads (GET) and non-browser clients such as curl are unchanged.

### The UI is Japanese only

- Removed the Chinese catalog that preserved the upstream originals (`web/messages/zh.json`); the UI language is now Japanese only. `NEXT_PUBLIC_LOCALE=zh` falls back to Japanese. To compare against the upstream originals, see the upstream repository or generate the original catalog locally with `npm run extract:i18n`.

### The recording proxy refuses connections outside the allow rules (RFC 0002, stage 2)

- Traffic from a task's agents is now checked by the recording proxy against the task's allow rules. A connection to a host outside them is refused with `403` before it is made (HTTP and HTTPS). **A task that only has a domain allow rule is refused when it connects to the same target by IP address, and vice versa.** Add the allow rule for the form you need.
- The Tor refusal (see "Operations through or against Tor are refused" above) now covers two more places. `.onion` hosts are also refused at asset registration and intent creation, and for any traffic through the recording proxy (task or chat), whatever the allow rules say.
- User-defined HTTP tools now go through the same recording proxy as the agent while capture is on, whatever proxy the tool itself names. Called from a task's agent, they are held to the same allow rules. Also fixed the "use recording proxy" setting, which built a malformed proxy URL and failed to connect.
- Limits: this stops tools that follow the proxy settings. Tools that ignore them, and raw-socket tools such as `nmap`, are not stopped (stage 3). Traffic while capture is off, and traffic from chat sessions that belong to no task, are unchanged.

### Tasks without an allow rule cannot start an attack simulation (RFC 0002)

- Creating a task now requires at least one enabled "allow" rule; without one the request is refused with `400`. **Existing tasks that have no allow rule can no longer register assets or create intents bound to assets.** To continue, add an allow rule from the task overview.
- Tasks created by an agent (`spawn_task`) inherit the parent task's rules. Without a parent task that has an enabled allow rule, no task is created.
- The asset gate (block/allow) now stops registration when its rules cannot be read, instead of skipping the check.
- Limit: the gate stops asset registration and intent creation. It does not yet stop the agent's network traffic itself (RFC 0002, stage 2 onward).

### Defense-first navigation (RFC 0001)

- The sidebar now reads Overview → Defensive → Closed-loop → Attack simulation. Offensive is shown as "攻撃シミュレーション" (attack simulation) and placed last, as a way to verify defenses. URLs are unchanged.
- The overview is reordered around defense: the area cards, the flow diagram, and the start links follow investigation → improvement → attack simulation, and recent cases appear above the flow diagram.

### AegisLoop workflows

- Added a unified overview and Offensive, Defensive, and Closed-loop navigation while retaining the existing ARTEX diagnostic screens.
- Added independent file/Splunk cases with preserved evidence and explicitly started, bounded, read-only AI investigations.
- Added a real execution loop: ARTEX baseline retest, actual file/Splunk evidence collection, candidate proposal from baseline audit logs, revisioned candidate save, a new real retest UUID, stop, comparison, and original JSON export. The existing offline labeled-log evaluation workflow remains available.
- Kept emitted native alerts separate from structured-rule shadow matches. Incomplete collection, missing fields, and stale records remain inconclusive; two attacks do not yield accuracy, false-positive rate, MTTD, or MTTR claims.
- Used request UUIDs and expected revisions to prevent duplicate executions and preserve one baseline/rerun pair. Operational SIEM rules are not automatically deployed; the optional deployment helper is limited to the isolated local practice Splunk.
- Updated the [usage guide](docs/aegisloop.md) and [source analysis](docs/aegisloop-source-analysis.md). AWS is temporary demonstration/evidence infrastructure, not the project's long-lived service platform.

### Localization (i18n)

- **Forced user-facing output into Korean.** The benchmarked agent's behavioral-instruction body (the "brain") is left in its original language to preserve performance, and a code-level fixed segment (`langDirective`) instructs the agent to write only the user-facing output (vulnerability reports, fact summaries, final summaries, chat replies) in Korean. Commands, payloads, code, and raw logs are kept in their original form.
- **Translated the web UI into Korean.** Introduced `next-intl` into the Next App Router and split the strings into `web/messages/ko.json` and `web/messages/zh.json`. The original Chinese is preserved in `zh.json` so that it can be compared against upstream updates. Screen strings for the dashboard, vulnerabilities, chat, notification delivery, interception, LLM settings, and more were translated into Korean.
- **Translated the server API's user-facing errors and responses into Korean.** HTTP error and response text that is returned to the browser was replaced with Korean. Text that feeds back into the agent brain as input, however, was kept in its original language to prevent benchmark drift, and the reasoning behind each such decision is recorded in the repository's working documents.
- **Reorganized the documentation in Korean.** Created a Korean `README.md`, kept an English `README.en.md` alongside it, and preserved the original Chinese as `README.zh.md`.

### Defense and detection resources

- **Added a defense and detection guide.** A Korean guide ([`docs/defense.md`](docs/defense.md)) and an English version with the same content ([`docs/defense-en.md`](docs/defense-en.md)) that cover how an autonomous AI attack differs from a traditional scanner, the fingerprints (IoCs) a defender can observe, entry points and hardening, detection rules, and incident response.
- **Provides deployable detection rules.** The guide's fingerprints were turned into rules you can use directly. The host and log layer is covered by [Sigma](https://sigmahq.io) atomic and correlation rules ([`detections/sigma/`](detections/sigma/)), and the network layer by [Suricata](https://suricata.io) rules ([`detections/suricata/`](detections/suricata/)) that target the enrich prober and norma SDK WebFetch User-Agents.
- **Visualized ATT&CK coverage.** The techniques that the rules tag were organized into a MITRE ATT&CK Navigator layer ([`detections/attack/`](detections/attack/)).
- **Provides machine-readable indicators of compromise (IoCs) in standard formats.** The unique fingerprints that ARTEX emits were collected into a single CSV ([`detections/indicators/artex_indicators.csv`](detections/indicators/artex_indicators.csv)), along with a MISP event ([`detections/indicators/artex_indicators.misp.json`](detections/indicators/artex_indicators.misp.json)) carrying the same indicators that can be imported straight into a threat-intelligence platform. Indicators that a rule backs are marked with `to_ids`, while host-forensic ports are marked separately as triage clues.
- **Attached reproducible detection tests.** Eight test suites prove the rules by actually running them (Sigma structure and compilation checks, Sigma live event-matching, backend portability, SigmaHQ convention lint, Suricata load and firing, ATT&CK layer consistency, indicator-to-source matching, and MISP export ↔ CSV synchronization). A batch runner that runs them all at once and a pre-commit example were added and wired into the CI merge gate. Sigma live event-matching confirms that the rules not only compile but actually fire on malicious sample events and stay silent on benign ones, for both the atomic and the correlation rules.

### Repository hardening

- **Added security and misuse warnings and legal notices.** The original fork added, at the top of the README, the scope of use, notices under Korea's Act on Promotion of Information and Communications Network Utilization and Information Protection and that country's Personal Information Protection Act, and a misuse-prohibition warning. This Japanese edition states, in their place, the Act on Prohibition of Unauthorized Computer Access, Penal Code Article 234-2, and the Act on the Protection of Personal Information.
- **Replaced the screen preview with Korean UI screenshots.**
- **Set up a maintainer runbook and a contributing guide.** Added a runbook ([`MAINTAINING.en.md`](MAINTAINING.en.md)) for preventing upstream-sync and translation drift, and a detection-rule contribution contract ([`CONTRIBUTING.en.md`](CONTRIBUTING.en.md)). The runbook also documents the release pipeline's build assumptions and how to verify them locally without a tag.
- **Added push/PR merge-gate CI.** The upstream repository ran CI only on tag releases, but this fork runs — on every push and pull request — a Go build, static analysis (`go vet`), unit tests, a static build of the UI, and integrity checks for the documentation's repository-internal links and image references (all of them jobs in [`ci.yml`](.github/workflows/ci.yml)), catching regressions introduced during localization before they merge. Integration tests that require a database are verified alongside a PostgreSQL service isolated per package. The documentation link check runs as a deterministic script ([`scripts/check-doc-links.py`](scripts/check-doc-links.py)) that does not depend on an external network, so the many relative links the multilingual documents point at one another — and the screen-preview images — cannot merge while broken. Documentation anchor (`#heading`) links are also checked against headings using the same slug rules as GitHub, catching table-of-contents and cross-reference links that silently break when heading text changes. The detection-rule suite is handled by the merge gate described in the "Defense and detection resources" section above.
- **A script checks external-link liveness.** External links the documents point at — the defense guide's incident-reporting channels and standards references — depend on remote server state and are flaky, so they are kept out of the merge gate; instead a browser-User-Agent, GET, redirect-following check ([`scripts/check-external-links.py`](scripts/check-external-links.py)) is run by hand at release time and on periodic reviews (see section 8.2 of [`MAINTAINING.en.md`](MAINTAINING.en.md)). This fork has no weekly automatic run. A host that is alive but blocks the check method (bot protection, rate limiting) and upstream-inherited dead links we cannot fix (an allowlist) are not counted as failures, so it reports a failure only when an external link our documents curate newly breaks.
- **Established contribution and governance infrastructure.** Added bug, feature, and translation issue templates ([`.github/ISSUE_TEMPLATE/`](.github/ISSUE_TEMPLATE/)) and a pull-request template ([`PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md)), a security-vulnerability reporting policy ([`SECURITY.en.md`](SECURITY.en.md)), and a code of conduct ([`CODE_OF_CONDUCT.en.md`](CODE_OF_CONDUCT.en.md)), so that external contributors submit issues, PRs, and security reports in a consistent format.
- **Completed an English documentation layer for overseas contributors.** This repository is Korean-first, but English versions of the core documents are provided so that contributors, security researchers, and defenders who do not read Korean can reach the same information. In addition to the English `README.en.md` and the defense guide ([`docs/defense-en.md`](docs/defense-en.md)), there are English versions of the changelog ([`CHANGELOG.en.md`](CHANGELOG.en.md)), the security reporting policy ([`SECURITY.en.md`](SECURITY.en.md)), the code of conduct ([`CODE_OF_CONDUCT.en.md`](CODE_OF_CONDUCT.en.md)), the contributing guide ([`CONTRIBUTING.en.md`](CONTRIBUTING.en.md)), the maintainer runbook ([`MAINTAINING.en.md`](MAINTAINING.en.md)), the traffic-evidence design document ([`docs/finding-traffic-evidence-en.md`](docs/finding-traffic-evidence-en.md)), and the bug, feature, and translation issue templates. The Korean and English versions link to each other in their headers, so you can move to the other language from whichever one you arrive at. (The pull-request template is currently Korean-only.)

---

The upstream ARTEX project's per-version release history and contributor list can be viewed verbatim in [`CHANGELOG.zh.md`](CHANGELOG.zh.md).
