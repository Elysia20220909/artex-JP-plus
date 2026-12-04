package server

import (
	"encoding/json"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/locale"
)

// 仮置き（RFC 0006 第 3 段階）：テストを先に入れて失敗を確かめるための形だけの実装。

var errMCPEnvUnreadable = locale.T("保存済みの環境変数・ヘッダーを復号できないため、この MCP サーバーにはつなぎませんでした")

func maskMCPEnv(raw json.RawMessage) json.RawMessage { return raw }

func mcpServerForResponse(m *db.MCPServer) *db.MCPServer { return m }

func prepareMCPSave(current, incoming *db.MCPServer) (json.RawMessage, bool, error) {
	return incoming.Env, false, nil
}

func logMCPEnvMigration(res db.MCPEnvMigration, err error) {}

func scopeSentryURLChangeBlocked(current *db.MCPServer, url, apiKey string) bool { return false }
