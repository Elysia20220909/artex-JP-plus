# スクリーンショットの案内 (Screenshots)

日本語 · [English below](#english)

このフォルダには、別々の二つの画面の集まりが入っています。混ざって見えないよう、どちらが
何であるかを先に示します。

- **`ko/`: 以前の韓国語 UI のキャプチャ。** 画像そのものは翻訳できません。この日本語版では
  画面を取り直していないので、当時の韓国語ラベルのまま残しています。メイン文書
  [`../README.md`](../README.md) と [`../README.en.md`](../README.en.md) が
  この画像を使います。当時の画面だけを見るときは [`ko/`](ko/) を開いてください。
- **ルートの `*.png`: 上流の原文（中国語版）の UI キャプチャ。** 上流リポジトリと 1:1 で
  照合できるよう **原文のまま保存** したもので、保存した中国語 README
  [`../README.zh.md`](../README.zh.md) がこの画像を参照します。日本語・英語の文書では
  使いません。
- **`wx.png`: 上流の原作者の WeChat 公式アカウントの宣伝画像。**
  [`../README.zh.md`](../README.zh.md) が原文のまま描画されるよう、一緒に保存しました。
  この日本語版とは関係ありません。

要するに、ルートで中国語の画面が先に見えるのは上流の保存のためであり、**当時の韓国語 UI の画面は
[`ko/`](ko/) の中にあります。** このリポジトリがなぜ原文を一緒に置くか（現地化の透明性・上流との
照合）は、防御・検知の位置づけと同じ文脈です。詳しい背景はルートの README を参照してください。

---

## English

This folder holds two separate sets of captures. To keep them from looking mixed, here
is what each one is.

- **`ko/` — captures of the former Korean UI.** The images themselves were not
  re-rendered for this Japanese edition, so the labels on screen are still Korean.
  The main docs [`../README.md`](../README.md) and [`../README.en.md`](../README.en.md)
  use these images. To see those historical screens, open [`ko/`](ko/).
- **The `*.png` files in the root — upstream (Chinese edition) UI captures.** They are
  **preserved as-is** so the fork can be diffed against the upstream repository 1:1, and
  the preserved Chinese README [`../README.zh.md`](../README.zh.md) references them. The
  Japanese and English docs do not use them.
- **`wx.png` — the upstream author's WeChat channel promo image.** Kept so that
  [`../README.zh.md`](../README.zh.md) still renders unchanged. It is unrelated to this
  Japanese edition.

In short, the Chinese screens you see first in the root are there for upstream
preservation; the **historical Korean UI screens live in [`ko/`](ko/).** See the root README
for why this fork keeps the originals alongside (localization transparency and upstream
comparison). The product language is Japanese.
