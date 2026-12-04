package db

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/secretbox"
)

// 仮置き（RFC 0006 第 3 段階）：テストを先に入れて失敗を確かめるための形だけの実装。

// MCPEnvPurpose is the secretbox purpose of mcp_servers.env.
const MCPEnvPurpose = "mcp-server-env"

var (
	ErrNoMCPEnvBox  = errors.New("no encryption key is set for MCP server env")
	ErrMCPEnvSealed = errors.New(locale.T("MCP サーバーの環境変数・ヘッダーに「") + sealedConfigKey + locale.T("」という名前は使えません"))
)

func (d *DB) SetMCPEnvBox(b *secretbox.Box) { d.mcpEnvs = b }

func mcpEnvContext(id int64) []byte {
	return []byte("mcp_servers.env/" + strconv.FormatInt(id, 10))
}

func (d *DB) sealMCPEnv(id int64, raw json.RawMessage) (string, error) { return string(raw), nil }

func (d *DB) openMCPEnv(m *MCPServer) {}

func keepsStoredMCPEnv(m *MCPServer) bool { return false }

type MCPEnvMigration struct {
	Encrypted  int
	Unreadable []string
}

func (d *DB) EncryptLegacyMCPEnvs(ctx context.Context) (MCPEnvMigration, error) {
	return d.encryptLegacyMCPEnvs(ctx, nil, mcpEnvMigrationHooks{})
}

type mcpEnvMigrationHooks struct {
	beforeWrite func(id int64)
	afterWrite  func(id int64) error
}

func (d *DB) encryptLegacyMCPEnvs(ctx context.Context, onlyIDs []int64, hooks mcpEnvMigrationHooks) (MCPEnvMigration, error) {
	return MCPEnvMigration{}, nil
}
