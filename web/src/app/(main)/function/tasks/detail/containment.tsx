"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";

type Report = Awaited<ReturnType<typeof api.taskContainment>>;

export function TaskContainment({ id }: { id: string }) {
  const [report, setReport] = useState<Report>();
  const [failed, setFailed] = useState(false);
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
      {report && report.events.length > 0 && (
        <details><summary>通信と操作の拒否履歴（直近 {report.events.length} 件）</summary>
          <ul className="max-h-60 overflow-y-auto">
            {report.events.map((item) => (
              <li key={item.id} className="border-b py-1">
                <time dateTime={item.time}>{new Date(item.time).toLocaleTimeString()}</time>{" "}
                {item.kind} {item.target} · {item.reason}
                {item.stage === "cooling" && "（冷却開始）"}
                {item.stage === "quarantined" && "（隔離）"}
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}
