package sidequestion

import (
	"errors"
	"fmt"
	"github.com/Autumn-27/artex/locale/localetest"
	"testing"
)

// assertJapanese fails if msg is empty, carries a CJK Han ideograph (= leftover
// untranslated Chinese), or lacks Japanese script. ASCII field names and the
// "1–4000"-style ranges are fine; only Han marks an unlocalized string.
func assertJapanese(t *testing.T, label, msg string) {
	t.Helper()
	if msg == "" {
		t.Fatalf("%s: 空のメッセージ", label)
	}
	localetest.Fatal(t, label, msg)
}

// TestSideQuestionOutputsLocalized guards F21: every user-facing side-question
// (ちょっと質問) error and answer-text literal produced by this package must be Japanese.
// These surface through /api/.../side-questions into the chat ちょっと質問 panel, so a
// revert to Chinese here is a user-visible regression and must fail the build.
func TestSideQuestionOutputsLocalized(t *testing.T) {
	assertJapanese(t, "ErrContextBudget", ErrContextBudget.Error())
	assertJapanese(t, "errSideModelInterrupted", errSideModelInterrupted.Error())
	assertJapanese(t, "errSideNoAnswer", errSideNoAnswer.Error())
	assertJapanese(t, "msgSideToolUnavailable", msgSideToolUnavailable)
	assertJapanese(t, "errSideSummaryCallCap", errSideSummaryCallCap.Error())
	assertJapanese(t, "sideSummaryFailedPrefix", sideSummaryFailedPrefix)
	assertJapanese(t, "errSideSummaryIncomplete", errSideSummaryIncomplete.Error())
	assertJapanese(t, "errSideSummaryOverBudget", errSideSummaryOverBudget.Error())
	assertJapanese(t, "errSideHistoryCursor", errSideHistoryCursor.Error())
	assertJapanese(t, "errSideCompactionStalled", errSideCompactionStalled.Error())
}

// TestSideQuestionBudgetSentinelPreserved: localizing the message must not break
// callers that branch on the ErrContextBudget sentinel with errors.Is (see
// context_test.go, which relies on it after the recovery path gives up).
func TestSideQuestionBudgetSentinelPreserved(t *testing.T) {
	if !errors.Is(fmt.Errorf("prepare: %w", ErrContextBudget), ErrContextBudget) {
		t.Fatal("ErrContextBudget センチネルの識別(errors.Is)が壊れています")
	}
}

// TestSideQuestionBrainJapanese: the agent-brain prompts (answering instruction
// and summary instruction) must be Japanese in this edition.
func TestSideQuestionBrainJapanese(t *testing.T) {
	for _, c := range []struct{ label, text string }{
		{"instruction", instruction},
		{"summaryInstruction", summaryInstruction},
	} {
		localetest.Fatal(t, c.label, c.text)
	}
}
