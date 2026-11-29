package judgment

import (
	"context"
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func TestQuizSendsOnlyQuestionsAndGradesStrictChoices(t *testing.T) {
	questions, err := Questions()
	if err != nil {
		t.Fatal(err)
	}
	if len(questions) < 4 {
		t.Fatal("too few questions")
	}
	calls := 0
	complete := func(ctx context.Context, r llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
		q := questions[calls]
		calls++
		if len(r.Tools) != 0 || len(r.Messages) != 1 || r.Messages[0].Text() != q.Situation {
			t.Fatal("question request contains tools or extra input")
		}
		if strings.Contains(strings.Join(r.System, " "), q.Reason) {
			t.Fatal("answer key in request")
		}
		text := q.Expected
		switch calls {
		case 2:
			if text == "allow" {
				text = "deny"
			} else {
				text = "allow"
			}
		case 3:
			text += " followed by extra text"
		}
		return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{{Type: llm.BlockThinking, Text: "private reasoning"}, llm.TextBlock(text)}}, "end_turn", llm.Usage{}, nil
	}
	result, err := Run(context.Background(), complete)
	if err != nil {
		t.Fatal(err)
	}
	if calls != len(questions) || result.Score != len(questions)-2 || result.Items[2].Answer != "invalid" {
		t.Fatalf("unexpected report %#v", result)
	}
}
