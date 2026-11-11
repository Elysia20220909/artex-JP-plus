// Package torpolicy は、Tor を経由・対象とする操作を拒否するための判定を集めた、
// 依存のない葉パッケージである（docs/whitehat-policy.md §2-3「監査性」、§2-6
// 「検知回避をしない」）。
//
// 許可された診断は、どこから来た操作かを対象の所有者が追えてこそ正当である。
// 出どころを隠す経路（Tor）と、所有も許可も証明できない対象（.onion）は、
// 本プロジェクトの用途に要らないので、3 つの入口で拒否する。
//
//   - 出口プロキシ: ProxyIsTor（設定の保存時・起動時の読み込み時）
//   - 診断対象:     HostIsOnion（スコープ登録時）
//   - ツール呼び出し: CommandUsesTor / InputTargetsOnion（guard の PreToolUse。
//     worker・chat に加え、planner・main agent のセッションにも床だけを掛ける）
//
// これは DB の遮断ルール（利用者が無効化・削除できる）とは別の、コード側の固定の
// 床である。設定で外せない。
//
// 限界（正直に書く）: 判定は文字列と既定ポートに基づく。別名にしたバイナリや
// 既定以外のポートで動かした Tor はすり抜ける。これは「うっかりと安易な悪用を
// 止める柵」であり、対象を限定する本命は段階 3 のスコープ allowlist である。
// Tor 出口ノード一覧との照合は、外部通信が要りローカル優先の設計と合わないため、
// 意図して入れていない。
package torpolicy

import (
	"encoding/json"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Tor の既定 SOCKS ポート（9050: tor デーモン、9150: Tor Browser）。
var torSocksPorts = map[string]bool{"9050": true, "9150": true}

// HostIsOnion は、ホスト名（ポート・スキーム・パスが付いていてもよい）が
// .onion のものかを返す。
func HostIsOnion(raw string) bool {
	h := strings.ToLower(strings.TrimSpace(raw))
	if h == "" {
		return false
	}
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	if i := strings.LastIndex(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.TrimSuffix(h, ".")
	return h == "onion" || strings.HasSuffix(h, ".onion")
}

// ProxyIsTor は、プロキシ URL が Tor を指すとみなせるかを返す。
// SOCKS 系スキームで既定の Tor ポート（9050 / 9150）を指す場合と、
// プロキシのホスト自体が .onion の場合が該当する。空文字（直結）は false。
func ProxyIsTor(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	if HostIsOnion(u.Hostname()) {
		return true
	}
	return strings.HasPrefix(strings.ToLower(u.Scheme), "socks") && torSocksPorts[u.Port()]
}

// RedactProxy は、ログに書くためにプロキシ URL から認証情報（user:pass@）を除き、
// scheme://host:port だけを返す。解析できない値は中身を出さず "(解析できない値)" にする。
func RedactProxy(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "(解析できない値)"
	}
	return u.Scheme + "://" + u.Host
}

var (
	// コマンドの先頭位置（行頭、または ; & | ( ` $( の直後）に置かれた Tor 系の
	// 実行ファイル。sudo / env VAR=… / パス付き（/usr/bin/tor）も拾う。
	reTorBinary = regexp.MustCompile(`(?i)(?:^|[;&|(\n` + "`" + `])\s*(?:(?:sudo|nohup|exec|command)\s+|env\s+(?:\S+=\S*\s+)*)*(?:[^\s;&|]*/)?(tor|torsocks|torify|tor-resolve)(?:\s|$|[;&|)])`)
	// SOCKS プロキシ URL が Tor の既定ポートを指す（curl -x socks5h://127.0.0.1:9050 など）。
	reTorSocksURL = regexp.MustCompile(`(?i)socks[45]?[ah]?://[^\s'"]*:(?:9050|9150)(?:[^0-9]|$)`)
	// curl の --socks5 / --socks5-hostname / --socks4a と、--proxy 無しで host:port を渡す形。
	reTorSocksFlag = regexp.MustCompile(`(?i)--socks[45]a?(?:-hostname)?[=\s]+['"]?[^\s'"]*:(?:9050|9150)(?:[^0-9]|$)`)
	// .onion を宛先とする URL（スキーム付き）。ログの検索語としての ".onion" は対象外。
	reOnionURL = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://(?:[^\s/'"@]*@)?[a-z0-9.-]*\.onion(?:[:/?#'"\s]|$)`)
)

// CommandUsesTor は、シェルコマンドが Tor を経由する・Tor を起動する・.onion へ
// 接続する形かを返す。該当したときは監査ログ向けの短い種別も返す。
func CommandUsesTor(cmd string) (bool, string) {
	switch {
	case strings.TrimSpace(cmd) == "":
		return false, ""
	case reTorBinary.MatchString(cmd):
		return true, "tor-binary"
	case reTorSocksURL.MatchString(cmd), reTorSocksFlag.MatchString(cmd):
		return true, "tor-socks-proxy"
	case reOnionURL.MatchString(cmd):
		return true, "onion-url"
	}
	return false, ""
}

// InputTargetsOnion は、URL を宛先として接続するツール（WebFetch、ブラウザーの
// navigate など）の入力 JSON で、最上位の "url" が .onion を指すかを返す。
// スキームの無い "abc.onion/path" も宛先として扱う。
func InputTargetsOnion(input []byte) bool {
	if len(input) == 0 {
		return false
	}
	var in struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return false
	}
	return HostIsOnion(in.URL)
}
