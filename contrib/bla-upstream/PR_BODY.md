## Summary
- Split `bla verify` / `bla_verify` evidence into **heuristic** (local simulation), **runtimeEquivalence** (real load/execute compare), and **empirical** (sibling-REA red-team). Heuristic pass no longer claims real-REA proof.
- Add runtime-equivalence engine for JS/TS (Babel→CJS), ASAR, WASM, SQLite, Safetensors, and Python compile checks; `functionalIntegrityVerified` uses this.
- Add `bla redteam` / `bla_redteam`, `--empirical` / `--require-empirical`, nightly REA red-team workflow + README badge; PR CI requires empirical when sibling REA is present.

## Test plan
- [x] `npm run typecheck`
- [x] `npm run build`
- [x] `npm test` (227 tests)
- [ ] Nightly workflow against `morluto/rea` (requires REA checkout)
