# Upstream contribution: BLA verify evidence split (v1.5.3)

This directory packages a ready-to-apply contribution for
[`qybaihe/bla`](https://github.com/qybaihe/bla) (`bla-agents`).

## Changes
1. Split `bla verify` into **heuristic** / **runtimeEquivalence** / **empirical** evidence
2. Real runtime-equivalence checks (JS/TS/ASAR/WASM/SQLite/Safetensors/Python)
3. `bla redteam` + nightly required REA red-team workflow + README badge

## Apply onto bla

```bash
git clone https://github.com/qybaihe/bla.git
cd bla
git checkout -b cursor/verify-evidence-split-2a4c
git am ../artex-ko-plus/contrib/bla-upstream/bla-verify-evidence-split-1.5.3.patch
# or: git pull ../artex-ko-plus/contrib/bla-upstream/bla-verify-evidence-split-2a4c.bundle cursor/verify-evidence-split-2a4c
git push -u origin cursor/verify-evidence-split-2a4c
gh pr create --base main --head cursor/verify-evidence-split-2a4c \
  --title "feat(verify): split heuristic vs empirical evidence and require runtime checks" \
  --body-file ../artex-ko-plus/contrib/bla-upstream/PR_BODY.md
```

Verified: `npm run typecheck && npm run build && npm test` → 227/227 pass.
