package server

import "testing"

// finding_traffic.go の利用者に見える HTTP エラー応答の文言を日本語のまま保つ回帰防御
// テストである。日本語の判定は F3a が作った assertJapaneseError（日本語の文字を含み、ハングルと簡体字だけの字は 0）を
// 再利用する。四つの文言を返す経路（findingTrafficAccess・bindFindingTraffic・
// editFindingTraffic）はすべて s.m.pg.GetFinding（DB）ゲートの後ろなので、DB のないこのホストでは
// 最後まで動かせず、定数そのものをピンする（goals_api・notify_api の DB ゲート
// 経路と同じやり方）。誰かがこのリテラルを中国語に戻すと、このテストは失敗する。
//
// readEvidencePreview の errors.New（offset/length の検証）・バイナリ本文のプレースホルダと
// roTool("get_finding_traffic") のツール説明は、エージェントツールの結果として戻る頭脳
// 入力なので、意図的に原文（中国語）を保ち、このテストの断言対象ではない。
func TestFindingTrafficErrorsLocalized(t *testing.T) {
	for _, c := range []struct {
		label, msg string
	}{
		{"inherited_readonly", errFindingTrafficInheritedReadonly},
		{"select_required", errFindingTrafficSelectRequired},
		{"version_required", errFindingTrafficVersionRequired},
		{"binding_ids_required", errFindingTrafficBindingIDsRequired},
	} {
		assertJapaneseError(t, c.label, c.msg)
	}
}
