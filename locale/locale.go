// Package locale は、バックエンドがユーザーに返す文言の言語を選ぶ。
//
// 決定はプロセス起動時に一度だけ、環境変数 ARTEX_LOCALE を読んで終わる（ウェブ UI が
// NEXT_PUBLIC_LOCALE をビルド時に選ぶのと同じ方式）。そのためパッケージ広域の変数
// （var errXxx = locale.T(...)）から呼んでも安全で、実行中の切り替えはサポートしない。
// 既定は "ja"（日本語）で、"ko"（韓国語）も明示すれば使える。それ以外の値は
// 未知の設定とみなし、既定の日本語に落ちる。
//
// 翻訳対象はユーザーに見える応答（エラーメッセージ・通知・レポート本文）だけである。
// エージェントの性能を左右する内部推論プロンプト（agent/prompt.go の行動指針本文）は
// このパッケージを使わず、原文のまま残す。
package locale

import "os"

// Lang は対応するロケール値である。
type Lang string

const (
	KO Lang = "ko"
	JA Lang = "ja"
)

// current は ARTEX_LOCALE を読んでロケールを固定する。パッケージ var の初期化時
// （プロセス起動時）に一度だけ評価されるよう、sync.Once ではなく素の var にする。
var current = resolve(os.Getenv("ARTEX_LOCALE"))

func resolve(v string) Lang {
	if Lang(v) == KO {
		return KO
	}
	return JA
}

// Current は、いまのプロセスが使うロケールを返す。
func Current() Lang {
	return current
}

// T はロケールに合う文言を選ぶ。ko は常に必須で、日本語訳がまだない箇所では
// ja 引数に ko と同じ文字列をそのまま置く（TODO に残さず、いったん韓国語が見える
// ようにして、静かに壊れるより目に付くようにする）。
func T(ko, ja string) string {
	if current == JA {
		return ja
	}
	return ko
}

// SetForTest はテスト専用にロケールを一時的に変える。返る関数を defer で呼び、
// 元の値に戻す。本番コードでは使わない（ロケールは起動時に一度だけ決まる、
// という設計をテストの外で壊さないため）。
func SetForTest(l Lang) func() {
	prev := current
	current = l
	return func() { current = prev }
}
