import type { Activity } from "./types";

// History and live responses can overlap or arrive out of order. A persisted
// activity's seq is its identity; replay must not duplicate rows or token totals.
export function mergeActivities(current: Activity[], incoming: Activity[]): Activity[] {
  const bySeq = new Map<number, Activity>();
  for (const activity of current) bySeq.set(activity.seq, activity);
  for (const activity of incoming) bySeq.set(activity.seq, activity);
  return [...bySeq.values()].sort((left, right) => left.seq - right.seq);
}

// mergeBySeq is mergeActivities for the task sessions view: every data source
// (latest page, older page, SSE compensation, live tail) goes through it, so a
// history response can never clobber live records received meanwhile. An empty
// `incoming` returns `current` itself, so React state stays referentially equal.
export function mergeBySeq(current: Activity[], incoming: Activity[]): Activity[] {
  if (!incoming.length) return current;
  return mergeActivities(current, incoming);
}
