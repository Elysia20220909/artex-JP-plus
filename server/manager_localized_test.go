package server

import "testing"

// manager.go のワークエージェント数設定の検証エラー文言を韓国語のまま保つ回帰防御
// テストである。韓国語の判定は F3a が作った assertKoreanError（ハングルを含む・中国語の漢字 0）を
// 再利用する。SetWorkers（n<=0）の分岐は m.pg.SetSetting に届く前に返るので、DB のない
// このホストでは空の Manager で実際に動かせる。誰かがこのリテラルを中国語に
// 戻すと、このテストは失敗する。
//
// 呼び出しグラフの判定（errWorkersPositive 定数のコメントを参照）: この文言は設定 PUT ハンドラー
// （server.go:3512 → writeErr 400）からだけ出る利用者専用であり、エージェントツール（actool）
// の経路がないので頭脳入力ではない。同じファイル 384 行の起動復旧エラーは運用者の起動
// ログの性格なので F3b の範囲外（原文を保つ）であり、このテストの対象ではない。
func TestSetWorkersErrorLocalized(t *testing.T) {
	err := (&Manager{}).SetWorkers(0)
	if err == nil {
		t.Fatal("워크 에이전트 수 0 은 거부되어야 합니다")
	}
	assertKoreanError(t, "set_workers_nonpositive", err.Error())
}
