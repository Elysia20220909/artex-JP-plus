<div align="center">

# AegisLoop: ARTEX-based defense validation

**Centered on incident investigation and detection-rule improvement, connecting vulnerability assessment results to defense**

[![license: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](LICENSE)

English · [日本語](README.md)

</div>

> This repository is the **Japanese edition**. The UI and the backend are in Japanese. Setting the retired `ARTEX_LOCALE=ko` or `NEXT_PUBLIC_LOCALE=ko` still gives Japanese ([UI language](#ui-language)). Text that is not in the original is limited to the places explicitly marked "**Japanese-edition note**."

This extension builds on the [Korean edition, artex-ko](https://github.com/jiwoochris/artex-ko), of [ARTEX](https://github.com/Autumn-27/ARTEX). It keeps the existing vulnerability-assessment features and the Go, Next.js, and PostgreSQL stack, and connects three things in one web app: checking detection and blocking after an assessment, incident investigations that can start without a vulnerability, and evaluating detection-rule improvements. The copyright notices of the original and the Korean edition and the [AGPL-3.0 license](LICENSE) are retained. The underlying project's [Chinese document](README.zh.md) and this English document are kept for reference; the [Japanese document](README.md) (Japanese UI) is the source of truth. To run this extension, follow the instructions below.

- [User guide](docs/USER_GUIDE_JA.md) (Japanese): the main procedures for assessment, defense validation, and incident investigation.

## The web UI in operation

**These screens were captured directly from AegisLoop running on 2026-10-11.** One web app moves between Overview, Defensive, Closed-loop, and attack simulation (Offensive). The saved exercise records on the screens are not included in a fresh installation. The screens use the Korean UI and predate the defense-first layout (RFC 0001).

### Overview

One screen shows the entry points to independent incident investigation, detection improvement, and attack simulation, together with the saved records. The numbers on the cards count tasks, cases, and evaluation records; they are not detection-performance metrics.

![AegisLoop overview: the current web screen that connects Offensive, Defensive, and Closed-loop](docs/evidence/images/aegisloop-overview-2026-10-11.jpg)

### Defensive · investigations that start from logs

A case can start from file or Splunk logs even without a vulnerability. The order is **prepare the log evidence → save the case → start the AI investigation → review the evidence and the run record**. Below is the input screen for preparing the logs.

![Defensive alert and incident investigation: the current screen, which starts from preparing log evidence](docs/evidence/images/aegisloop-defensive-2026-10-11.jpg)

### Closed-loop · a real detection improvement and a re-check against a variant

In a separate **AWS Windows/Splunk exercise**, a PowerShell → scheduled task → delayed execution chain was tested. The common attack was detected both before and after the improvement, **false positives from normal business activity went from 1 to 0**, and after the improvement a different variant attack was also detected. These numbers are judgment counts on a limited exercise sample; they do not represent accuracy or false-positive rates across a production environment.

![Real Closed-loop result on AWS: detection of the common attack kept, normal false positive removed, an independent variant detected](docs/evidence/images/aegisloop-closed-loop-2026-10-11.jpg)

[Detailed evidence of the runs, multiple logs, and rule application](docs/evidence/windows-task-chain-2026-10-11.md) · [All screens and the scope of the evidence](docs/evidence/README.md) (both in Japanese)

### Attack simulation · vulnerability assessment (Offensive)

As attack simulation for checking defenses, the existing ARTEX tasks, assets, vulnerabilities, traffic, and model usage are retained. Below is an assessment history saved in a separate local exercise.

![Offensive assessment status: records of tasks, vulnerabilities, assets, and activity](docs/evidence/images/aegisloop-offensive-2026-10-11.jpg)

## What this project does

| Stage | Action | Result |
|---|---|---|
| Incident investigation | Prepare historical log evidence from files or Splunk, then explicitly start the AI investigation | Hypotheses, log searches, checks of the raw records, follow-up plans, observed / inferred / insufficient evidence, investigation history and raw-record export |
| Independent Defensive case | Without a vulnerability, specify the target and time range and create a case from file/Splunk logs | Immutable log evidence and a timeline, plus the same read-only Planner/Worker investigation |
| Defense validation | Retest a vulnerability and match that run against audit/alert results from files or Splunk | Detection and blocking status, missing evidence and the causes to check, before/after comparison |
| Real execution loop | Real ARTEX retest of an existing vulnerability → collect file/Splunk evidence → save a candidate rule → actually rerun with a new verification ID | Existing-alert judgments per run, baseline vs. candidate rule compared on the same rerun logs, rule revisions, raw-data hashes, and history |
| Optional AWS Windows loop | Run a PowerShell/scheduled-task chain and normal business activity → analyze multiple logs and real alerts → improve the rule → rerun a variant. The existing Atomic scenarios are also supported | Before/after detection and false positives on the common sample, the result for a different variant, per-stage evidence and raw-data export |
| Log rule evaluation | Separate labeled tuning and evaluation logs and compare baseline and candidate rules offline | TP/FP/TN/FN, precision, recall, false-positive rate, missing fields, and evaluation history |
| Vulnerability assessment (attack simulation) | The existing ARTEX agents assess authorized targets | Vulnerabilities and reproduction evidence |

> **The default build is defense-only ([RFC 0003](docs/rfcs/0003-defense-only-build.md), Japanese).** Of the rows above, only incident investigation (Defensive cases that start without a vulnerability) and log rule evaluation run by default. The rows that execute attacks (defense validation, the real execution loop, the AWS Windows loop, and vulnerability assessment) run only in the [full build](#full-build-including-attack-simulation). The attack-simulation descriptions below assume the full build.

One web app splits the work into **Overview → Defensive / Closed-loop / attack simulation (Offensive)**. In Closed-loop's default **Real execution loop** tab, the user starts the baseline attack and a new rerun and collects the evidence. The existing **Log rule evaluation** tab remains. The [procedures, APIs, and current limitations](docs/aegisloop.md) and the [source analysis](docs/aegisloop-source-analysis.md) (both in Japanese) show how the pieces connect.

**Actual emitted alerts and candidate-rule shadow matches are separate results.** Shadow evaluation computes the rule conditions over the real audit logs; it does not mean a SIEM alert fired or a policy was deployed. Native alert results are compared across the two executions, and baseline and candidate rules are also tested against the same audit events from the new execution. The real loop does not derive precision, false-positive rate, MTTD, or MTTR from just two attacks. Collection errors, incomplete scope, missing fields, and stale source/evidence snapshots remain explicit limitations. Automatic application of production SIEM rules or blocking policies is not provided. The optional [AWS Windows connection](docs/aws-windows-loop.md) separately provides a path that actually applies dedicated rules in its fixed practice Splunk, and it keeps the permissions of general search connections unchanged.

The candidate's native-alert attribution is shown separately and requires an alert collected directly from Splunk with an explicit rule ID plus a rule SHA-256 matching the saved candidate. Uploaded rule references alone are not independent attribution, and `not_attributed` does not mean a confirmed miss or deployment failure. The 60-second post-run wait is a minimum; scheduled alerts or ingestion may arrive later. Recollect the same execution, or export and upload fresh evidence for the same scope, when needed.

**You can start with file uploads, without Splunk.** Defense validation uses logs tied to the retest UUID and execution time. Incident investigation also handles historical logs without a UUID and examines them read-only within the assets, time range, and paths the user specifies.

Preparing the log evidence and the basic analysis need no LLM. Vulnerability assessment, retests, and the **AI investigation** need an LLM connection that you configure; when an AI investigation starts, the selected vulnerability evidence and log excerpts are sent to that provider. The agents never widen the investigation scope on their own or automatically deploy production detection rules or blocking policies.

## Defense and detection material

This repository aims to help the **defending side** understand how autonomous AI attacks work and build the capability to detect and block them. It takes the ARTEX behavior described in [System architecture](#system-architecture) below and turns it around into a **defender's view**, laying out what to observe and where to tighten.

- **[Defense & Detection Guide (docs/defense-en.md)](docs/defense-en.md)** (also in [Japanese](docs/defense.md))
  - How autonomous AI attacks differ from traditional scanners, why they are hard to detect, and how to detect them anyway
  - The fingerprints a defender can observe (IoCs and behavioral signatures) — separated into the target view and the forensic view
  - The entry points attackers target and the corresponding hardening (auxiliary authentication and identity verification, API authorization, credential stuffing, session and secret management)
  - WAF/SIEM/authentication-log detection rules (pseudo-rules), a hardening checklist, and an incident-response summary
  - Japanese official channels for advisories (IPA, JPCERT/CC, JVN, and the Personal Information Protection Commission) and the leak-reporting duties under the Act on the Protection of Personal Information. The Telecommunications Business Act's accident report applies to telecommunications carriers
- **[Deployable detection rules (detections/)](detections/)** — the guide's fingerprint detections shipped as ready-to-use rules: the host/log/SIEM layer as [Sigma](https://sigmahq.io) rules (atomic + correlation; use `sigma convert` for Splunk, Elasticsearch, and others), and the network layer as [Suricata](https://suricata.io) rules targeting the enrich prober and norma SDK WebFetch User-Agents.
  - **[ATT&CK coverage layer (detections/attack/)](detections/attack/)**: a [MITRE ATT&CK Navigator](https://mitre-attack.github.io/attack-navigator/) layer (JSON) that maps the rules above to the techniques they tag, so you can see at a glance which attack behavior each rule catches. Every technique comes only from a rule's `attack.*` tags, with nothing added by guesswork.
  - **[Machine-readable indicator list (detections/indicators/)](detections/indicators/)**: the unique fingerprints ARTEX itself emits, gathered into a single CSV (`artex_indicators.csv`) and shipped as a ready-to-import MISP event (`artex_indicators.misp.json`) as well, so you can drop them straight into a SIEM lookup table or a threat-intelligence platform (MISP, or anything that ingests the MISP format) as indicators of compromise (IoCs). Every value is a string verified in the repository source, and each row carries its source file and detection rule.
  - **[Host triage script (detections/triage/)](detections/triage/)**: a read-only script, [`artex_host_triage.py`](detections/triage/artex_host_triage.py), for the responder standing at a single suspected host's shell with no SIEM or network sensor. It checks the same fingerprints the rules above do, plus — on the box itself — the three host/DB indicators the indicator CSV deliberately carries without a Sigma rule because they are not log- or network-observable (the server listen port, the recording-proxy endpoint, the PostgreSQL exploration schema). It runs on the standard library alone with nothing to install, and every finding is a triage lead carrying the same caveat as its indicator row, never an attribution on its own.
  - The rules, the layer, the indicators above, and the host-triage script's self-test are all re-run and verified by the repository tests ([detections/tests/](detections/tests/)): a detection rule you cannot run is only a claim.

> This material is continually expanded. Suggest additional detection rules or hardening items as issues, and when you send a rule directly, please follow the contract in [the "Contributing detection rules and detection tests" section of the contributing guide](CONTRIBUTING.en.md#contributing-detection-rules-and-detection-tests) (ground every indicator in observable fact, state the limits, pass static validation, and include a reproducible test).

## First run

You need Docker Desktop or Docker Engine with Compose v2. The current source is built inside containers, so Go and Node.js do not have to be installed on the host. The first build needs an internet connection to download images and dependencies.

Replace the URL below with **this repository's GitHub URL**.

```sh
git clone https://github.com/YOUR_ACCOUNT/YOUR_REPOSITORY.git artex-defense
cd artex-defense
./scripts/local-start.sh
```

1. On the [local first-run setup page](http://localhost:8787/setup/), create **your own administrator password**. No shared login or default password is provided. The page asks for the setup token: when you started with `./scripts/local-start.sh` it is `ARTEX_SETUP_TOKEN` in `.env.local`; otherwise it is the value printed in the server log.
2. To use vulnerability assessment or the AI investigation, configure your own connection under **System → LLM settings**. The repository contains no provider API keys.
3. Register targets that you own or are authorized to assess. The standard deployment starts only **ARTEX and PostgreSQL**; it does not install a practice target app or Splunk.

The script generates the database password and the login signing key locally. The app opens at [http://localhost:8787](http://localhost:8787), and by default the app and recording-proxy ports are published on `127.0.0.1` only. Changing ports that are already in use, and the operating commands, are covered in the [local run guide](docs/local-development.md) (Japanese).

**The standard entry point for this extension is `./scripts/local-start.sh`.** The legacy `docker-compose.yml` and `install.sh` at the repository root preserve the upstream installation path; they are not the standard commands for running the current extension.

## Full build (including attack simulation)

> **Japanese-edition note:** this section is an addition that summarizes how the defense-only default build differs from the full build.

`./scripts/local-start.sh` with no arguments, and the distributed artifacts, are defense-only. The attack-simulation APIs return `404` and do not appear in the UI. No runtime environment variable or setting enables them.

To use attack simulation against targets you own or are authorized to assess, build and start the full image:

```sh
ARTEX_OFFENSIVE=1 ./scripts/local-start.sh
```

In this configuration, agent commands (Bash, interactive shells, stdio MCP servers, and script-type custom tools) run in a separate container (`runner`). The only way out of `runner` is the recording proxy. Traffic outside the allow rules cannot leave, even from tools that ignore proxy settings (such as `nmap`) ([RFC 0004](docs/rfcs/0004-command-runner.md), Japanese). Compared with before, the following changes:

- Traffic recording cannot be switched off, because the recording proxy is the only place that judges traffic against the allow rules.
- TCP other than HTTP and HTTPS (`nmap -sT`, `ssh`, `nc`, and so on) reaches only the targets the task's allow rules permit, when the command is prefixed with `proxychains`. Example: `proxychains nmap -sT -Pn -n <target>`. The content of this traffic is not recorded.
- `ping`, UDP, and SYN scans (`nmap -sS`) are not available. The browser MCP reaches the targets the allow rules permit only inside a task.
- Chat commands that do not belong to a task cannot communicate outward. To examine an outside target, create a task.
- The agents' file tools (Read, Write, and so on) can read and write only the work folders of tasks and chats. `skills` is read-only.
- Register MCP servers that connect to external services as http or sse, not stdio.

In the full build, a task that attempts a forbidden operation is quarantined, and a task that keeps hitting refused operations has its traffic cooled down and is then quarantined ([RFC 0005](docs/rfcs/0005-task-quarantine.md), Japanese). The counts and durations for entering cool-down and quarantine can be changed with the server environment variables `ARTEX_CONTAINMENT_WINDOW_MIN`, `ARTEX_CONTAINMENT_DENIALS`, `ARTEX_CONTAINMENT_COOLDOWN_MIN`, `ARTEX_CONTAINMENT_REPEAT_WINDOW_MIN`, `ARTEX_CONTAINMENT_REPEATS`, and `ARTEX_CONTAINMENT_DURING`. The defaults and allowed ranges are in RFC 0005's "5b の設定と運用" (5b settings and operation) section. The server refuses to start with a value outside the range, and the mechanism cannot be disabled with 0 or similar. The compose files used by `ARTEX_OFFENSIVE=1 ./scripts/local-start.sh` (`docker-compose.local.yml`, `docker-compose.runner.yml`) do not pass these variables to the containers, so this configuration runs with the defaults. The LLM-judgment trial (RFC 0005's 5c) has no environment-variable settings.

A binary built from source with `-tags embedui,offensive` and run without this configuration does not execute agent commands (and does not start on anything other than Linux). To run commands in the same place as the server for development or testing, add `hostexec` to the build. In that case the egress is not restricted.

```sh
cd web && NEXT_PUBLIC_OFFENSIVE=1 npm run build:static && cd ..
go build -tags embedui,offensive,hostexec -o artex ./cmd/artex
```

To embed the frontend from `web/out` into the backend, follow `build.sh` and the [local run guide](docs/local-development.md) (Japanese).

## UI language

> **Japanese-edition note:** this section is an addition that explains how the language is chosen.

`./scripts/local-start.sh` with no arguments starts with the **Japanese UI**. The UI language is fixed **at build time**.

| Value | Language |
| --- | --- |
| `ja` (default) | Japanese |
| `zh`, `ko`, and unknown values | Fall back to Japanese (retired) |

```sh
# Docker (the standard path)
./scripts/local-start.sh                 # Japanese by default

# Development: frontend
cd web && npm run dev
```

- The Japanese strings are in `web/messages/ja.json`. The Chinese catalog `zh.json` and the Korean catalog `ko.json` have been removed.
- The backend's error messages, investigation-report boilerplate, and log notifications are also in Japanese. Whether `ARTEX_LOCALE` is unset, `ko`, or an unknown value, the backend runs in Japanese.
- The agents' internal reasoning prompts stay in the original language regardless of the UI language, to preserve their decision-making performance.

## Running and testing

```sh
# Build and run the current source
./scripts/local-start.sh

# Extension integration tests against a separate temporary PostgreSQL and mock model/Splunk services
./scripts/local-test.sh

# Stop only the real app; local data is kept
docker compose --env-file .env.local -f docker-compose.local.yml stop
```

The integration tests use a temporary database in the `artex-purple-test` project and clean up the test containers when they finish. They run without a real LLM key or a production Splunk account. `local-start.sh` performs the static UI build and the Go build. The [deployment and fresh-checkout verification procedure](docs/release.md) (Japanese) collects the criteria for excluding confidential and production data and the commands to reproduce the check.

## Usage guides and exercise evidence

The following documents are in Japanese.

- [The 2026-10-11 release and the current scope](RELEASE_NOTES.md): the included features, actual verification results, and notes on fresh installation and uploading to GitHub.
- [Documentation index](docs/README.md): the documents under `docs/`, listed by purpose.
- [AegisLoop usage guide](docs/aegisloop.md): real attacks, log collection, candidate improvements, new reruns, the APIs, and the existing offline evaluation.
- [AegisLoop UI verification](docs/evidence/aegisloop-mvp.md): saving independent cases, evaluating synthetic rules, and the implementation limits.
- [Source analysis and development scope](docs/aegisloop-source-analysis.md): call relationships, reuse and extension points, and follow-up requirements.
- [Defense validation](docs/purple-validation.md): retests, file/Splunk evidence, and what the judgments mean and where they stop.
- [Agent-driven incident investigation](docs/cert-investigation.md): **1. prepare the log evidence → 2. AI investigation**, follow-up searches, budget, citations, stopping, and history.
- [Local runs and exercises](docs/local-development.md): first-run setup, log collection and export, and tests.
- [Optional WAF/Splunk exercise environment](docs/purple-lab.md): comparing detection, blocking, and misses against a separate Juice Shop target.
- [Egress firewall (nftables)](docs/egress-firewall.md): an optional setup that restricts traffic leaving the containers to destinations allowed on the host side.
- [Optional Attack Range installation](docs/attack-range.md): installs the official management API and web UI into local Docker; distinct from building Windows/Linux cloud exercise servers.
- [AWS Windows loop connection](docs/aws-windows-loop.md): an optional bridge that connects an existing exercise environment to this web app. It covers the scheduled-task chain, the contrast with normal business activity, the variant re-check, and the three earlier Atomic scenarios. It is separate from the official management UI on port 4321.
- [Evidence from real local screens](docs/evidence/README.md): screens for vulnerabilities, defense validation, investigation preparation, and investigation progress, and the scope that was checked.

The latest integrated UI and the AWS before/after comparison are shown in [The web UI in operation](#the-web-ui-in-operation) above. Below are earlier defense-validation and incident-investigation screens left from the course of extending the features. The full captures and the limits of the judgments are collected in the [evidence guide](docs/evidence/README.md).

<details>
<summary>Show the earlier defense-validation and incident-investigation screens</summary>

**Defense validation from files:** detection records were confirmed with two audit events and two alerts, but whether the attack was blocked cannot be judged because the evidence is insufficient.

![Detection and blocking judgment of a file-evidence-based defense validation](docs/evidence/images/02-defense-validation.png)

**Starting from log-evidence preparation:** specify the target, time range, and paths from files or Splunk, save, and then start the AI investigation.

![Log-evidence preparation screen of an incident investigation](docs/evidence/images/03-investigation-setup.png)

**A real AI run history:** a run the user stopped after the model had been called twice. There were zero log searches, and the hypotheses below are not the result of a completed analysis.

![An AI investigation stopped by the user, with the saved hypotheses](docs/evidence/images/04-investigation-trace.png)

</details>

The Juice Shop in the published evidence is a **separately launched practice target** used to check the features; it is not part of the product's installation. AWS is likewise a separate environment for a temporary demonstration and evidence, and building long-lived service infrastructure is not a goal of this project. No production database, raw logs, LLM keys, or JWT keys are distributed. The mock-Splunk tests verify the connection, scope restrictions, and evidence preservation. **They do not prove a real corporate Splunk connection or detection accuracy.** The published real AI-investigation histories ended in a user stop or at the run limit, so they are not presented as examples of a run completing or of a confirmed compromise.

## Documentation of the underlying project

What follows is the description and reference documentation of the existing ARTEX Korean edition. The links and the main section headings are preserved. Read the pre-localization demo screens, the per-model evaluations, and the upstream installation methods as distinct from this extension's verification results and recommended run path.

---

> ## 🚨 Security & misuse warning — read this first
>
> **This repository is published for use only within authorized environments, and only to build defensive and detection capabilities.**
>
> ARTEX is an autonomous offensive tool powerful enough to carry an attack from reconnaissance through intrusion to data exfiltration with little human involvement, so the harm from misuse is correspondingly large. In October 2026, several Korean news outlets reported that investigators had found indications the upstream ARTEX was used in personal-data breaches targeting Korean financial institutions; the related investigation is ongoing. This Japanese edition is not published to help attackers. Its purpose is to help defenders understand how such autonomous AI attacks work and build the capability to detect and block them.
>
> - **Unauthorized use can be illegal.** Do not run any scanning, probing, or exploitation against systems you do not own or for which you lack explicit written authorization. In Japan, rendering a computer available for restricted use by entering someone else's identification code, or by entering information or a command that evades an access-control function, can violate the **Act on Prohibition of Unauthorized Computer Access** (不正アクセス行為の禁止等に関する法律). Damaging a computer used in someone's business, or causing it to operate contrary to its intended purpose and thereby obstructing that business, can violate the **Penal Code**, Article 234-2 (電子計算機損壊等業務妨害). Handle personal information within the scope where the **Act on the Protection of Personal Information** (個人情報の保護に関する法律) applies.
> - **Do not target live services or other parties' assets.** Verify only in learning, research, and locally isolated environments you own (deliberately vulnerable targets such as OWASP Juice Shop or DVWA).
> - **Read it from a defender's point of view.** This repository also compiles defensive and detection material, such as detection signatures and hardening checklists, for autonomous AI attacks. → **[Defense & Detection Guide](docs/defense-en.md)** (also in [Japanese](docs/defense.md))
>
> If you do not agree to this warning and to the [license and disclaimer](#license-and-disclaimer) below, do not download or use this repository.

---

> **This Japanese edition builds on the Korean edition of the Chinese open-source project [Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX) (AGPL-3.0) and makes Japanese the default for user-facing output.** To preserve the agents' decision-making performance, the internal reasoning prompts are kept in the original language. Findings, summaries, reports, and chat replies are in Japanese. The rationale is explained in ["Why build on the Korean edition"](#why-build-on-the-korean-edition) below.

ARTEX is a system in which several LLM-driven agents autonomously run a penetration test: they **break goals down on their own, execute real tools, and accumulate discovered assets and vulnerabilities into a graph** as they go. A single Go binary ships with the Next.js frontend embedded, and all data is stored in PostgreSQL.

---

## ⚠️ Read first — authorized use and legal notice

> 📘 The project's purpose, what counts as "white hat," permitted and prohibited uses, and responsible disclosure are set out in the [white-hat policy](docs/whitehat-policy.md) (Japanese). Read it before performing any active operation.

ARTEX may be used **only against targets you own or for which you have explicit written authorization.** Any scanning, probing, or exploitation beyond the authorized scope can be illegal. Below is a summary of the Japanese laws that correspond to the conduct this sentence describes. Do not read it as saying that every scan is immediately a crime. Check the laws of the place where the target is located separately as well.

- Using a telecommunications line to make a computer available for use that an access-control function restricts, by entering someone else's identification code or by entering information or a command that evades that function, is prohibited by the **Act on Prohibition of Unauthorized Computer Access** (不正アクセス行為の禁止等に関する法律, Act No. 128 of 1999). The Act does not, by its terms, treat port scanning in general, without access control involved, as a crime.
- Damaging a computer or electromagnetic record used in another person's business, or giving a computer false information or an unauthorized command so that it operates contrary to its intended purpose and obstructs that business, can constitute **Penal Code** Article 234-2 (obstruction of business by damaging a computer; 電子計算機損壊等業務妨害).
- A personal information handling business operator that handles personal information is subject to the **Act on the Protection of Personal Information** (個人情報の保護に関する法律). Where a penetration test may touch personal information, keep its acquisition, viewing, retention, and deletion within that authorization and that Act, even when authorized.
- Use this for **learning, research, and verification in locally isolated environments.** Before targeting any live external system, you must secure written authorization and an agreed scope and time window.

Full license terms, usage restrictions, and the disclaimer are in the [License and disclaimer](#license-and-disclaimer) section below. Using this tool constitutes your agreement to those terms.

---

## Why build on the Korean edition

Upstream ARTEX has its prompts, UI, and documentation entirely in Chinese, which made it cumbersome for Korean users to read the results and share them with a team. The Korean edition this project builds on aimed at the points below. This Japanese edition keeps the same boundary — the brain stays in the original language and only the user-facing output is translated — with Japanese as the output language.

- **Translate the output** — the findings, fact summaries, final reports, and chat replies that agents output to a human are translated. Commands, payloads, code, URLs, and raw logs are needed for analysis and are left in their original form. The Korean edition outputs these in Korean; this Japanese edition outputs them in Japanese by default.
- **Preserve performance** — the internal reasoning prompts (the behavioral instruction body) that drive the agents' judgment are **not** translated. Behavior benchmarked in the original language is kept intact, and only the output language is changed, avoiding the quality drift that translation introduces.
- **State the legal boundaries** — this Japanese edition names the Act on Prohibition of Unauthorized Computer Access for unauthorized access, Penal Code Article 234-2 for damaging computers in a way that obstructs business, and the Act on the Protection of Personal Information for handling personal information. Read them together with the "use only within your authorized scope" warning.
- **Support the Korean domestic stack** — the LLM provider can be swapped from a frontier model to an OpenAI-compatible endpoint (Korean-made or open models). See [Configuration](#configuration) below.

> The boundaries and design policy of this localization are documented in more detail in the repository's working notes. To make it easy to diff against the upstream repository, the original Chinese document is preserved as [`README.zh.md`](README.zh.md).

> **Japanese-edition note:** in addition to the UI and the backend responses, the output language of the agents' work products is also steered to Japanese (the internal reasoning prompts stay in the original language). See [UI language](#ui-language) for details.

---

## Screenshots

The three screens below show the current Japanese UI (re-captured on 2026-11-29). The data is the demo data of the mock preview (`NEXT_PUBLIC_MOCK=1`): every target is the fictional `acme.com` and private address ranges. All three screens appear only in the build that includes attack simulation.

<p align="center">
  <img src="screenshots/ja/dashboard.png" width="900" alt="Assessment status: the attack-simulation overview"><br>
  <sub><b>Assessment status</b> (診断の状況) — active tasks, confirmed findings, asset nodes, LLM token spend, and the activity feed on one screen.</sub>
</p>

<p align="center">
  <img src="screenshots/ja/findings.png" width="900" alt="Findings list"><br>
  <sub><b>Findings</b> — results aggregated by severity, status, asset, and owning task, exportable to CSV.</sub><br>
  <sub>Finding <b>titles</b> are model-generated, so English can creep in, pulled along by the target app and its technical terms (see [Model selection and output language](#model-selection-and-output-language)). The titles and descriptions in this image are mock demo data.</sub>
</p>

<p align="center">
  <img src="screenshots/ja/chat.png" width="900" alt="Human-in-the-loop chat"><br>
  <sub><b>Chat</b> — a human steps into the autonomous run to inject hints while the agent summarizes its progress in Japanese.</sub>
</p>

All of the original (Chinese UI) screens are available in [`README.zh.md`](README.zh.md#截图预览).

---

## Quick start (Docker Compose)

This extension uses the local Compose configuration, which builds the current source directly, as its standard path.

```sh
./scripts/local-start.sh
```

On first run, set the administrator password at [http://localhost:8787/setup/](http://localhost:8787/setup/). Follow [First run](#first-run) above and the [local run guide](docs/local-development.md) (Japanese).

The existing `docker-compose.yml` is a reference configuration that assumes the upstream image. It does not pull an image by default: an image published by a third party would receive the database connection details and the API keys, so if you use it, set `ARTEX_IMAGE` to a name pinned by digest (`name@sha256:…`). In this setup `jwt.key` (the key that signs logins and encrypts stored API keys) lives in its own volume, `artex-keys`. The key stays in that volume only with an image built from this fork's code: the upstream image does not read the key location setting (`ARTEX_KEY_DIR`), so with it the key is replaced every time the container is recreated. If you already run this setup, carry the key over before recreating the container (see "コンテナで動かすとき" in [RFC 0006](docs/rfcs/0006-secrets-at-rest.md), Japanese). `install.sh` does not install Docker for you, and the database it creates is published on `127.0.0.1` only. To run or deploy the extension's features from source, choose the script above, which uses `Dockerfile.local` and `docker-compose.local.yml`. This project does not guarantee that the upstream image or releases are still distributed.

### Other installation methods

The upstream install script (`./install.sh`) and the precompiled binaries are the underlying project's installation methods. For deploying and exercising this extension, use **`./scripts/local-start.sh`** above. The upstream instructions are preserved in the "安装" (Installation) section of [`README.zh.md`](README.zh.md#安装) (in Chinese).

The manual source build below is a reference procedure for developers who manage Go, Node.js, and PostgreSQL themselves. Unlike the standard Docker path, it requires you to provide the database connection and the execution tools separately.
- **Single-binary build from source:**

  ```bash
  cd web && npm ci && npm run build:static && cd ..   # 1) static frontend build
  rm -rf server/webui/dist && mkdir -p server/webui/dist && cp -a web/out/. server/webui/dist/   # 2) sync into the embed directory (avoids nesting on rebuild)
  CGO_ENABLED=0 go build -tags embedui -o artex ./cmd/artex   # 3) compile with the frontend embedded
  ./start.sh                                          # → http://localhost:8787
  ```

> The `npm ci` in step 1) installs the devDependencies the build needs (e.g. `@tailwindcss/postcss`). If your shell has `NODE_ENV=production` set, `npm ci` skips devDependencies and the build fails with `Error: Cannot find module '@tailwindcss/postcss'`; in that case install with `npm ci --include=dev`.

> Launch with `start.sh` (`start.bat` on Windows) rather than running `./artex` directly. That script is a supervisor that restarts the program based on its exit code, and it also handles the UI's "one-click update."

> To use it from another PC or a smartphone, listen on HTTPS. `./start.sh -addr :8787 -tls-auto` creates a self-signed certificate automatically and serves HTTPS. See [transport encryption](docs/transport-encryption.md) (Japanese) for details.

The in-app one-click update checks the official GitHub Release (`/releases/latest`) of this repository, [Elysia20220909/artex-JP-plus](https://github.com/Elysia20220909/artex-JP-plus/releases), not upstream Autumn-27/ARTEX. When there is no official release yet, it shows only "まだ正式なリリースがありません" (no official release yet) and no global-proxy hint. It shows the same while the repository is private (it checks without authentication, so the one-click update works only after the repository is public). The proxy hint appears only when GitHub actually cannot be reached.

The assets it accepts match what `./build.sh --release` produces: for tag `v1.2.3`, `artex-1.2.3-<os>-<arch>.zip` (without the leading `v`) and a `SHA256SUMS` file listing each zip. Drafts and prereleases are not covered by `releases/latest`. The publishing procedure is in [the release section of MAINTAINING.en.md](MAINTAINING.en.md#9-the-release-pipeline).

When you call the update API directly, give `POST /api/update/apply` a JSON body naming the tag you obtained from the confirmation screen or `/api/update/check`, in the form `{"target":"v1.2.3"}`. If the tag changed after you checked, review the latest content before running it again.

---

## Configuration

**Database** (`config.json`, or override with the `ARTEX_PG_DSN` environment variable):

```json
{
  "database": {
    "host": "127.0.0.1", "port": 5432,
    "user": "artex", "password": "yourpass",
    "dbname": "artex", "sslmode": "disable"
  }
}
```

**LLM:** `export ANTHROPIC_API_KEY=sk-...` (or `OPENAI_API_KEY`), or enter it on the UI's "LLM settings" page. Optional environment variables: `ARTEX_LLM_PROVIDER` / `ARTEX_LLM_MODEL` / `ARTEX_LLM_BASE_URL` / `ARTEX_LLM_PROXY`. To use a Korean-made or open model, point `ARTEX_LLM_BASE_URL` at an OpenAI-compatible endpoint.

**Concurrency:** the number of worker agents spawned per task is adjustable under "System settings" (default 3).

**Common flags:** `./start.sh -addr :8787 -proxy :8788` — `-addr` serves the frontend and API, `-proxy` is the traffic-recording proxy port.

**UI language:** `ARTEX_LOCALE` (default `ja`; the retired `zh` and `ko` also give Japanese). The frontend reads it at build time and the backend at startup. (**Japanese-edition note**)

### Model selection and output language

Localization of the output is **steered by a prompt directive (`langDirective()` in `agent/prompt.go`), not enforced by a hard-coded cap.** So how consistently the output stays in the instructed language depends on the model's capability, the role, and the context. If you need a different output language, adapt that directive.

- **Use a capable frontier model.** In a short validation run that applied only the production directive against a local isolated sandbox, the default model `claude-opus-4-8` kept user-facing output in the instructed language (Korean, in the Korean edition) across all four roles — planner, worker, reporter, and an authorized-sandbox planning request — with no refusals. `gpt-4o` also stayed in the instructed language on the same scenarios. A cheaper, smaller model (for example `gpt-4o-mini`), by contrast, let the report fall back to the original language (Chinese). Output-language quality tracks model capability directly, so use a capable model wherever a human reads the report.
- **Some role- and context-dependent drift remains.** Divergence shows up in role and output format more than in language itself. In particular, short outputs such as the worker's final one-sentence summary can expose the model's English chain-of-thought verbatim, and the structured fields of `report_finding` can lean toward English, pulled along by the target app and its technical terms. In an earlier run, `gpt-4o`'s planner situation summary also reverted to Chinese on some turns. Stating the output language explicitly in the task instruction raises the fidelity.
- **Give reasoning models a generous `max_tokens`.** A reasoning model that uses a separate thinking channel can spend a small response-token budget entirely on internal reasoning and leave the user-facing final answer empty. Here the answer itself disappears rather than the language, so set that LLM profile's `max_tokens` high enough.

> **Token-cap pitfall on the OpenAI-compatible path.** OpenAI-family models such as `gpt-4o` cap response tokens at 16,384. OpenAI-compatible requests, however, carry a larger default output cap (32,768), so leaving it unchanged makes every call fail with `400 (max_tokens is too large)`. In that case, **set that profile's `max_tokens` to 16,384 or lower on the LLM settings page.** Anthropic-family models (including the default `claude-opus-4-8`) allow 32,768 and do not hit this pitfall.

> **Japanese-edition note:** in this edition the output language described above is Japanese. Stating the output language in the task instruction raises the fidelity in the same way.

### Reverse-proxy deployment (HTTPS / expose only 443)

The frontend and the API/SSE are both served by the same backend port (default `:8787`), and the live activity stream connects **same-origin** by default. So there is no need to set `NEXT_PUBLIC_SSE_BASE` separately: expose only 443 to the public network and keep 8787 internal.

To prevent DNS rebinding, the API does not respond to Host names other than IP addresses and `localhost`. Set the public name the reverse proxy forwards (for example `artex.example.com`) in the `ARTEX_ALLOWED_HOSTS` environment variable (comma-separated). Without it, the API returns 403 and logs the rejected Host. The backend listens on `127.0.0.1:8787` by default, so specify `-addr` explicitly when a proxy on another host connects to it.

Login and password change are limited per client (five failures in a row start a lockout, from 30 seconds up to 15 minutes). By default the client is the address of the connection itself, and headers such as `X-Forwarded-For` are not read, because the sender can write anything in them. Behind a reverse proxy every user therefore has the proxy's address, and one person's failures lock everyone out. To prevent this, set the addresses or CIDR ranges of the reverse proxies that connect to ARTEX in the `ARTEX_TRUSTED_PROXIES` environment variable (comma-separated, for example `10.0.0.5`).

- Only for connections from those ranges, `X-Forwarded-For` is read from the right, and the first address outside the ranges is the client. With several proxies in a row, list every one of them.
- Configure the reverse proxy to append the address of the connection it received to `X-Forwarded-For`, or to overwrite the header (Nginx: `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`; Caddy does so by default). A proxy that only passes the user's own header through gives no protection.
- When the header is missing, cannot be read, or names only addresses inside the ranges, the address of the connection itself is used.
- List the proxies only. If a range also covers users (a whole office LAN, for example), those users can write the header and escape the limit.
- When the proxy runs on the same host and connects from `127.0.0.1` (or `::1`), list that address. Every process on the same host can then connect to ARTEX, write the header, and be counted against whatever address it writes. If the host has users or processes you do not trust, have the proxy connect from another address.
- A value that cannot be read stops the start. Host names are not accepted. A range that covers every address (`0.0.0.0/0`, `::/0`) also stops the start.
- Only this login limit uses the setting. Other checks, such as the Host check (`ARTEX_ALLOWED_HOSTS`), are unchanged.
- Clients that share an address (behind one NAT, or in one /64 for IPv6) still share one limit, as before.
- Remaining risk: the number of tracked clients is capped (10,000). Once the table is full, every client not yet tracked is counted against one shared entry. A successful login removes a client's entry, so a user without recent failures is normally not tracked. A client with many addresses (one IPv6 /48 holds 65,536 /64s) can fill the table and then lock the shared entry. Clients not yet tracked, the administrator included, may then be unable to log in or change the password. This lasts as long as the attack goes on (with no time limit), and after it stops, until the attacker's entries are forgotten (up to one hour). Meanwhile, each time the shared lockout ends, one person gets a single attempt, and that attempt locks the shared entry again even with the right password. The entries live only in memory, so restarting the server clears them if you cannot wait after the attack stops. The same holds when ARTEX is exposed directly.

SSE authentication uses the login cookie same-origin and the `Authorization: Bearer` header cross-origin. External clients should switch from the old URL-query authentication to header authentication. Keep the web UI and the backend on the same version, and reload any page that was already open after updating.

SSE holds a long-lived connection and keeps pushing events, so you **must disable buffering** in the reverse proxy. If you don't, the browser connects but receives no events (the activity stream appears stuck loading). An Nginx configuration example is in [`README.zh.md`](README.zh.md#反向代理部署https--只开放-443).

---

## System architecture

ARTEX is an **autonomous penetration system driven by LLM multi-agents.** It uses a single Go backend (with the Next.js frontend embedded) over PostgreSQL, and the agent capabilities are provided by the [`norma`](https://github.com/Autumn-27/norma) SDK. At its core is a **dual-graph structure** and the two autonomy mechanisms around it: process-level information exchange between workers, and the planner's multi-round shared todolist.

### Overall layers

```mermaid
flowchart TB
  subgraph FE["Frontend Next.js (embedded in the single binary via go:embed)"]
    UI["Dashboard · Tasks · Assets · Coverage graph · Traffic · Workspace · System settings"]
  end
  subgraph SRV["server (Go net/http)"]
    API["REST /api/*　JWT auth　SSE"]
    ENG["engine scheduling loop"]
    MGR["Manager　task/engine/store lifecycle"]
  end
  subgraph AG["agent (norma SDK)"]
    GO["goals　goal decomposition + scope extraction"]
    PL["planner　the only intent producer"]
    WK["worker　executor ×N"]
    MA["mainagent　human-in-the-loop"]
  end
  subgraph DB["PostgreSQL"]
    AGRAPH["Asset graph　assets / companies / task_scope"]
    EGRAPH["Exploration graph　exploration_nodes / anchors / activity"]
  end
  subgraph SUB["Supporting subsystems"]
    PROXY["traffic-recording proxy　MITM + CA recording"]
    GUARD["guard / intercept　tool approval gate"]
    ENR["enrich　async DNS / HTTP enrichment"]
    EXT["MCP · skills · memory · report"]
  end

  UI -->|HTTP| API
  API --> MGR --> ENG
  ENG --> PL
  ENG --> WK
  API --> MA
  API --> GO
  PL --> DB
  WK --> DB
  MA --> DB
  GO --> DB
  WK -->|"records the full Bash / HTTP process"| PROXY
  WK --> GUARD
  WK --> ENR
  PL -.-> EXT
  WK -.-> EXT
  MA -.-> EXT
```

- **Frontend** — the Next.js static build is embedded into the single binary with `go:embed`. It visualizes tasks, assets, exploration chains, and the coverage graph, and provides the human-in-the-loop chat.
- **server** — handles `net/http` routing, JWT auth, and SSE; the `Manager` owns the lifecycle of tasks, engines, and the DB store.
- **engine** — per task, runs one `plannerLoop` and N worker goroutines, handling intent assignment, timeouts, pause, and drain.
- **agent** — split into goals / planner / worker / mainagent; the `ToolSet` exposes the dual graph as LLM tools.
- **db** — stores the dual graph in PostgreSQL (pgx); the schema embedded via `go:embed` idempotently creates the tables on every startup.
- **support** — the recording MITM proxy, the approval gate, async enrichment, and MCP / skills / memory / report.

### The dual graph: exploration graph + asset graph

The system separates "what the target is" from "how far it has been tested" into two graphs that are independent yet linked by anchors.

- **Asset graph (globally shared)** — the source-of-truth asset store shared across tasks. Nodes are `root_domain / subdomain / ip / service / app / endpoint` and belong to a company. The parent-child relationships (domain → subdomain → service → endpoint) and the dedup keys are all computed by the program; agents submit only the raw information.
- **Exploration graph (independent per task)** — the "thinking and progress" of a single task. Nodes are `goal / intent / fact / finding / hint`, connected by edges such as `spawns / derived_from / yields / proves` to form lineage chains.
- **The two graphs are linked by anchors** — `exploration_anchors(node_id, asset_id)` pins intents, facts, and findings to concrete assets. This lets you query, from the exploration side, which asset a direction was attacking, and conversely which intent tested a given asset in this task and what facts it produced — in both directions.

```mermaid
flowchart LR
  subgraph EG["Exploration graph (per task · progress chain)"]
    direction TB
    G["goal"]
    I1["intent A"]
    F1["fact"]
    I2["intent B"]
    FD["finding"]
    G -->|spawns| I1
    I1 -->|yields| F1
    F1 -->|derived_from| I2
    I2 -->|proves| FD
  end
  subgraph AG["Asset graph (globally shared · source of truth)"]
    direction TB
    RD["root_domain"]
    SD["subdomain"]
    SV["service"]
    EP["endpoint"]
    RD --> SD --> SV --> EP
  end
  I1 -. anchor .-> SD
  F1 -. anchor .-> SV
  I2 -. anchor .-> EP
  FD -. anchor .-> EP
```

> Division of roles: the **planner** reads the state of the exploration graph and judges goals, emitting **intents** to the frontier only when there is a new direction not yet covered. A **worker** takes a **single intent**, executes it with real tools, writes the new assets/facts/findings into both graphs, and then stops. The asset graph is shared truth; the exploration graph is the per-task progress chain.

### The engine and the intent lifecycle (one closed exploration loop)

The engine is an **event-driven** closed loop. When the graph changes it wakes the planner; when the planner emits an intent a worker claims and executes it and writes the results; that write in turn triggers the next round. This cycle continues until a goal is proven (`prove_goal`).

```mermaid
sequenceDiagram
  autonumber
  participant EV as graph-change debounce
  participant P as planner
  participant FR as frontier intent queue
  participant W as worker
  participant PX as recording proxy
  participant DB as dual graph + activity

  EV-->>P: wake
  P->>DB: read state (graph_overview prefetch + coverage/scope)
  P->>FR: assign 0..N intents (with asset_ids)
  Note over P,FR: most wakes assign 0 — if there is no new direction, it ends
  W->>FR: claimNext to receive one intent
  W->>DB: fetch the intent's asset_ids source assets as initial info
  W->>PX: execute real tools (Kali / Bash / HTTP)
  PX-->>W: response (full process recorded + CA verification)
  W->>DB: record fact / asset / finding + step-by-step activity
  DB-->>EV: graph changed
  EV-->>P: wake again (closed loop)
```

### Process-level information exchange between workers

In deep exploration, valuable observations (a particular error, a response fragment, a hidden parameter) often arise during one worker's **execution process** without being recorded as a formal fact. To avoid duplicated effort and let later workers build on earlier observations, workers can **search the processes of other workers.**

- `search_all_worker_traces(q)` — search the execution processes of other workers in the same task by keyword (the worker's own intent steps are excluded automatically). Hits carry an `intent_id`.
- `list_worker_traces` / `get_worker_trace(intent_id, step_ids=[…])` — first see which workers ran, then pull the full content of specific steps of a given worker to exchange details.

This way, even when there is not yet a corresponding fact in the exploration graph, a later worker reuses observations from another's process. Information flows between workers at the "execution process" level while the boundaries stay intact (each worker still performs only its single assigned intent).

```mermaid
flowchart LR
  WA["worker A (intent #12)"] -->|"per-step activity"| ACT[("exploration graph · activity process store")]
  WB["worker B (intent #34)"] -->|"per-step activity"| ACT
  WC["worker C (intent #56)"] ==>|"① search_all_worker_traces(q)"| ACT
  ACT ==>|"② hits in A/B's steps (self excluded)"| WC
  WC ==>|"③ get_worker_trace(intent_id, step_ids)"| ACT
  ACT ==>|"④ return full process content"| WC
```

### The planner's multi-round shared todolist → a stable attack chain

A real attack chain is often an ordered sequence of mutually dependent steps (e.g., find an injection point → obtain credentials → lateral movement → privilege escalation), and dispatching them all in parallel at once would tangle them. So the planner holds a **planning todolist that persists per task and is shared across wakes.**

- The planner is event-driven, so it wakes whenever the graph changes, but **each wake is a fresh session.** The shared todolist records the serial attack chain **once** and then, across subsequent rounds, assigns intents **one step at a time in dependency order** (it does not unfold the whole chain ahead of time in a single round).
- Each round, it assigns an intent only to the next step whose prerequisite is done and whose depended-upon fact already exists, updating the list as it goes (marking fact-satisfied steps complete).

```mermaid
flowchart TB
  subgraph TODO["shared todolist (persists per task · resident across wakes)"]
    direction LR
    T1["1 injection point　[done]"]
    T2["2 obtain credentials　[in progress]"]
    T3["3 lateral movement　[awaiting prereq]"]
    T4["4 privilege escalation　[awaiting prereq]"]
    T1 -. prereq satisfied .-> T2 -.-> T3 -.-> T4
  end
  R1["round 1 wake　dispatch intent ①"] --> T1
  R2["round 2 (① yields fact)　dispatch intent ②"] --> T2
  R3["round 3 (② yields fact)　dispatch intent ③"] --> T3
```

This lets the attack chain progress reliably even in an "event-driven + stateless session" environment — without duplication and without going out of order. This is the core of how ARTEX completes multi-step attack chains autonomously.

---

## Development

Local development and testing:

```bash
./dev.sh    # backend (:8787) + traffic proxy (:8788) + frontend next dev (:5173) → http://localhost:5173
```

- Backend: `go run ./cmd/artex` (without `-tags embedui` the frontend is not embedded)
- Frontend: `cd web && npm run dev` (proxies `/api` to the backend, with hot reload)
- Tests: `go test $(./scripts/go-packages.sh)` (lists the same packages as `./...` without walking `web/node_modules`)
- Mock preview (no backend): `cd web && NEXT_PUBLIC_MOCK=1 npm run dev` (the mock demo data is in Japanese and covers only the attack-simulation side; investigations, log connections, and the improvement cycle are shown empty)

For other development topics (such as manual vulnerability re-verification), see the "开发" (Development) section of [`README.zh.md`](README.zh.md#开发).

The changes that the Korean edition and this Japanese edition add on top of upstream ARTEX are tracked in the [changelog (CHANGELOG.en.md)](CHANGELOG.en.md).

> **Japanese-edition note:** the tests pass with `go test $(./scripts/go-packages.sh)`. See the [local run guide](docs/local-development.md) (Japanese) for details.

---

## License and disclaimer

### Open-source license

This project is distributed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. The full terms are in the [LICENSE](LICENSE) file at the repository root. Only the English original has legal effect. An unofficial Japanese reference translation is in [LICENSE.ja.md](LICENSE.ja.md).

The code in `webfetch/` is copied, with changes, from part of [norma](https://github.com/Autumn-27/norma) (Copyright 2026 Autumn-27, Apache License 2.0). The full Apache License 2.0 text is in [webfetch/LICENSE-APACHE-2.0](webfetch/LICENSE-APACHE-2.0).

Anyone is free to use, modify, and distribute it, but **derivative works must also be released under AGPL-3.0.** In particular, if you modify this project and **provide it to users over a network (e.g., as an online service), you must make the corresponding complete source code available to those users.** The Korean edition and this Japanese edition likewise keep AGPL-3.0.

> ⚠️ **Important:** an open-source license itself does not restrict how the software may be used. The "Usage restrictions" and "Disclaimer" below are an additional covenant and a serious notice that the original author requires of users — please observe them.

### Usage restrictions

- Use this tool to **read and study the source code**, and to **verify its technical principles in a locally isolated environment.**
- Unless the target is one you own or for which you have **explicit written authorization**, do not scan, probe, exploit, or attack any website, online service, or connected system.
- Using it for illegal intrusion, data theft, denial of service (DoS), or any other destructive or criminal activity is strictly prohibited.
- You must comply with the laws on network security, data protection, and computer crime of the country or region where you and the target system are located. In Japan, where they apply, those include the Act on Prohibition of Unauthorized Computer Access, Penal Code Article 234-2, and the Act on the Protection of Personal Information.

### Disclaimer

This project is provided "AS IS" without any warranty, express or implied. The original author and contributors are not liable for any direct or indirect damage, data loss, system damage, or legal dispute arising from the use of this tool (regardless of whether it was used appropriately). **Downloading, installing, or using this project is deemed to constitute your having read, understood, and agreed to all of the above conditions.**

**All legal responsibility and consequences rest with the user.**

---

## Community documents

> **Japanese-edition note:** this section is an addition that collects links to the edition's community documents.

- [Code of Conduct](CODE_OF_CONDUCT.en.md)
- [Contributing guide](CONTRIBUTING.en.md)
- [Security policy](SECURITY.en.md)
- [AGPL-3.0 license (unofficial Japanese reference translation)](LICENSE.ja.md): only the English original, [LICENSE](LICENSE), has legal effect.

## Upstream project

- Upstream repository: [Autumn-27/ARTEX](https://github.com/Autumn-27/ARTEX)
- Original README (Chinese): [README.zh.md](README.zh.md)
- Original online demo (Chinese UI): [https://artex-demo.vercel.app/](https://artex-demo.vercel.app/)
- Korean edition this project builds on: [jiwoochris/artex-ko](https://github.com/jiwoochris/artex-ko)
- Agent SDK: [Autumn-27/norma](https://github.com/Autumn-27/norma)
