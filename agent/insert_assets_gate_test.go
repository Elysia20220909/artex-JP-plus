package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// When the gate's rules cannot be read, the gate cannot judge, so insert_assets must refuse the
// whole call instead of treating every asset as allowed.
func TestInsertAssetsRefusesWhenGateRulesUnreadable(t *testing.T) {
	d := testDB(t)
	store, companies := d.Assets(), d.Companies()
	d.Close() // every later read fails, including the gate's rules

	ts := NewToolSet(nil, "")
	ts.SetAssetStore(store, companies)
	raw, _ := json.Marshal(map[string]any{"assets": []any{
		map[string]any{"type": "subdomain", "domain": "gate-unreadable.example.test"},
	}})
	res, err := ts.insertAssets().Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if text := res.Flatten(); !res.IsError || !strings.Contains(text, "资产拦截校验失败") {
		t.Fatalf("want a gate refusal, got IsError=%v: %s", res.IsError, text)
	}
}
