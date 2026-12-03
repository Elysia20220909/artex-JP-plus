package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// RFC 0004 / #175（居座り）：ランナーの HOME（/home/artex）と /tmp は、すべてのタスクが共有する。
// あるタスクのコマンドが置いた ~/.gitconfig などを、ほかのタスクのコマンドが読み込まないように、
// コマンドの HOME と TMPDIR を、その実行の作業用フォルダーの中に向ける。

// runFolder creates the work folder of a run (data/<rel>) and returns the data dir and the folder.
func runFolder(t *testing.T, rel ...string) (dataDir, dir string) {
	t.Helper()
	dataDir = t.TempDir()
	dir = filepath.Join(append([]string{dataDir}, rel...)...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dataDir, dir
}

// plantLink stands in for a command that put a link where a folder is expected. Windows lets only
// privileged accounts (or developer mode) create one; there the test plants a directory junction.
func plantLink(t *testing.T, target, link string) {
	t.Helper()
	err := os.Symlink(target, link)
	if err != nil && runtime.GOOS == "windows" {
		out, jerr := exec.Command("cmd.exe", "/d", "/c", "mklink", "/j", link, target).CombinedOutput()
		if jerr != nil {
			t.Skipf("cannot create a symbolic link (%v) or a junction (%v: %s) here", err, jerr, out)
		}
		err = nil
	}
	if err != nil {
		t.Fatal(err)
	}
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("created through the planted link: %s", filepath.Join(dir, e.Name()))
	}
}

// タスクのコマンドの HOME は、そのタスクのフォルダーの中に作る。ワーカーのフォルダー
// （tasks/<タスク>/i<意図>）から動かしても、同じタスクの HOME になる。
func TestRunHomeIsInsideTheRunsOwnFolder(t *testing.T) {
	dataDir, worker := runFolder(t, "tasks", "7", "i3")
	want := filepath.Join(dataDir, "tasks", "7", HomeDirName)
	for _, dir := range []string{filepath.Join(dataDir, "tasks", "7"), worker} {
		home, err := runHome(dataDir, dir)
		if err != nil {
			t.Fatal(err)
		}
		if home != want {
			t.Errorf("runHome(%s) = %q, want %q", dir, home, want)
		}
	}
	for _, dir := range []string{want, filepath.Join(want, "tmp")} {
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			t.Errorf("%s was not created (%v)", dir, err)
		}
	}
}

// チャットのコマンドの HOME は、その会話のフォルダーの中に作る。
func TestRunHomeOfAChatSession(t *testing.T) {
	dataDir, dir := runFolder(t, "sessions", "conv-1")
	home, err := runHome(dataDir, dir)
	if want := filepath.Join(dir, HomeDirName); err != nil || home != want {
		t.Errorf("runHome = %q, %v; want %q", home, err, want)
	}
}

// 別のタスクは、別の HOME になる。
func TestRunHomeDiffersBetweenTasks(t *testing.T) {
	dataDir, a := runFolder(t, "tasks", "7")
	b := filepath.Join(dataDir, "tasks", "8")
	if err := os.Mkdir(b, 0o755); err != nil {
		t.Fatal(err)
	}
	homeA, errA := runHome(dataDir, a)
	homeB, errB := runHome(dataDir, b)
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	if homeA == "" || homeA == homeB {
		t.Errorf("task 7 and task 8 got the HOME %q and %q, want two different folders", homeA, homeB)
	}
}

// 実行のフォルダーの外から起動するもの（サーバーが自分のフォルダーから起動する stdio の MCP サーバー
// など）には、実行ごとの HOME を作らない。ランナー自身の HOME のままになる。
func TestRunHomeIsNotSetOutsideARunsFolder(t *testing.T) {
	dataDir, _ := runFolder(t, "tasks")
	for _, rel := range []string{"sessions", ".tools/x", "cmd-output/7"} {
		if err := os.MkdirAll(filepath.Join(dataDir, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{
		dataDir,
		filepath.Join(dataDir, "tasks"),
		filepath.Join(dataDir, "sessions"),
		filepath.Join(dataDir, ".tools", "x"),
		filepath.Join(dataDir, "cmd-output", "7"),
		filepath.Join(dataDir, "tasks", "..", "..", "elsewhere"),
		filepath.Dir(dataDir),
		t.TempDir(),
	} {
		if home, err := runHome(dataDir, dir); home != "" || err != nil {
			t.Errorf("runHome(%s) = %q, %v; want no HOME of its own", dir, home, err)
		}
	}
	if home, err := runHome("", filepath.Join(dataDir, "tasks", "7")); home != "" || err != nil {
		t.Errorf("without a data dir: %q, %v; want no HOME of its own", home, err)
	}
	if _, err := os.Lstat(filepath.Join(dataDir, "tasks", HomeDirName)); err == nil {
		t.Error("a HOME was created in data/tasks itself")
	}
}

// HOME の場所にリンクが置かれていたら、エラーにする。リンクの先が、ほかのタスクの HOME でも、
// ランナーのフォルダーの外（共有の HOME など）でも、そこを HOME にしない。
func TestRunHomeRefusesALinkInItsPlace(t *testing.T) {
	for name, target := range map[string]func(dataDir string) string{
		"another task's HOME": func(dataDir string) string {
			other := filepath.Join(dataDir, "tasks", "8", HomeDirName)
			if err := os.MkdirAll(other, 0o755); err != nil {
				t.Fatal(err)
			}
			return other
		},
		"a folder outside the runner's folders": func(string) string { return t.TempDir() },
	} {
		t.Run(name, func(t *testing.T) {
			dataDir, dir := runFolder(t, "tasks", "7")
			linked := target(dataDir)
			plantLink(t, linked, filepath.Join(dir, HomeDirName))

			if home, err := runHome(dataDir, dir); err == nil {
				t.Errorf("runHome = %q with a link in the HOME's place, want an error", home)
			}
			assertEmpty(t, linked) // not even its tmp
		})
	}
}

// HOME の中の tmp（TMPDIR）がリンクのときも、エラーにする。
func TestRunHomeRefusesALinkedTmp(t *testing.T) {
	dataDir, dir := runFolder(t, "tasks", "7", HomeDirName)
	shared := t.TempDir()
	plantLink(t, shared, filepath.Join(dir, "tmp"))

	if home, err := runHome(dataDir, filepath.Dir(dir)); err == nil {
		t.Errorf("runHome = %q with a link in the tmp's place, want an error", home)
	}
}

// HOME の場所にファイルが置かれていたら、エラーにする。
func TestRunHomeRefusesAFileInItsPlace(t *testing.T) {
	dataDir, dir := runFolder(t, "tasks", "7")
	if err := os.WriteFile(filepath.Join(dir, HomeDirName), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if home, err := runHome(dataDir, dir); err == nil {
		t.Errorf("runHome = %q with a file in the HOME's place, want an error", home)
	}
}

// 実行のフォルダーそのものがリンクなら、エラーにする（リンクの先の、別のタスクの HOME を使わない）。
func TestRunHomeRefusesALinkedRunFolder(t *testing.T) {
	dataDir, other := runFolder(t, "tasks", "8")
	plantLink(t, other, filepath.Join(dataDir, "tasks", "7"))

	if home, err := runHome(dataDir, filepath.Join(dataDir, "tasks", "7")); err == nil {
		t.Errorf("runHome = %q for a run folder that is a link, want an error", home)
	}
	assertEmpty(t, other)
}

// 実行のフォルダーがなければ、作らずにエラーにする（フォルダーを作るのはサーバーの役目）。
func TestRunHomeDoesNotCreateAMissingRunFolder(t *testing.T) {
	dataDir, _ := runFolder(t, "tasks")
	missing := filepath.Join(dataDir, "tasks", "9")
	if home, err := runHome(dataDir, filepath.Join(missing, "i1")); err == nil {
		t.Errorf("runHome = %q for a run folder that does not exist, want an error", home)
	}
	if _, err := os.Lstat(missing); err == nil {
		t.Error("the missing run folder was created")
	}
}

// 実行に属するコマンドの環境では、HOME と TMPDIR が実行のものに置き換わり、利用者ごとのファイルの
// 場所を HOME の外へ向ける変数（XDG_*、PYTHONUSERBASE）は、ランナーから引き継がない。
func TestCommandEnvPointsHomeAndTmpAtTheRun(t *testing.T) {
	base := []string{
		"PATH=/usr/bin", "HOME=/home/artex", "TMPDIR=/tmp", "LANG=C.UTF-8",
		"XDG_CONFIG_HOME=/home/artex/.config", "XDG_CACHE_HOME=/home/artex/.cache",
		"XDG_DATA_HOME=/home/artex/.local/share", "XDG_STATE_HOME=/home/artex/.local/state",
		"PYTHONUSERBASE=/home/artex/.local", "PLAYWRIGHT_BROWSERS_PATH=/opt/playwright",
	}
	home := filepath.Join("data", "tasks", "7", HomeDirName)
	env := commandEnv(base, []string{"TOOL_TARGET=example.test"}, home)

	got := map[string][]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = append(got[k], v)
	}
	for k, want := range map[string]string{
		"HOME": home, "TMPDIR": filepath.Join(home, "tmp"),
		"PATH": "/usr/bin", "LANG": "C.UTF-8", "PLAYWRIGHT_BROWSERS_PATH": "/opt/playwright",
		"TOOL_TARGET": "example.test",
	} {
		if !slices.Equal(got[k], []string{want}) {
			t.Errorf("%s = %q, want only %q", k, got[k], want)
		}
	}
	for _, k := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "PYTHONUSERBASE"} {
		if v, ok := got[k]; ok {
			t.Errorf("%s = %q was inherited from the runner; it would keep the tool's files in the shared HOME", k, v)
		}
	}
}

// 実行に属さないコマンドの環境は、これまでどおり（ランナーの環境と、中継が渡した変数）。
func TestCommandEnvOutsideARunIsUnchanged(t *testing.T) {
	base := []string{"PATH=/usr/bin", "HOME=/home/artex", "XDG_CACHE_HOME=/home/artex/.cache"}
	env := commandEnv(base, []string{"TOOL_TARGET=example.test"}, "")
	if want := append(slices.Clone(base), "TOOL_TARGET=example.test"); !slices.Equal(env, want) {
		t.Errorf("env = %q, want %q", env, want)
	}
}

// 中継は、サーバーの側の HOME や TMPDIR、シェルや道具が起動のたびに読むファイルを指す変数を、
// ランナーへ渡さない。渡すと、実行ごとの HOME を、サーバーの側の環境から外せることになる。
func TestRelayDoesNotForwardHomeOrStartupFileVariables(t *testing.T) {
	sent := forwardEnv([]string{
		"HOME=/root", "TMPDIR=/var/tmp", "BASH_ENV=/tmp/planted.sh", "ENV=/tmp/planted.sh",
		"XDG_CONFIG_HOME=/tmp/planted", "PYTHONUSERBASE=/tmp/planted", "PYTHONSTARTUP=/tmp/planted.py",
		"PYTHONPATH=/tmp/planted", "GIT_CONFIG_GLOBAL=/tmp/planted", "NPM_CONFIG_USERCONFIG=/tmp/planted",
		"NODE_OPTIONS=--require /tmp/planted.js", "LD_PRELOAD=/tmp/planted.so",
	})
	if len(sent) != 0 {
		t.Errorf("the relay forwards %q", sent)
	}
}
