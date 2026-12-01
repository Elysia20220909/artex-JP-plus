package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Autumn-27/artex/containment"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/notify"
)

// RFC 0005: quarantine and cooldown reach the notification channels people already configured,
// through the notification queue (notification_events). Only the task id, the task name, a
// reason category and the time go out. A notification that cannot be queued never lifts or
// weakens the containment; it is logged and recorded.

// recordingNotices is a local stand-in for the notification queue.
type recordingNotices struct {
	mu   sync.Mutex
	err  error
	sent []notify.Snapshot
}

func (r *recordingNotices) AddNotificationEvent(_ context.Context, kind string, findingID int64, snap notify.Snapshot) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return 0, r.err
	}
	if snap.Kind != kind || findingID != 0 {
		return 0, errors.New("snapshot kind or finding id does not match the event")
	}
	r.sent = append(r.sent, snap)
	return int64(len(r.sent)), nil
}

func (r *recordingNotices) snapshots() []notify.Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]notify.Snapshot(nil), r.sent...)
}

// fakeChannel is a local notification channel: it keeps what it was asked to send.
type fakeChannel struct{ got []notify.Message }

func (*fakeChannel) Kind() string                  { return "fake" }
func (*fakeChannel) Validate(map[string]any) error { return nil }
func (*fakeChannel) DefaultRatePerMin() int        { return 0 }
func (*fakeChannel) SecretKeys() []string          { return nil }
func (*fakeChannel) DestinationKeys() []string     { return nil }
func (c *fakeChannel) Send(_ context.Context, _ map[string]any, m notify.Message) (int, error) {
	c.got = append(c.got, m)
	return len(m.Items), nil
}

func TestContainmentSnapshotCarriesOnlyMinimalFields(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.FixedZone("JST", 9*3600))
	snap := containmentSnapshot(notify.EventTaskQuarantined, 7, "web scan", quarantineCategory("Bash"), at)
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"kind": true, "task_id": true, "name": true, "reason": true, "occurred_at": true}
	for key, v := range fields {
		empty := v == nil || v == "" || v == float64(0)
		if !allowed[key] && !empty {
			t.Errorf("the notification carries %s=%v; only the task id, name, reason category and time may go out", key, v)
		}
	}
	if fields["task_id"] != float64(7) || fields["name"] != "web scan" || fields["occurred_at"] != "2026-12-01T00:30:00Z" ||
		fields["reason"] != containmentReasonForbiddenCall {
		t.Errorf("snapshot = %s", raw)
	}
}

// The reason a guard gives is free text (the rule's message, the command). The notification
// gets a fixed category instead.
func TestQuarantineCategoryHidesFreeTextReason(t *testing.T) {
	if got := quarantineCategory("Bash"); got != containmentReasonForbiddenCall {
		t.Errorf("a forbidden call is categorised as %q", got)
	}
	if got := quarantineCategory("containment"); got != containmentReasonRepeatedDenials {
		t.Errorf("a quarantine by repeated denials is categorised as %q", got)
	}
}

func TestContainmentNoticeReachesFakeChannel(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 30, 0, 0, time.UTC)
	for _, kind := range []string{notify.EventTaskQuarantined, notify.EventTaskCooldown} {
		snap := containmentSnapshot(kind, 7, "web scan", containmentReasonRepeatedDenials, at)
		raw, _ := json.Marshal(snap)
		dl := &db.NotificationDelivery{ID: 1, Snapshot: raw, EventKind: kind}
		msg, err := (&Notifier{}).renderSingle(context.Background(), dl, "https://artex.example")
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		ch := &fakeChannel{}
		if _, err := ch.Send(context.Background(), nil, msg); err != nil {
			t.Fatal(err)
		}
		it := ch.got[0].Items[0]
		if it.Event != kind || it.FindingID != 0 || it.Severity != "" {
			t.Errorf("%s: item = %+v", kind, it)
		}
		if !strings.Contains(it.Title(), "web scan") || !strings.Contains(it.Summary, containmentReasonLabel(containmentReasonRepeatedDenials)) ||
			!strings.Contains(it.Summary, "2026-12-01T00:30:00Z") {
			t.Errorf("%s: the channel does not get the task, reason and time: %+v", kind, it)
		}
		if it.DetailURL != "https://artex.example/function/tasks/detail?id=7" {
			t.Errorf("%s: detail link = %q", kind, it.DetailURL)
		}
	}
	if containmentHeadline(notify.EventTaskQuarantined, "x", 7) == containmentHeadline(notify.EventTaskCooldown, "x", 7) {
		t.Error("quarantine and cooldown read the same")
	}
}

// A task without a name is still identifiable.
func TestContainmentNoticeNamesUnnamedTask(t *testing.T) {
	if got := containmentHeadline(notify.EventTaskCooldown, "", 12); !strings.Contains(got, "#12") {
		t.Errorf("unnamed task headline = %q", got)
	}
}

// A notification that cannot be queued is logged with the task and the event. It returns, so
// the caller's containment goes on.
func TestContainmentNoticeFailureIsLogged(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	m := &Manager{notices: &recordingNotices{err: errors.New("connection refused")}}
	m.announceContainment(&Task{ID: "7", Name: "web scan"}, notify.EventTaskQuarantined, containmentReasonForbiddenCall)
	if out := buf.String(); !strings.Contains(out, "7") || !strings.Contains(out, notify.EventTaskQuarantined) || !strings.Contains(out, "connection refused") {
		t.Errorf("the failed notification is not logged: %q", out)
	}
}

// A digest channel batches findings under a "new vulnerabilities" heading. A containment notice
// must not be counted as one: it goes out on its own.
func TestDigestKeepsContainmentNoticesOutOfBatches(t *testing.T) {
	finding := &db.NotificationDelivery{ID: 1, EventKind: notify.EventFindingCreated}
	held := &db.NotificationDelivery{ID: 2, EventKind: notify.EventTaskQuarantined}
	cooled := &db.NotificationDelivery{ID: 3, EventKind: notify.EventTaskCooldown}
	findings, notices := splitContainmentDeliveries([]*db.NotificationDelivery{finding, held, cooled})
	if len(findings) != 1 || findings[0] != finding {
		t.Errorf("findings = %v", deliveryIDs(findings))
	}
	if len(notices) != 2 || notices[0] != held || notices[1] != cooled {
		t.Errorf("containment notices = %v", deliveryIDs(notices))
	}
}

// The rest needs PostgreSQL (quarantineFixture skips without it); CI runs it.

func TestCooldownAndQuarantineAreQueuedForChannels(t *testing.T) {
	t.Setenv("ARTEX_CONTAINMENT_DENIALS", "2")
	t.Setenv("ARTEX_CONTAINMENT_DURING", "1")
	m, _, task, other := quarantineFixture(t)
	rec := m.notices.(*recordingNotices)
	id, _ := strconv.ParseInt(task.ID, 10, 64)
	for _, kind := range []string{"http", "socks5"} {
		_ = m.checkTaskEgress(id, "page.invalid", kind)
	}
	if !errors.Is(m.containment.Admit(id, nil), containment.ErrCooling) {
		t.Fatal("the task is not cooling; the test would prove nothing")
	}
	_ = m.checkTaskEgress(id, "page.invalid", "http")
	if _, held := task.QuarantineReason(); !held {
		t.Fatal("the task is not quarantined; the test would prove nothing")
	}
	got := rec.snapshots()
	if len(got) != 2 || got[0].Kind != notify.EventTaskCooldown || got[1].Kind != notify.EventTaskQuarantined {
		t.Fatalf("queued notices = %+v; want one cooldown, then one quarantine", got)
	}
	for _, snap := range got {
		if snap.TaskID != id || snap.Reason != containmentReasonRepeatedDenials || snap.OccurredAt == "" {
			t.Errorf("notice = %+v", snap)
		}
		if snap.TaskID == mustID(t, other) {
			t.Error("the bystander task was reported")
		}
	}
}

func TestForbiddenCallQueuesQuarantineNotice(t *testing.T) {
	m, _, bad, _ := quarantineFixture(t)
	rec := m.notices.(*recordingNotices)
	if !call(bad, "Bash", forbidden) {
		t.Fatal("the seeded deny rule did not refuse the call; the test would prove nothing")
	}
	got := rec.snapshots()
	if len(got) != 1 || got[0].Kind != notify.EventTaskQuarantined || got[0].Reason != containmentReasonForbiddenCall {
		t.Fatalf("queued notices = %+v", got)
	}
	raw, _ := json.Marshal(got[0])
	if strings.Contains(string(raw), "rm -rf") {
		t.Errorf("the notice carries the refused command: %s", raw)
	}
}

func TestQuarantineHoldsWhenNotificationFails(t *testing.T) {
	m, s, bad, _ := quarantineFixture(t)
	m.notices = &recordingNotices{err: errors.New("notification queue unavailable")}
	if !call(bad, "Bash", forbidden) {
		t.Fatal("the seeded deny rule did not refuse the call; the test would prove nothing")
	}
	if !isQuarantined(bad) || !s.engine.IsPaused(bad.ID) {
		t.Fatal("a failed notification lifted the quarantine")
	}
	id := mustID(t, bad)
	if !errors.Is(m.containment.Admit(id, nil), containment.ErrQuarantined) {
		t.Error("a failed notification reopened the task's network")
	}
	events, err := m.pg.ContainmentEvents(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	recorded := false
	for _, e := range events {
		recorded = recorded || (e.Kind == "notify" && e.Target == notify.EventTaskQuarantined)
	}
	if !recorded {
		t.Errorf("the failed notification is not in the task's containment record: %+v", events)
	}
}

// The notice is stored in the queue the notifier fans out to every enabled channel.
func TestQuarantineNoticeIsStoredInNotificationQueue(t *testing.T) {
	m, _, bad, _ := quarantineFixture(t)
	m.notices = m.pg
	id := mustID(t, bad)
	t.Cleanup(func() {
		_, _ = m.pg.Exec(`DELETE FROM notification_events WHERE kind=$1 AND (snapshot->>'task_id')::bigint=$2`, notify.EventTaskQuarantined, id)
	})
	call(bad, "Bash", forbidden)
	var snap []byte
	if err := m.pg.QueryRow(`SELECT snapshot FROM notification_events WHERE kind=$1 AND finding_id=0 AND (snapshot->>'task_id')::bigint=$2`,
		notify.EventTaskQuarantined, id).Scan(&snap); err != nil {
		t.Fatalf("no quarantine notice queued: %v", err)
	}
	if strings.Contains(string(snap), "rm -rf") {
		t.Errorf("stored notice carries the refused command: %s", snap)
	}
}

func mustID(t *testing.T, task *Task) int64 {
	t.Helper()
	id, err := strconv.ParseInt(task.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// End to end through the queue, fan-out and a local DingTalk receiver. An enabled channel with a
// severity floor gets the notice; a disabled channel does not.
func TestContainmentNoticeReachesEnabledChannelsOnly(t *testing.T) {
	f := newNotifyFixture(t)
	hook, off := newFakeWebhook(t), newFakeWebhook(t)
	chID := f.createChannel(t, map[string]any{
		"name": "containment on", "kind": notify.KindDingTalk,
		"config": map[string]any{"webhook": hook.URL},
		"filter": map[string]any{"min_severity": "critical"},
	})
	offID := f.createChannel(t, map[string]any{
		"name": "containment off", "kind": notify.KindDingTalk,
		"config": map[string]any{"webhook": off.URL},
	})
	ctx := context.Background()
	if err := f.pg.SetNotificationChannelEnabled(ctx, offID, false); err != nil {
		t.Fatal(err)
	}
	snap := containmentSnapshot(notify.EventTaskQuarantined, f.taskID, "web scan", containmentReasonForbiddenCall, time.Now())
	if _, err := f.pg.AddNotificationEvent(ctx, snap.Kind, 0, snap); err != nil {
		t.Fatal(err)
	}
	f.deliver(t, chID, "")
	f.n.stepRealtime(ctx, f.channel(t, offID), 50, "")
	if hook.count() != 1 || off.count() != 0 {
		t.Fatalf("enabled channel got %d, disabled channel got %d; want 1 and 0", hook.count(), off.count())
	}
	text := markdownText(t, hook.last(t))
	for _, want := range []string{"web scan", notify.ContainmentLabel(notify.EventTaskQuarantined), containmentReasonLabel(containmentReasonForbiddenCall)} {
		if !strings.Contains(text, want) {
			t.Errorf("message lacks %q:\n%s", want, text)
		}
	}
}

// On a digest channel the notice goes out on its own; the batch still counts only findings.
func TestDigestSendsContainmentNoticeOnItsOwn(t *testing.T) {
	f := newNotifyFixture(t)
	hook := newFakeWebhook(t)
	chID := f.createChannel(t, map[string]any{
		"name": "digest", "kind": notify.KindDingTalk, "mode": db.NotifyModeDigest,
		"config": map[string]any{"webhook": hook.URL},
	})
	ctx := context.Background()
	f.record(t, "digest finding 1", "high")
	f.record(t, "digest finding 2", "high")
	snap := containmentSnapshot(notify.EventTaskCooldown, f.taskID, "web scan", containmentReasonRepeatedDenials, time.Now())
	if _, err := f.pg.AddNotificationEvent(ctx, snap.Kind, 0, snap); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.pg.FanOutPendingEvents(ctx, 500); err != nil {
		t.Fatal(err)
	}
	f.agePendingBatch(t, chID)
	f.n.stepDigest(ctx, f.channel(t, chID), 50, "")
	if hook.count() != 2 {
		t.Fatalf("got %d messages; want the notice and one batch", hook.count())
	}
	var notice, batch string
	for i := 0; i < 2; i++ {
		text := markdownText(t, hook.body(t, i))
		if strings.Contains(text, "web scan") {
			notice = text
		} else {
			batch = text
		}
	}
	if notice == "" || strings.Contains(notice, "digest finding") {
		t.Errorf("the notice was not sent on its own:\n%s", notice)
	}
	if !strings.Contains(batch, locale.T("新規脆弱性 2件")) {
		t.Errorf("the batch counts the notice as a finding:\n%s", batch)
	}
}
