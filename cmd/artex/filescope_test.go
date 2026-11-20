package main

import (
	"path/filepath"
	"slices"
	"testing"
)

// RFC 0004 の 3c：ランナーを使う構成で、ファイルの道具に許す場所。ランナーに見せている
// 作業用フォルダーと skills に合わせ、data の全体（記録した通信、CA の秘密鍵）は含めない。
func TestFileScopeRoots(t *testing.T) {
	data := filepath.FromSlash("/app/data")
	skills := filepath.FromSlash("/app/skills")
	rw, ro := fileScopeRoots(data, skills)

	wantRW := []string{filepath.Join(data, "tasks"), filepath.Join(data, "sessions")}
	if !slices.Equal(rw, wantRW) {
		t.Errorf("read-write roots = %v, want %v", rw, wantRW)
	}
	// drafts：タスクを作る画面で添付したファイル。そのパスがタスクの説明に入る。
	wantRO := []string{skills, filepath.Join(data, "noa"), filepath.Join(data, "drafts")}
	if !slices.Equal(ro, wantRO) {
		t.Errorf("read-only roots = %v, want %v", ro, wantRO)
	}
	for _, r := range append(rw, ro...) {
		if r == data || r == filepath.Dir(data) {
			t.Errorf("root %s exposes the whole data or base dir", r)
		}
	}
}
