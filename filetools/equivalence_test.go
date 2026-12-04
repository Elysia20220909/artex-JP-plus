package filetools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"

	"github.com/Autumn-27/artex/egresstest"
)

func TestMain(m *testing.M) { os.Exit(egresstest.Run(m)) }

var toolNames = []string{"Read", "Write", "Edit", "MultiEdit", "LS"}

func normaTools() map[string]actool.CoreTool {
	return map[string]actool.CoreTool{
		"Read": actool.NewRead(), "Write": actool.NewWrite(), "Edit": actool.NewEdit(),
		"MultiEdit": actool.NewMultiEdit(), "LS": actool.NewLS(),
	}
}

func ourTools(s Scope) map[string]actool.CoreTool {
	return map[string]actool.CoreTool{
		"Read": NewRead(s), "Write": NewWrite(s), "Edit": NewEdit(s),
		"MultiEdit": NewMultiEdit(s), "LS": NewLS(s),
	}
}

// rootedAt は、dir だけを読み書きの根にする範囲である。
func rootedAt(dir string) Scope {
	return func() (bool, []string, []string) { return true, []string{dir}, nil }
}

// エージェントが読むもの（道具の名前、説明、引数）と、ハーネスが聞くもの（読むだけか、並べて
// 動かせるか、許可）は、norma の道具と同じ。
func TestToolsLookTheSameAsNormas(t *testing.T) {
	theirs := normaTools()
	for _, scope := range []Scope{nil, rootedAt(t.TempDir())} {
		ours := ourTools(scope)
		for _, name := range toolNames {
			o, n := ours[name], theirs[name]
			if o.Name() != n.Name() {
				t.Errorf("%s: name %q, norma has %q", name, o.Name(), n.Name())
			}
			if o.Description() != n.Description() {
				t.Errorf("%s: description differs from norma's", name)
			}
			if o.Prompt() != n.Prompt() {
				t.Errorf("%s: prompt differs from norma's", name)
			}
			if !reflect.DeepEqual(o.InputSchema(), n.InputSchema()) {
				t.Errorf("%s: input schema differs from norma's", name)
			}
			in := json.RawMessage(`{}`)
			if o.IsReadOnly(in) != n.IsReadOnly(in) || o.IsConcurrencySafe(in) != n.IsConcurrencySafe(in) {
				t.Errorf("%s: read-only or concurrency flag differs from norma's", name)
			}
			pc := permission.Context{}
			if !reflect.DeepEqual(o.CheckPermissions(context.Background(), in, pc), n.CheckPermissions(context.Background(), in, pc)) {
				t.Errorf("%s: permission decision differs from norma's", name)
			}
		}
	}
}

// seed は、突き合わせに使うフォルダーの中身を作る。
func seed(t *testing.T, dir string) {
	t.Helper()
	var big strings.Builder
	for i := 1; i <= 40000; i++ {
		fmt.Fprintf(&big, "line %d\n", i)
	}
	for _, d := range []string{"dir/sub", "emptydir"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"a.txt":     "alpha\nbeta\ngamma\nbeta\n",
		"empty.txt": "",
		"bin.dat":   "\x00\x01\x02",
		"long.txt":  strings.Repeat("x", 2500) + "\nshort\n",
		"big.txt":   big.String(),
		"dir/b.txt": "b",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// snapshot は、フォルダーの中身（パスと、ファイルなら中身）を返す。
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			out[rel] = "<dir>"
			return nil
		}
		b, err := os.ReadFile(p)
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func emptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
}

func call(tool actool.CoreTool, input string, tc *actool.ToolContext) string {
	res, err := tool.Call(context.Background(), json.RawMessage(input), tc)
	out, _ := json.Marshal(res)
	if err != nil {
		return "error: " + err.Error()
	}
	return string(out)
}

var equivalenceCases = []struct{ tool, input string }{
	{"Read", `{"file_path":"a.txt"}`},
	{"Read", `{"file_path":"a.txt","offset":2,"limit":2}`},
	{"Read", `{"file_path":"a.txt","offset":100}`},
	{"Read", `{"file_path":"dir/../a.txt"}`},
	{"Read", `{"file_path":"missing.txt"}`},
	{"Read", `{"file_path":"dir"}`},
	{"Read", `{"file_path":"bin.dat"}`},
	{"Read", `{"file_path":"empty.txt"}`},
	{"Read", `{"file_path":"long.txt"}`},
	{"Read", `{"file_path":"big.txt"}`},
	{"Read", `{"file_path":"big.txt","offset":5000,"limit":10}`},
	{"Read", `{"file_path":`},
	{"Write", `{"file_path":"new.txt","content":"hello"}`},
	{"Write", `{"file_path":"nested/deep/new.txt","content":"x"}`},
	{"Write", `{"file_path":"a.txt","content":"replaced"}`},
	{"Write", `{"file_path":"dir","content":"x"}`},
	{"Write", `{"file_path":"emptydir/f.txt","content":""}`},
	{"Edit", `{"file_path":"a.txt","old_string":"alpha","new_string":"ALPHA"}`},
	{"Edit", `{"file_path":"a.txt","old_string":"beta","new_string":"B"}`},
	{"Edit", `{"file_path":"a.txt","old_string":"beta","new_string":"B","replace_all":true}`},
	{"Edit", `{"file_path":"a.txt","old_string":"zzz","new_string":"y"}`},
	{"Edit", `{"file_path":"a.txt","old_string":"alpha","new_string":"alpha"}`},
	{"Edit", `{"file_path":"missing.txt","old_string":"a","new_string":"b"}`},
	{"MultiEdit", `{"file_path":"a.txt","edits":[{"old_string":"alpha","new_string":"A"},{"old_string":"gamma","new_string":"G"}]}`},
	{"MultiEdit", `{"file_path":"a.txt","edits":[]}`},
	{"MultiEdit", `{"file_path":"a.txt","edits":[{"old_string":"alpha","new_string":"A"},{"old_string":"zzz","new_string":"Z"}]}`},
	{"MultiEdit", `{"file_path":"a.txt","edits":[{"old_string":"beta","new_string":"B","replace_all":true}]}`},
	{"MultiEdit", `{"file_path":"missing.txt","edits":[{"old_string":"a","new_string":"b"}]}`},
	{"LS", `{}`},
	{"LS", `{"path":"dir"}`},
	{"LS", `{"path":"emptydir"}`},
	{"LS", `{"path":"missing"}`},
}

// 道具の結果と、フォルダーに残るものは、norma の道具と 1 バイトも変わらない。範囲を設定しない
// とき（名前で開く）も、範囲の根で開くときも、同じ入力で突き合わせる。どちらも同じフォルダーで
// 動かす（エラーの文に、フォルダーのパスが入るため）。
func TestOutputIsByteIdenticalToNormas(t *testing.T) {
	dir := t.TempDir()
	tc := &actool.ToolContext{WorkingDir: dir}
	theirs := normaTools()
	for mode, scope := range map[string]Scope{"by name": nil, "rooted": rootedAt(dir)} {
		ours := ourTools(scope)
		for _, c := range equivalenceCases {
			emptyDir(t, dir)
			seed(t, dir)
			want := call(theirs[c.tool], c.input, tc)
			wantFiles := snapshot(t, dir)

			emptyDir(t, dir)
			seed(t, dir)
			got := call(ours[c.tool], c.input, tc)
			if got != want {
				t.Errorf("%s %s %s: output differs from norma's\n ours: %.400s\nnorma: %.400s", mode, c.tool, c.input, got, want)
			}
			if gotFiles := snapshot(t, dir); !reflect.DeepEqual(gotFiles, wantFiles) {
				t.Errorf("%s %s %s: files left differ from norma's: %v", mode, c.tool, c.input, diffKeys(gotFiles, wantFiles))
			}
		}
	}
}

// rootedDisk.ReadDir は、os.ReadDir と同じく名前の順に並べる（disk の約束）。LS は自分でも
// 並べ直すので、道具の出力の突き合わせでは、ここを確かめられない。大文字で始まる名前は、名前の順
// （バイトの順）では先頭に、NTFS の返す順（大文字と小文字を区別しない）では末尾に来る。
func TestRootedReadDirIsSortedLikeOsReadDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.txt", "Zed.txt", "a.txt", "C", "_x", "10", "9"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	names := func(entries []fs.DirEntry, err error) []string {
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	want := names(os.ReadDir(dir))
	if got := names(rootedDisk{readWrite: []string{dir}}.ReadDir(dir)); !reflect.DeepEqual(got, want) {
		t.Errorf("rootedDisk.ReadDir = %v, os.ReadDir = %v", got, want)
	}
}

func diffKeys(a, b map[string]string) []string {
	var out []string
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// 写した元のファイルが変わったら、落とす。上の突き合わせは、用意した入力でしか比べないので、
// norma を上げたときに、比べていない所の変更を見落とす。落ちたら、norma の差分をこのフォルダーに
// 取り込み（範囲の根で開くことは保つ）、下の値を新しくする。tool.go は、always と allowReadOnly を
// 写した元である。
//
// 元のソースを読めない所（-trimpath でのビルド、vendor など）では飛ばす。ただし CI（環境変数 CI が
// ある所。GitHub Actions は CI=true にする）では、黙って通らないように落とす。
func TestNormaSourceIsTheVersionThisWasCopiedFrom(t *testing.T) {
	skip := func(format string, args ...any) {
		t.Helper()
		if os.Getenv("CI") != "" {
			t.Fatalf(format, args...)
		}
		t.Skipf(format, args...)
	}
	fn := runtime.FuncForPC(reflect.ValueOf(actool.NewRead).Pointer())
	if fn == nil {
		skip("cannot locate norma's source")
	}
	src, _ := fn.FileLine(fn.Entry())
	want := map[string]string{
		"files.go":     "02c1ba849a177a2c0e302ac9922dd357b30fc6020bf1a14c83372ab20141efe6",
		"multiedit.go": "13fa3526446f05c275e4ac12ce05cc68c8472fb672e4f108b60c87cd4b29fee6",
		"ls.go":        "9a16dd8237aee7081c8ed82c64077461acdb37c298aed8448367dab4fe6edb6d",
		"helpers.go":   "e600c5f3ad1b95cf035501164887c9df6e69cbc77b45857968d67d7425ae2fda",
		"tool.go":      "3127bd7857198c72e69ddd21030962a6ffe9e7295a8434d3063bd6d31013b099",
	}
	for name, sum := range want {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(src), name))
		if err != nil {
			skip("norma's source is not readable here (%v); the check runs where the module cache is", err)
		}
		got := sha256.Sum256(b)
		if hex.EncodeToString(got[:]) != sum {
			t.Errorf("norma's tool/%s changed since v0.4.4: re-diff it against filetools/, then update this hash", name)
		}
	}
}
