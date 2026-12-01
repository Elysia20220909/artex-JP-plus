package notify

import (
	"strings"
	"testing"
)

// RFC 0005: quarantine and cooldown are task events, not findings. The finding filters
// (severity, assets, vulnerability class, status changes) describe findings, so they must not
// drop a containment event; a channel scoped to some tasks still only hears about those tasks.

func TestContainmentEventIgnoresFindingFilters(t *testing.T) {
	strict := Filter{
		MinSeverity:      "critical",
		AssetIDs:         []int64{9},
		VulnClassInclude: []string{"sqli"},
	}
	for _, kind := range []string{EventTaskQuarantined, EventTaskCooldown} {
		if !Match(strict, Snapshot{Kind: kind, TaskID: 7}) {
			t.Errorf("%s was dropped by finding filters; a channel with a severity floor would never hear of a quarantine", kind)
		}
	}
}

func TestContainmentEventRespectsTaskScope(t *testing.T) {
	scoped := Filter{TaskIDs: []int64{1, 2}}
	if Match(scoped, Snapshot{Kind: EventTaskQuarantined, TaskID: 7}) {
		t.Error("a channel scoped to tasks 1 and 2 received the quarantine of task 7")
	}
	if !Match(scoped, Snapshot{Kind: EventTaskQuarantined, TaskID: 2}) {
		t.Error("a channel scoped to task 2 did not receive the quarantine of task 2")
	}
}

// Every channel prints Item.Label where a finding shows its severity. A containment item has no
// severity, so it must say what it is instead of an empty or made-up level.
func TestContainmentItemLabelIsNotASeverity(t *testing.T) {
	it := Item{Event: EventTaskQuarantined, Name: "task"}
	label := it.Label()
	if label == "" || strings.Contains(label, SeverityLabel("high")) || strings.Contains(label, SeverityLabel("critical")) {
		t.Fatalf("containment label = %q", label)
	}
	assertJapanese(t, "Item.Label(containment)", label)
	if got := (Item{Severity: "high"}).Label(); got != SeverityLabel("high") {
		t.Errorf("finding label changed: %q", got)
	}
	// The markdown channels (DingTalk, WeCom) put the label in the title and the line.
	body, _ := markdownBody(Message{Items: []Item{it}}, 0)
	if !strings.Contains(body, label) || !strings.Contains(markdownTitle(Message{Items: []Item{it}}), label) {
		t.Errorf("markdown does not show the containment label: %q", body)
	}
}
