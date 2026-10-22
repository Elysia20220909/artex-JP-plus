#!/usr/bin/env python3
"""web/messages のロケールカタログが、韓国語の基準（ko.json）とずれていないか検査する。

キーの基準は韓国語カタログ `ko.json` のままである。`ja.json` のように ko.json を訳して作った
カタログは、次の三つが ko.json と同じでなければならない。

1. キー集合: 欠けたキーは画面にキー名がそのまま出る。余ったキーは死んだ翻訳である。
2. ICU プレースホルダ: `{count}`・`{kind, select, …}` の引数名が変わると、値が空になるか描画が壊れる。
3. リッチテキストのタグ: `<b>…</b>`・`<terms>…</terms>` のようなタグが変わると t.rich が失敗する。

加えて、日本語（ja）カタログにハングルが残っていてはならない。

標準ライブラリだけを使い、ネットワークには接続しない。
実行: `python3 -I scripts/check-i18n-parity.py [メッセージディレクトリ]`
（既定はリポジトリルートの `web/messages`。）
"""
import json
import os
import re
import sys

# 基準（ko.json、韓国語カタログ）と比較するカタログ。zh は上流の原文保存用なので、キー構成だけ同じならよい。
TARGETS = ("ja", "zh")
HANGUL = re.compile("[ᄀ-ᇿ㄰-㆏가-힣]")
# `{name` までだけ取る。入れ子の ICU 本文の文言は訳されるので、引数名だけを比較する。
PLACEHOLDER = re.compile(r"\{\s*([A-Za-z0-9_]+)")
TAG = re.compile(r"</?([A-Za-z][A-Za-z0-9]*)\s*/?>")


def flatten(obj, prefix=()):
    for key, value in obj.items():
        path = prefix + (key,)
        if isinstance(value, dict):
            yield from flatten(value, path)
        else:
            yield ".".join(path), value


def load(path):
    with open(path, encoding="utf-8") as fh:
        return dict(flatten(json.load(fh)))


def main() -> int:
    if len(sys.argv) > 1:
        base = os.path.abspath(sys.argv[1])
    else:
        root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
        base = os.path.join(root, "web", "messages")

    ko = load(os.path.join(base, "ko.json"))
    problems = 0
    for name in TARGETS:
        path = os.path.join(base, f"{name}.json")
        if not os.path.exists(path):
            continue
        other = load(path)
        missing = sorted(set(ko) - set(other))
        extra = sorted(set(other) - set(ko))
        for key in missing:
            print(f"[{name}] 欠落: {key}")
        for key in extra:
            print(f"[{name}] 余分: {key}")
        problems += len(missing) + len(extra)

        # zh の原文はプレースホルダ構成が異なりうる（上流保存）ので、キー集合だけを見る。
        if name != "ja":
            print(f"[{name}] キー {len(other)} 件（基準 {len(ko)} 件）")
            continue
        for key in sorted(set(ko) & set(other)):
            src, dst = ko[key], other[key]
            if not isinstance(src, str) or not isinstance(dst, str):
                continue
            if sorted(PLACEHOLDER.findall(src)) != sorted(PLACEHOLDER.findall(dst)):
                print(f"[{name}] プレースホルダ不一致: {key}")
                problems += 1
            if sorted(TAG.findall(src)) != sorted(TAG.findall(dst)):
                print(f"[{name}] タグ不一致: {key}")
                problems += 1
            if HANGUL.search(dst):
                print(f"[{name}] ハングル残存: {key}")
                problems += 1
        print(f"[{name}] キー {len(other)} 件（基準 {len(ko)} 件）")

    if problems:
        print(f"\n問題 {problems} 件")
        return 1
    print("カタログは ko.json と一致しています。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
