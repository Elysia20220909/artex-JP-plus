import { getRequestConfig } from "next-intl/server";

import { type Locale, resolveLocale } from "./config";

// ロケール別のメッセージローダ。明示的な import マップにして、バンドラが messages/ 全体を
// context モジュールとして引き込まないようにする（ローカルにだけある zh.sources.json は除く）。
const loaders: Record<Locale, () => Promise<{ default: Record<string, unknown> }>> = {
  ko: () => import("../../messages/ko.json"),
  zh: () => import("../../messages/zh.json"),
  ja: () => import("../../messages/ja.json"),
};

// next-intl のリクエスト設定。i18n のパスルーティング（セグメント・ミドルウェア）を使わない構成なので、
// locale はここで直接決める。requestLocale は参照しないため動的レンダリングを起こさず、
// 原文の中国語は messages/zh.json、韓国語は messages/ko.json、既定の日本語は messages/ja.json に置く。
export default getRequestConfig(async () => {
  const locale = resolveLocale();
  const messages = (await loaders[locale]()).default;
  return { locale, messages };
});
