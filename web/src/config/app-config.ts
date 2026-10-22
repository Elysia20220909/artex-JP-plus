import { resolveLocale } from "@/i18n/config";

import packageJson from "../../package.json";

const currentYear = new Date().getFullYear();

// ブラウザタブの題名と検索エンジン向けの説明。layout.tsx の静的 metadata に入り、
// すべてのページの <title> と <meta name="description"> に描かれる。有効な locale に合わせて
// 韓国語 (ko)・中国語 (zh)・日本語 (ja) を分ける。zh は上流との照合のため原文のまま残す。
// ko の題名はエムダッシュではなくコロンで「製品名: 説明」の形にする。
const META_BY_LOCALE = {
  ko: {
    title: "AegisLoop: 공격·방어 보안 운영",
    description: "ARTEX 기반 취약점 진단·침해 조사·공격 방어 개선 콘솔",
  },
  zh: {
    title: "AegisLoop — 攻防安全运营",
    description: "基于 ARTEX 的漏洞诊断、事件调查与攻防改进控制台",
  },
  ja: {
    title: "AegisLoop: 攻撃・防御セキュリティ運用",
    description: "ARTEX ベースの脆弱性診断・侵害調査・攻撃防御改善コンソール",
  },
} as const;

export const APP_CONFIG = {
  name: "AegisLoop",
  version: packageJson.version,
  copyright: `© ${currentYear}, ARTEX.`,
  meta: META_BY_LOCALE[resolveLocale()],
};
