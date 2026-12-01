"use client";

import { useEffect, useState } from "react";
import { DATE_LOCALE } from "@/i18n/config";
import { api } from "@/lib/api";

type Report = Awaited<ReturnType<typeof api.taskContainment>>;

// サーバーが記録する種類（server/containment.go、server/manager.go、server/quarantine.go）。知らない種類はそのまま出す。
const kindLabels: Record<string, string> = {
  http: "HTTP",
  socks5: "SOCKS5",
  guard: "道具の呼び出し",
  quarantine: "隔離",
};

// 履歴は最大 50 件で、日をまたぐことがある。ブラウザーの言語ではなく画面の言語で、日付も付けて出す。
function eventTime(iso: string) {
  return new Date(iso).toLocaleString(DATE_LOCALE, {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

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
                <time dateTime={item.time}>{eventTime(item.time)}</time>{" "}
                {kindLabels[item.kind] ?? item.kind} {item.target} · {item.reason}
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
