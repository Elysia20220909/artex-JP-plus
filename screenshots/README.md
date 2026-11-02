# スクリーンショットの案内 (Screenshots)

日本語 · [English below](#english)

このフォルダには、別々の画面の集まりが入っています。混ざって見えないよう、どちらが
何であるかを先に示します。

- **`ja/`: 現在の日本語 UI キャプチャ。** ルート README / README.en.md のプレビューが参照する
  既定経路です。ローカルの mock デモ（架空の `acme.com`）を `NEXT_PUBLIC_LOCALE=ja` で撮り直したものです。
  取り直し手順は [`../scripts/capture-ja-screenshots.mjs`](../scripts/capture-ja-screenshots.mjs) を参照してください。
- **ルートの `*.png`: 上流の原文（中国語版）の UI キャプチャ。** 上流リポジトリと 1:1 で
  照合できるよう **原文のまま保存** したもので、保存した中国語 README
  [`../README.zh.md`](../README.zh.md) がこの画像を参照します。
- **`historical-ko/`: 以前の韓国語 UI の履歴キャプチャ。** 画像そのものは翻訳できません。
  履歴として残すだけで、日本語版の既定プレビュー経路ではありません。当時の画面だけを
  見るときは [`historical-ko/`](historical-ko/) を開いてください。
- **`wx.png`: 上流の原作者の WeChat 公式アカウントの宣伝画像。**
  [`../README.zh.md`](../README.zh.md) が原文のまま描画されるよう、一緒に保存しました。
  この日本語版とは関係ありません。

要するに、**製品の利用者向け言語は日本語**です。文書のプレビューは `ja/` を使い、
ルートの中国語画面は上流照合用、`historical-ko/` は韓国語版当時の履歴です。

---

## English

This folder holds separate sets of captures. To keep them from looking mixed, here
is what each one is.

- **`ja/` — current Japanese UI captures.** Default preview path for the root README /
  README.en.md. Re-shot from the local mock demo (fictional `acme.com`) with
  `NEXT_PUBLIC_LOCALE=ja`. See [`../scripts/capture-ja-screenshots.mjs`](../scripts/capture-ja-screenshots.mjs).
- **The `*.png` files in the root — upstream (Chinese edition) UI captures.** They are
  **preserved as-is** so the fork can be diffed against the upstream repository 1:1, and
  the preserved Chinese README [`../README.zh.md`](../README.zh.md) references them.
- **`historical-ko/` — archive of the former Korean UI.** Kept as history only — not the
  Japanese-first preview path. Open [`historical-ko/`](historical-ko/) to view those screens.
- **`wx.png` — the upstream author's WeChat channel promo image.** Kept so that
  [`../README.zh.md`](../README.zh.md) still renders unchanged. It is unrelated to this
  Japanese edition.

In short, the **product language is Japanese**. Docs preview `ja/`; root Chinese screens
are for upstream comparison; `historical-ko/` is the Korean-edition archive.
