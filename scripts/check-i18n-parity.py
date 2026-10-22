#!/usr/bin/env python3
"""web/messages 의 로케일 카탈로그가 한국어 기준(ko.json)과 어긋나지 않는지 검사한다.

`ja.json` 처럼 ko.json 을 번역해 만든 카탈로그는 다음 세 가지가 ko.json 과 같아야 한다.

1. 키 집합: 누락된 키는 화면에서 키 이름이 그대로 노출되고, 남는 키는 죽은 번역이다.
2. ICU 자리표시자: `{count}`·`{kind, select, …}` 의 인자 이름이 바뀌면 값이 비거나 렌더가 깨진다.
3. 리치 텍스트 태그: `<b>…</b>`·`<terms>…</terms>` 같은 태그가 바뀌면 t.rich 가 실패한다.

추가로 일본어(ja) 카탈로그에는 한글이 남아 있으면 안 된다.

표준 라이브러리만 쓰고 네트워크에 접속하지 않는다.
실행: `python3 -I scripts/check-i18n-parity.py [메시지 디렉터리]`
(기본값은 저장소 루트의 `web/messages`.)
"""
import json
import os
import re
import sys

# 기준(ko)과 비교할 카탈로그. zh 는 상류 원문 보존용이라 키 구성만 같으면 된다.
TARGETS = ("ja", "zh")
HANGUL = re.compile("[ᄀ-ᇿ㄰-㆏가-힣]")
# `{name` 까지만 잡는다: 중첩된 ICU 본문 안의 문구는 번역되므로 인자 이름만 비교한다.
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

        # zh 원문은 자리표시자 구성이 다를 수 있어(상류 보존) 키 집합만 본다.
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
