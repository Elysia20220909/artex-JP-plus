// モックが返すデータの形を、画面が読むとおりに確かめる。
// 当てはまる経路がないと、モックは {} か [] を返す。画面が入れ子の値を読む API では、それだと画面ごと落ちる。
// 実行: `node --test "src/**/*.test.mjs"`（web ディレクトリで）
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { registerHooks } from "node:module";
import path from "node:path";
import test from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

// handler.ts は、`@/…` の別名と、拡張子のない相対パスで読み込む。どちらも Next のビルドが解決するもので、
// Node はそのままでは読めない。このテストの中だけ、同じ読み方を足す。
const src = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
function sourceFile(specifier, parentURL) {
  if (specifier.startsWith("@/")) return path.join(src, specifier.slice(2));
  if (specifier.startsWith(".") && parentURL?.startsWith("file:") && !path.extname(specifier))
    return path.resolve(path.dirname(fileURLToPath(parentURL)), specifier);
  return null;
}
registerHooks({
  resolve(specifier, context, nextResolve) {
    const file = sourceFile(specifier, context.parentURL);
    if (file !== null && existsSync(`${file}.ts`)) return nextResolve(pathToFileURL(`${file}.ts`).href, context);
    return nextResolve(specifier, context);
  },
});
const { mockHandle } = await import("./handler.ts");

const get = (apiPath) => mockHandle("GET", apiPath);

test("the overview has every count the dashboard cards read", async () => {
  const overview = await get("/aegis/overview");
  for (const [area, keys] of Object.entries({
    offensive: ["tasks", "active_tasks", "findings", "assets"],
    defensive: ["cases", "active_runs", "sources", "observed_events"],
    closed_loop: ["cycles"],
  })) {
    for (const key of keys) assert.equal(typeof overview[area]?.[key], "number", `${area}.${key}`);
  }
  assert.ok(!Number.isNaN(Date.parse(overview.generated_at)), "generated_at");
});

test("the notification metadata lists channel kinds and delivery statistics", async () => {
  const meta = await get("/notify/meta");
  assert.ok(meta.kinds?.length > 0, "kinds");
  for (const kind of meta.kinds) {
    assert.equal(typeof kind.kind, "string");
    assert.equal(typeof kind.default_rate_per_min, "number");
    assert.ok(Array.isArray(kind.secret_keys), `${kind.kind}.secret_keys`);
  }
  assert.equal(typeof meta.enabled, "boolean");
  assert.equal(typeof meta.defaults?.digest_interval_min, "number");
  for (const key of ["channels", "channels_on", "pending", "failed", "sent_today", "backlog_age_ms"])
    assert.equal(typeof meta.stats?.[key], "number", `stats.${key}`);
});

test("the attack-defense overview has statistics and a page of items", async () => {
  const overview = await get("/purple/overview?page=2&limit=10");
  for (const key of [
    "total_findings",
    "planned",
    "validated",
    "needs_revalidation",
    "detected",
    "missed",
    "blocked",
    "replayed",
    "replay_passed",
    "replay_needs_revalidation",
    "execution_total",
    "execution_detected",
    "execution_missed",
    "execution_blocked",
    "execution_inconclusive",
  ])
    assert.equal(typeof overview.stats?.[key], "number", `stats.${key}`);
  assert.equal(overview.total, overview.stats.total_findings);
  assert.equal(overview.page, 2);
  assert.equal(overview.limit, 10);
  // demo の脆弱性は 10 件より多く 20 件以下なので、2 ページ目は残りの分になる。
  assert.equal(overview.items.length, overview.total - 10);
  const firstPage = await get("/purple/overview?page=1&limit=10");
  const ids = [...firstPage.items, ...overview.items].map((item) => item.finding_id);
  assert.equal(new Set(ids).size, overview.total, "every finding appears once across the pages");
  for (const item of overview.items) {
    assert.equal(item.state, "unplanned");
    assert.ok(!Number.isNaN(Date.parse(item.updated_at)), "updated_at");
  }
});

test("a finding without a defense plan reads as unplanned", async () => {
  const defense = await get("/exploration/findings/f-1/defense");
  assert.equal(defense.state, "unplanned");
  assert.equal(defense.plan, null);
  assert.deepEqual(defense.validations, []);
});

test("empty AegisLoop lists keep the wrapper object the pages read", async () => {
  // どれもパスが s で終わるので、読み取りのフォールバックだと [] が返り、画面が .iterations などを読めずに落ちる。
  assert.deepEqual(await get("/closed-loop/iterations?limit=20"), { iterations: [] });
  assert.deepEqual(await get("/closed-loop/live-cycles"), { cycles: [] });
  assert.deepEqual(await get("/defensive/cases"), { cases: [], total: 0 });
});

test("AegisLoop evaluations and saves report that the demo cannot run them", async () => {
  // 書き込みのフォールバックの { ok: true } を結果として読むと、画面が .stats などを読めずに落ちる。
  // 画面はエラーなら文言を出すので、demo では評価も保存もせず、エラーで返す。
  for (const apiPath of [
    "/closed-loop/suggest",
    "/closed-loop/evaluate",
    "/closed-loop/iterations",
    "/defensive/cases",
    "/defensive/cases/preview",
  ])
    await assert.rejects(mockHandle("POST", apiPath, "{}"), /デモモード/, apiPath);
});

test("the always-ask approval record has the detail its panel shows", async () => {
  const history = await get("/intercept/history?decision_source=policy");
  assert.equal(history.items.length, 1);
  const detail = await get(`/intercept/history/${history.items[0].id}`);
  assert.equal(detail.decision_source, "policy");
  assert.equal(detail.audit?.initial_action, "ask");
  assert.ok(detail.audit.initial_reason, "initial_reason");
});
