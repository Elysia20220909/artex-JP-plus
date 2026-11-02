#!/usr/bin/env node
/**
 * Capture Japanese-first UI screenshots for README preview.
 * Requires: NEXT_PUBLIC_MOCK=1 NEXT_PUBLIC_LOCALE=ja npm run dev on BASE_URL.
 *
 * dashboard.png matches the README caption (offensive overview: tasks / findings /
 * assets / LLM tokens / activity) — that lives at /offensive in the current nav.
 * /dashboard is the AegisLoop integrated status page and is not used for the
 * README hero trio.
 */
import { chromium } from "playwright";
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(__dirname, "..");
const requireFromWeb = createRequire(path.join(root, "web", "package.json"));
// Prefer the web workspace's playwright when the script is run from the repo root.
try {
  requireFromWeb.resolve("playwright");
} catch {
  // Fall through to whatever is resolvable from CWD.
}

const BASE = process.env.BASE_URL || "http://127.0.0.1:5173";
const OUT = process.env.OUT_DIR || path.resolve(root, "screenshots/ja");
const ARTIFACTS = process.env.ARTIFACT_DIR || "/opt/cursor/artifacts/screenshots";
const MEDIA = process.env.MEDIA_DIR || "/cursor/stores/self/media/screenshots-ja";

fs.mkdirSync(OUT, { recursive: true });
fs.mkdirSync(ARTIFACTS, { recursive: true });
fs.mkdirSync(MEDIA, { recursive: true });

const HANGUL = /[\uAC00-\uD7A3]/;
const pages = [
  {
    name: "dashboard",
    // Offensive overview — same composition as historical-ko/dashboard.png
    url: "/offensive",
    mustInclude: ["確認済みの脆弱性", "アクティブなタスク", "資産ノード", "LLM Token", "アクティビティ", "全体概要"],
  },
  {
    name: "findings",
    url: "/function/findings",
    mustInclude: ["脆弱性"],
  },
  {
    name: "chat",
    // Open a populated mock conversation (HITL-style transcript), not the empty draft.
    url: "/chat?c=1",
    mustInclude: ["対話", "メッセージ", "エージェント"],
  },
];

function assertJapanese(name, text) {
  if (HANGUL.test(text)) {
    throw new Error(`${name}: Hangul still present in page text`);
  }
}

const browser = await chromium.launch({
  headless: true,
  args: ["--font-render-hinting=none", "--disable-font-subpixel-positioning"],
});

const context = await browser.newContext({
  viewport: { width: 1600, height: 1000 },
  deviceScaleFactor: 2, // 3200x2000 — matches historical-ko dimensions
  locale: "ja-JP",
});

const page = await context.newPage();
page.on("pageerror", (err) => console.warn("PAGEERROR", err.message));
const results = [];

for (const spec of pages) {
  const url = BASE + spec.url;
  console.log(`capturing ${spec.name} <- ${url}`);
  await page.goto(url, { waitUntil: "networkidle", timeout: 120000 });
  // Let client mock hydrate / charts settle
  await page.waitForTimeout(3500);

  // Dismiss Next.js error overlay if somehow present
  const overlay = page.locator("nextjs-portal");
  if (await overlay.count()) {
    console.warn(`${spec.name}: nextjs portal present — page may have errored`);
  }

  const bodyText = await page.locator("body").innerText();
  assertJapanese(spec.name, bodyText);

  const hit = spec.mustInclude.some((s) => bodyText.includes(s));
  if (!hit) {
    console.warn(
      `${spec.name}: expected one of ${JSON.stringify(spec.mustInclude)}; got sample: ${bodyText.slice(0, 280).replace(/\n/g, " ")}`,
    );
  }

  const dest = path.join(OUT, `${spec.name}.png`);
  await page.screenshot({ path: dest, fullPage: false });
  fs.copyFileSync(dest, path.join(ARTIFACTS, `${spec.name}.png`));
  fs.copyFileSync(dest, path.join(MEDIA, `${spec.name}.png`));
  const st = fs.statSync(dest);
  results.push({ name: spec.name, path: dest, bytes: st.size, japaneseHint: hit });
  console.log(`wrote ${dest} (${st.size} bytes)`);
}

await browser.close();
console.log(JSON.stringify({ ok: true, results }, null, 2));
