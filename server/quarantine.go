package server

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/locale"
	"github.com/Autumn-27/artex/notify"
)

// Quarantine (RFC 0005, stage 5a). A task whose agent tried a forbidden operation stops, and
// stays stopped until a person releases it. It is not the pause: agents, the admission queue
// and reruns clear a pause, and none of them may clear this.

var (
	errTaskQuarantined    = locale.T("タスクは隔離中です。Agent が禁止された操作を試みたため、止めています。理由を確かめてから、隔離を解除してください")
	errTaskNotQuarantined = locale.T("タスクは隔離されていません")
)

// quarantineSummary is what the activity record and the containment record say about a new
// quarantine. When it could not be stored, they say so: a restart lifts it.
func quarantineSummary(saveErr error) string {
	if saveErr != nil {
		return "タスクを隔離しました。隔離を保存できません。再起動すると隔離が外れます"
	}
	return "タスクを隔離しました"
}

// quarantineTask stops t. It is what the task's guard calls for a forbidden call
// (Manager.SetOnForbidden), from inside the agent's own run.
func (s *Server) quarantineTask(t *Task, tool, reason string) {
	t.quarantineMu.Lock()
	defer t.quarantineMu.Unlock()
	if !t.quarantined.CompareAndSwap(nil, &reason) {
		return // already quarantined; the first reason stays
	}
	if s.m.containment != nil {
		if id, err := strconv.ParseInt(t.ID, 10, 64); err == nil {
			s.m.containment.Hold(id)
		}
	}
	// Stop the run first. From here the task cannot run again, whatever fails below.
	s.engine.Pause(t.ID, agent.AbortQuarantined)
	log.Printf(locale.T("[quarantine] タスク #%s を隔離しました（%s）: %s"), t.ID, tool, reason)
	id, idErr := strconv.ParseInt(t.ID, 10, 64)
	saveErr := idErr
	if idErr == nil {
		saveErr = s.m.PG().SetTaskQuarantine(id, tool, reason)
	}
	if saveErr != nil {
		// Held in memory only. The task state shows it, since a restart lifts it.
		t.quarantineUnsaved.Store(true)
		log.Printf(locale.T("[quarantine] タスク #%s の隔離を保存できません。再起動すると隔離が外れます: %v"), t.ID, saveErr)
	}
	summary := quarantineSummary(saveErr)
	if idErr == nil && s.m.containment != nil {
		s.m.recordContainment(id, "quarantine", tool, summary, "quarantined")
	}
	s.engine.emitActivity(t, db.Activity{Kind: "task_quarantined", Summary: summary, Tool: tool})
	// The stored pause shows the task as stopped and frees its slot. A task that is already
	// paused or finished needs neither.
	if _, err := s.applyTaskControlWithCause(t, "pause", agent.AbortQuarantined); err != nil {
		s.cancelTaskChat(t.ID, agent.AbortQuarantined)
	}
	// Last, once the task is stopped: a notice that cannot be queued changes none of the above.
	s.m.announceContainment(t, notify.EventTaskQuarantined, quarantineCategory(tool))
}

// releaseTask lifts the quarantine and lets the task run again. Only a person's request
// reaches it (releaseQuarantine); no agent tool does.
func (s *Server) releaseTask(t *Task) error {
	t.quarantineMu.Lock()
	defer t.quarantineMu.Unlock()
	if _, ok := t.QuarantineReason(); !ok {
		return errors.New(errTaskNotQuarantined)
	}
	id, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil {
		return err
	}
	if err := s.m.PG().ClearTaskQuarantine(id); err != nil {
		return err // still quarantined: a release that is not stored would come back at restart
	}
	if s.m.containment != nil {
		s.m.containment.Release(id)
	}
	t.quarantined.Store(nil)
	t.quarantineUnsaved.Store(false)
	log.Printf(locale.T("[quarantine] タスク #%s の隔離を解除しました"), t.ID)
	if _, err := s.applyTaskControl(t, "resume"); err != nil {
		// Not paused in the database (the pause was never stored, or the task had finished):
		// only the engine's own barrier is left to clear.
		s.engine.Resume(t)
	}
	return nil
}

// releaseQuarantine is POST /api/tasks/{id}/release.
func (s *Server) releaseQuarantine(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	if err := s.releaseTask(t); err != nil {
		writeErr(w, 409, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"id": t.ID, "ok": true, "status": s.resolvedTaskStatus(t)})
}
