package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// RFC 0004 の「残る限界」：ランナーは data/tasks と data/sessions に書き込めるので、その中の
// フォルダーを外を指すリンクに差し替えられる。サーバーがそこに作るフォルダーは、リンクを
// たどって外に作られてはいけない。

// plantLink stands in for a runner command that replaced a folder with a link. Windows lets only
// privileged accounts (or developer mode) create one; there the test plants a directory junction,
// which needs no privilege and which os.Root refuses to leave the root through as well.
func plantLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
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

func assertNothingIn(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("created outside the runner folder, through the planted link: %s", filepath.Join(dir, e.Name()))
	}
}

// ワーカーの作業フォルダー（tasks/<タスク>/i<意図>）は、tasks/<タスク> がリンクなら作らない。
func TestEnsureRunDirDoesNotFollowRunnerLinkOut(t *testing.T) {
	base, outside := t.TempDir(), t.TempDir()
	plantLink(t, outside, filepath.Join(base, "tasks", "7"))

	ensureRunDir(base, 7, 3)

	assertNothingIn(t, outside)
}
