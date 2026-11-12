package server

import (
	"net/http"
	"path"
	"strings"
)

// DefenseOnly は、攻撃シミュレーションを動かさない構成かどうか（RFC 0003）。
// cmd/artex が、ビルドタグ offensive のないビルドで起動時に一度だけ真にする。
var DefenseOnly bool

// 防御専用の構成で通す API。拒否リストにしないのは、上流の取り込みで増えた
// 攻撃系の経路が、ここに足さないかぎり既定のビルドに出ないようにするため。
var defenseOnlyAPI = []string{
	"/api/auth",
	"/api/health",
	"/api/stats",
	"/api/logs",
	"/api/update",
	"/api/settings",
	"/api/llm",
	"/api/notify",
	"/api/tokens",
	"/api/aegis",
	"/api/defensive",
	"/api/purple/sources",
	"/api/closed-loop/suggest",
	"/api/closed-loop/evaluate",
	"/api/closed-loop/iterations",
}

func defenseOnlyAllowed(p string) bool {
	p = path.Clean(p) // ServeMux と同じ正規化。"/api/defensive/../tasks" を許可扱いにしない
	for _, prefix := range defenseOnlyAPI {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

func defenseOnlyGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if DefenseOnly && !defenseOnlyAllowed(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
