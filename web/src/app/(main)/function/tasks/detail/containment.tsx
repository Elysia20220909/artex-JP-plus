"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";

type Report = Awaited<ReturnType<typeof api.taskContainment>>;
type Candidate = Awaited<ReturnType<typeof api.taskAllowCandidate>>;

// The task's rule card listens for this, so a new candidate shows up without reloading the page.
export const TASK_INTERCEPT_RULES_CHANGED = "task-intercept-rules-changed";

// Only a denied connection names a destination; a refused tool call (guard) does not.
const isConnection = (kind: string, target: string) => (kind === "http" || kind === "socks5") && target !== "(invalid)";

export function TaskContainment({ id }: { id: string }) {
  const [report, setReport] = useState<Report>();
  const [failed, setFailed] = useState(false);
  const [candidate, setCandidate] = useState<{ target: string; result?: Candidate; error?: string }>();
  const [busyEvent, setBusyEvent] = useState<number>();
  async function proposeAllowRule(eventId: number, target: string) {
    setBusyEvent(eventId);
    try {
      const result = await api.taskAllowCandidate(id, eventId);
      setCandidate({ target, result });
      window.dispatchEvent(new Event(TASK_INTERCEPT_RULES_CHANGED));
    } catch (e) {
      setCandidate({ target, error: (e as Error).message });
    } finally {
      setBusyEvent(undefined);
    }
  }
  useEffect(() => {
    let active = true;
    let pending = false;
    setReport(undefined);
    setFailed(false);
    const refresh = async () => {
      if (pending) return;
      pending = true;
      try {
        const data = await api.taskContainment(id);
        if (active) { setReport(data); setFailed(false); }
      } catch { if (active) setFailed(true); }
      finally { pending = false; }
    };
    void refresh();
    const timer = setInterval(refresh, 5000);
    return () => { active = false; clearInterval(timer); };
  }, [id]);
  if (!report?.events.length && report?.stage !== "cooling" && !failed) return null;
  return (
    <section className="space-y-1 text-sm" aria-label="通信と操作の拒否">
      {failed && <p role="status">遮断の履歴を更新できませんでした。</p>}
      {report?.stage === "cooling" && <p role="status">冷却中のため、このタスクの通信は遮断されています。</p>}
      {candidate && (
        <p role="status">
          {candidate.error
            ? `${candidate.target} を許可ルールの候補にできませんでした: ${candidate.error}`
            : `${candidate.target} ${candidate.result?.created ? "を無効のまま許可ルールの候補に加えました" : "の許可ルールは、すでにあります"}。タスクの許可ルールの一覧で内容を確かめてから、有効にしてください。`}
          {candidate.result?.needs_ownership && !candidate.result.owned && (
            <>
              {" "}公開された対象なので、
              <Link href="/system/intercept/ownership" className="underline">所有の確認</Link>
              が済むまで有効にできません。
            </>
          )}
        </p>
      )}
      {report && report.events.length > 0 && (
        <details><summary>通信と操作の拒否履歴（直近 {report.events.length} 件）</summary>
          <ul className="max-h-60 overflow-y-auto">
            {report.events.map((item) => (
              <li key={item.id} className="border-b py-1">
                <time dateTime={item.time}>{new Date(item.time).toLocaleTimeString()}</time>{" "}
                {item.kind} {item.target} · {item.reason}
                {item.stage === "cooling" && "（冷却開始）"}
                {item.stage === "quarantined" && "（隔離）"}
                {isConnection(item.kind, item.target) && (
                  <button
                    type="button"
                    className="ml-2 underline disabled:opacity-50"
                    disabled={busyEvent !== undefined}
                    onClick={() => void proposeAllowRule(item.id, item.target)}
                  >
                    許可ルールの候補にする
                  </button>
                )}
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}
