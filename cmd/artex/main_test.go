package main

import (
	"bytes"
	"context"
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/locale/localetest"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
)

func TestShutdownContextPreservesNamedCause(t *testing.T) {
	signalCtx, signalCancel := context.WithCancel(context.Background())
	ctx, shutdown := shutdownContext(signalCtx)
	defer shutdown(nil)
	signalCancel()
	<-ctx.Done()
	if code, _, _, ok := agent.AbortReason(ctx); !ok || code != "shutdown" {
		t.Fatalf("code=%q ok=%v, want shutdown", code, ok)
	}
}

// TestPrintBannerLocalized verifies that the startup banner printed to stdout is
// Korean and carries no leftover CJK Han characters. This is the first thing a
// user sees when running ARTEX, so it must not stay in Chinese (backlog F11).
// The "[config] ..." log lines in run() are intentionally out of scope — they
// are logs, which the localization brief ranks lowest (backlog Z2).
func TestPrintBannerLocalized(t *testing.T) {
	out := captureStdout(t, func() { printBanner(":8787") })
	t.Logf("배너 샘플:\n%s", out)

	if ok := strings.TrimSpace(out) != ""; !ok {
		t.Fatal("배너가 비어 있다")
	}
	// ASCII 아트 줄은 제외하고, 문구가 있는 줄만 현재 로캘 기준으로 검사한다.
	for _, line := range strings.Split(out, "\n") {
		if strings.ContainsFunc(line, func(r rune) bool { return r > 0x2FF }) {
			localetest.Assert(t, "배너", line)
		}
	}

	for _, want := range []string{
		locale.T("자율 침투 테스트 시스템", "自律型ペネトレーションテストシステム"),
		locale.T("버전", "バージョン"),
		locale.T("수신 대기", "待ち受け"),
		":8787",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("배너에 %q 가 없다: %q", want, out)
		}
	}
}

// captureStdout redirects os.Stdout for the duration of fn and returns whatever
// fn wrote. printBanner uses fmt.Print*, which resolves os.Stdout at call time,
// so swapping it here captures the banner.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w

	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()

	fn()
	_ = w.Close()
	os.Stdout = orig
	return <-done
}
