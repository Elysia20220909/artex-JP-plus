// 対応ロケールと既定値。このリポジトリの UI は日本語 "ja"。
// 上流との照合用に中国語 "zh" も残す。以前の "ko" は廃止し、指定されても ja に落ちる。
export const LOCALES = ["zh", "ja"] as const;
export type Locale = (typeof LOCALES)[number];
export const DEFAULT_LOCALE: Locale = "ja";

// 有効ロケールはビルド時に決める。静的エクスポート（next.config の output: "export"）と
// 両立させるため、cookies()・headers() のような動的 API は使わず環境変数だけを読む。
// NEXT_PUBLIC_LOCALE が空、または対応リスト外（廃止した ko を含む）なら既定の ja に落ちる。
export function resolveLocale(): Locale {
  const raw = process.env.NEXT_PUBLIC_LOCALE;
  return LOCALES.includes(raw as Locale) ? (raw as Locale) : DEFAULT_LOCALE;
}

// 日付・時刻の書式に使う BCP 47 タグ。有効ロケールに合わせて選ぶ。
// ビルド時に決まるので、静的エクスポートと両立する。
const DATE_LOCALE_BY_LOCALE: Record<Locale, string> = {
  zh: "zh-CN",
  ja: "ja-JP",
};

export const DATE_LOCALE = DATE_LOCALE_BY_LOCALE[resolveLocale()];

// React の外（lib/・API 層）で使う日本語の文言。next-intl のフックが使えない場所だけで使い、
// 画面文言は messages/ja.json に置く。zh ビルドでも、この経路の固定文言は日本語のままである。
export function byLocale(ja: string): string {
  return ja;
}
