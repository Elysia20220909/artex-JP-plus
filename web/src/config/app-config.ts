import { resolveLocale } from "@/i18n/config";

import packageJson from "../../package.json";

// 既定のビルドは防御専用（RFC 0003）。攻撃シミュレーションの導線は、バックエンドを
// -tags offensive でビルドするときに、NEXT_PUBLIC_OFFENSIVE=1 を付けてビルドして出す。
export const OFFENSIVE = process.env.NEXT_PUBLIC_OFFENSIVE === "1";

const currentYear = new Date().getFullYear();

// ブラウザタブの題名と検索エンジン向けの説明。layout.tsx の静的 metadata に入り、
// すべてのページの <title> と <meta name="description"> に描かれる。有効な locale に合わせて
// 文言を選ぶ（いまは日本語だけ）。
// ja の題名はエムダッシュではなくコロンで「製品名: 説明」の形にする。
const META_BY_LOCALE = {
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
