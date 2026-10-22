package notify

import (
	"errors"
	"strings"
	"testing"
)

// F4 ⑥: notify/mask.go・filter.go のユーザー向け文言（通知チャネル設定を保存・更新するとき
// server/notify_api.go が writeErr(400) でそのまま返す検証エラー）が韓国語で
// 漢字がないことをピン留めする。channel.go はユーザー向け文言がなく（すべてコメント）対象では
// ない。hasHan / hasHangul / assertKorean は notify_localized_test.go に定義されている。

// TestFilterValidateLocalized は min_severity を誤って入れたときの検証エラーを検査する。
// このエラーは保存・更新経路（server/notify_api.go:264・369）で 400 として見える。
func TestFilterValidateLocalized(t *testing.T) {
	err := Filter{MinSeverity: "hgih"}.Validate()
	if err == nil {
		t.Fatal("잘못된 최소 심각도인데 오류가 없습니다")
	}
	assertKorean(t, "Filter.Validate", err.Error())
	// low/medium/high/critical は設定 enum なので原文のまま残らなければならない。
	for _, tok := range []string{"low", "medium", "high", "critical"} {
		if !strings.Contains(err.Error(), tok) {
			t.Errorf("심각도 토큰 %q 가 사라졌습니다: %q", tok, err.Error())
		}
	}
	// 正しい値と空の値は通過しなければならない。
	if err := (Filter{MinSeverity: "high"}).Validate(); err != nil {
		t.Errorf("high 는 유효한데 오류가 났습니다: %v", err)
	}
	if err := (Filter{}).Validate(); err != nil {
		t.Errorf("빈 최소 심각도는 유효한데 오류가 났습니다: %v", err)
	}
}

// TestPrepareConfigUpdateUnknownKindLocalized は登録されていないチャネル種別で設定を
// 更新するときのエラー（server/notify_api.go:326 で 400）を検査する。
func TestPrepareConfigUpdateUnknownKindLocalized(t *testing.T) {
	_, err := PrepareConfigUpdate("definitely-not-a-channel", map[string]any{}, map[string]any{})
	if err == nil {
		t.Fatal("미등록 채널 유형인데 오류가 없습니다")
	}
	assertKorean(t, "PrepareConfigUpdate unknown kind", err.Error())
}

// TestDestinationChangedErrorLocalized は実際の経路で ErrDestinationChangedWithoutCredentials
// を引き起こす。webhook の宛先アドレス（url）だけを新しい値に変え、資格情報（headers）には
// 何も示さない PATCH である。サーバーはこれを 400 で返す。
func TestDestinationChangedErrorLocalized(t *testing.T) {
	_, err := PrepareConfigUpdate("webhook",
		map[string]any{
			"url":     "https://old.example.com/hook",
			"headers": map[string]any{"Authorization": "Bearer real-token"},
		},
		map[string]any{"url": "https://attacker.example.com/hook"},
	)
	if err == nil {
		t.Fatal("대상 주소를 바꾸고 자격 증명을 표태하지 않았는데 오류가 없습니다")
	}
	var de *ErrDestinationChangedWithoutCredentials
	if !errors.As(err, &de) {
		t.Fatalf("예상한 오류 유형이 아닙니다: %T", err)
	}
	assertKorean(t, "ErrDestinationChangedWithoutCredentials", err.Error())
	// 変わった宛先キーと欠けた資格情報キーの名前は設定フィールド名なので、メッセージにそのまま入らなければならない。
	if !strings.Contains(err.Error(), "url") || !strings.Contains(err.Error(), "headers") {
		t.Errorf("필드 키 이름이 누락됐습니다: %q", err.Error())
	}
}

// TestRejectMaskedInContainersLocalized は実際の経路で、構造体内部のマスキングセンチネル拒否を
// 引き起こす。headers（オブジェクトかつ資格情報フィールド）の中にマスキングセンチネル値を挟んだ PATCH である。
func TestRejectMaskedInContainersLocalized(t *testing.T) {
	_, err := PrepareConfigUpdate("webhook",
		map[string]any{},
		map[string]any{"headers": map[string]any{"Authorization": MaskedPrefix + ":…abc123"}},
	)
	if err == nil {
		t.Fatal("구조체 내부에 마스킹 센티넬을 끼워 넣었는데 오류가 없습니다")
	}
	assertKorean(t, "rejectMaskedInContainers", err.Error())
	// センチネルリテラル（__masked__）は、どの値が問題か運用者が分かるようメッセージに表示される。
	if !strings.Contains(err.Error(), MaskedPrefix) {
		t.Errorf("마스킹 센티넬이 메시지에 없습니다: %q", err.Error())
	}
}
