package server

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// エージェントのコマンドはコンテナの中で動く。root のままだと /app の実行ファイルや
// artex.new を書き換えられ、次の起動でそのまま実行される（selfupdate.Bootstrap）。
func TestLocalContainerDoesNotRunAsRoot(t *testing.T) {
	dockerfile := repoFile(t, "Dockerfile.local")
	runtime := dockerfile[strings.LastIndex(dockerfile, "\nFROM "):]
	if !regexp.MustCompile(`(?m)^USER 1000:1000$`).MatchString(runtime) {
		t.Error("Dockerfile.local の実行用ステージが、root 以外の USER に切り替えていません")
	}
	// /app を実行ユーザーの所有にすると、非 root にした意味がなくなる。
	if regexp.MustCompile(`(?m)^(RUN .*chown|COPY --chown)`).MatchString(runtime) {
		t.Error("Dockerfile.local の実行用ステージが、ファイルの所有者を変えています")
	}

	compose := repoFile(t, "docker-compose.local.yml")
	for _, needle := range []string{
		`user: "${ARTEX_UID:-1000}:${ARTEX_GID:-1000}"`,
		"cap_drop: [ALL]",
		// ping は cap_net_raw 付きのファイルで、上限の集合に無いと実行そのものが拒否される。
		"cap_add: [NET_RAW]",
		"security_opt: [no-new-privileges:true]",
	} {
		if !strings.Contains(compose, needle) {
			t.Errorf("docker-compose.local.yml に %q がありません", needle)
		}
	}

	// 起動スクリプトは、ホストの利用者の UID を渡す（data/ と jwt.key を読み書きできるように）。
	if start := repoFile(t, filepath.Join("scripts", "local-start.sh")); !strings.Contains(start, "ARTEX_UID") {
		t.Error("scripts/local-start.sh が ARTEX_UID を渡していません")
	}
}

// 上流の導入スクリプト（参考用に残してある）は、危ない既定の動きをしない。
func TestInstallScriptsHaveSafeDefaults(t *testing.T) {
	install := repoFile(t, "install.sh")
	for _, banned := range []string{
		"get.docker.com", // ダウンロードしたスクリプトを root で実行しない
		"usermod",        // 利用者を docker グループ（root 相当）へ足さない
		"-p 5432:5432",   // DB を全インターフェースに公開しない
		".env.example",   // リポジトリに無いファイルを当てにしない
	} {
		if strings.Contains(install, banned) {
			t.Errorf("install.sh に %q が残っています", banned)
		}
	}
	for _, needle := range []string{"umask 077", "-p 127.0.0.1:5432:5432", "chmod 600 config.json"} {
		if !strings.Contains(install, needle) {
			t.Errorf("install.sh に %q がありません", needle)
		}
	}

	// 第三者のイメージは、運用者が名前（とダイジェスト）を指定したときだけ取得する。
	if compose := repoFile(t, "docker-compose.yml"); strings.Contains(compose, "autumn27/artex") || !strings.Contains(compose, "image: ${ARTEX_IMAGE:?") {
		t.Error("docker-compose.yml が、指定なしで上流のイメージを取得します")
	}
	for _, name := range []string{"install.sh", "update.sh"} {
		if script := repoFile(t, name); !strings.Contains(script, `"${ARTEX_IMAGE:-}"`) || strings.Contains(script, "docker compose pull || true") {
			t.Errorf("%s が、ARTEX_IMAGE の指定を確かめずにイメージを取得します", name)
		}
	}
}

// ダウンロードした内容を、確かめずにシェルへ流し込まない。
func TestDockerfilesDoNotPipeDownloadsIntoAShell(t *testing.T) {
	pipe := regexp.MustCompile(`\|\s*(ba)?sh\b`)
	for _, name := range []string{"Dockerfile", "Dockerfile.local"} {
		for line := range strings.SplitSeq(repoFile(t, name), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && pipe.MatchString(line) {
				t.Errorf("%s: %s", name, strings.TrimSpace(line))
			}
		}
	}
}
