package locale

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// agentTextGolden は、エージェントに返る文言の目録（testdata/agent_text.golden）である。
const agentTextGolden = "testdata/agent_text.golden"

type goldenEntry struct {
	file, class, text string
	line              int // 目録の中の行番号（失敗の表示用）
}

func readAgentTextGolden(t *testing.T) []goldenEntry {
	t.Helper()
	f, err := os.Open(agentTextGolden)
	if err != nil {
		t.Fatalf("目録を開けません: %v", err)
	}
	defer f.Close()
	var out []goldenEntry
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		// Windows で core.autocrlf=true のまま取得すると、行末が CRLF になる。
		line := strings.TrimSuffix(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.SplitN(line, "\t", 3)
		if len(cols) != 3 {
			t.Fatalf("%s:%d: 「ファイル<TAB>届く先<TAB>リテラル」の形ではありません: %q", agentTextGolden, n, line)
		}
		if cols[1] != "agent" && cols[1] != "both" {
			t.Fatalf("%s:%d: 届く先は agent か both です: %q", agentTextGolden, n, cols[1])
		}
		text, err := strconv.Unquote(cols[2])
		if err != nil {
			t.Fatalf("%s:%d: Go の文字列リテラルとして読めません: %v", agentTextGolden, n, err)
		}
		out = append(out, goldenEntry{file: cols[0], class: cols[1], text: text, line: n})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// stringLiterals は、Go のファイルにある文字列リテラルの値ごとの出現数を返す。
func stringLiterals(t *testing.T, path string) map[string]int {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s を読めません: %v", path, err)
	}
	counts := map[string]int{}
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if v, err := strconv.Unquote(lit.Value); err == nil {
				counts[v]++
			}
		}
		return true
	})
	return counts
}

// エージェントに返る文言（頭脳の入力）は、1 バイトも変えない。
//
// 目録にある原文が、目録の数だけ、そのファイルに文字列リテラルとして残っていることを確かめる。
// 原文を訳す・言い回しを直す・別のファイルへ移すと失敗する。画面の文言を日本語にするときは、
// 原文を locale.AgentError の第 1 引数にそのまま残せば、このテストは通る。
func TestAgentFacingTextIsByteIdentical(t *testing.T) {
	entries := readAgentTextGolden(t)
	if len(entries) == 0 {
		t.Fatal("目録が空です")
	}
	want := map[string]map[string]int{}
	first := map[string]map[string]goldenEntry{}
	for _, e := range entries {
		if want[e.file] == nil {
			want[e.file], first[e.file] = map[string]int{}, map[string]goldenEntry{}
		}
		want[e.file][e.text]++
		if _, ok := first[e.file][e.text]; !ok {
			first[e.file][e.text] = e
		}
	}
	for file, texts := range want {
		got := stringLiterals(t, filepath.Join("..", filepath.FromSlash(file)))
		for text, n := range texts {
			if got[text] < n {
				e := first[file][text]
				t.Errorf("%s:%d: %s の原文（%s）が %d 個あるはずが %d 個です。エージェントに返る文言は変えず、"+
					"表示を変えるなら locale.AgentError を使ってください: %q", agentTextGolden, e.line, file, e.class, n, got[text], text)
			}
		}
	}
}
