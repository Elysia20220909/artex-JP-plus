# スクリーンショットの案内 (Screenshots)

日本語 · [English below](#english)

このフォルダには、別々の三つの画面の集まりが入っています。混ざって見えないよう、どちらが
何であるかを先に示します。

- **`ja/`: いまの日本語 UI のキャプチャ（2026-11-29）。** Mock のプレビュー
  （`cd web && NEXT_PUBLIC_MOCK=1 NEXT_PUBLIC_OFFENSIVE=1 npm run dev`）のデモデータを、
  幅 1440 × 高さ 900 で取ったものです。メイン文書 [`../README.md`](../README.md) と
  [`../README.en.md`](../README.en.md) が、この画像を使います。
- **`ko/`: 以前の韓国語 UI のキャプチャ。** 当時の韓国語ラベルのまま残しています。
  いまの文書からは使っていません。当時の画面を見るときは [`ko/`](ko/) を開いてください。
- **ルートの `*.png`: 上流の原文（中国語版）の UI キャプチャ。** 上流リポジトリと 1:1 で
  照合できるよう **原文のまま保存** したもので、保存した中国語 README
  [`../README.zh.md`](../README.zh.md) がこの画像を参照します。日本語・英語の文書では
  使いません。
- **`wx.png`: 上流の原作者の WeChat 公式アカウントの宣伝画像。**
  [`../README.zh.md`](../README.zh.md) が原文のまま描画されるよう、一緒に保存しました。
  この日本語版とは関係ありません。

要するに、ルートで中国語の画面が先に見えるのは上流の保存のためであり、**いまの日本語 UI の画面は
[`ja/`](ja/)、当時の韓国語 UI の画面は [`ko/`](ko/) の中にあります。** このリポジトリがなぜ原文を一緒に置くか（現地化の透明性・上流との
照合）は、防御・検知の位置づけと同じ文脈です。詳しい背景はルートの README を参照してください。

---

## English

This folder holds three separate sets of captures. To keep them from looking mixed, here
is what each one is.

- **`ja/` — captures of the current Japanese UI (2026-11-29).** They show the demo data of
  the mock preview (`cd web && NEXT_PUBLIC_MOCK=1 NEXT_PUBLIC_OFFENSIVE=1 npm run dev`) at
  1440 × 900. The main docs [`../README.md`](../README.md) and
  [`../README.en.md`](../README.en.md) use these images.
- **`ko/` — captures of the former Korean UI.** The labels on screen are still Korean.
  The current docs no longer use them. To see those historical screens, open [`ko/`](ko/).
- **The `*.png` files in the root — upstream (Chinese edition) UI captures.** They are
  **preserved as-is** so the fork can be diffed against the upstream repository 1:1, and
  the preserved Chinese README [`../README.zh.md`](../README.zh.md) references them. The
  Japanese and English docs do not use them.
- **`wx.png` — the upstream author's WeChat channel promo image.** Kept so that
  [`../README.zh.md`](../README.zh.md) still renders unchanged. It is unrelated to this
  Japanese edition.

In short, the Chinese screens you see first in the root are there for upstream
preservation; the **current Japanese UI screens live in [`ja/`](ja/) and the historical Korean
UI screens in [`ko/`](ko/).** See the root README
for why this fork keeps the originals alongside (localization transparency and upstream
comparison). The product language is Japanese.
