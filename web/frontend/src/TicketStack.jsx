import { useState } from "react";
import { api } from "./api.js";

export function StackPicker({ tickets, value, onChange, exclude }) {
  const choices = tickets.filter((p) => p.id !== exclude && p.branch && p.pr && !p.archived && p.stage !== "merged" && p.github?.state !== "closed");
  if (!choices.length && !value) return null;
  return (
    <label className="board-stack-picker">
      <span>Stack on</span>
      <select value={value || ""} onChange={(e) => onChange(e.target.value)}>
        <option value="">Default branch</option>
        {value && !choices.some((p) => p.id === value) && <option value={value} disabled>{value} · unavailable</option>}
        {choices.map((p) => <option key={p.id} value={p.id}>{p.id} · #{p.pr} · {p.title}</option>)}
      </select>
    </label>
  );
}

export function TicketStack({ t, byId, onOpen, drives, act }) {
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const tickets = Object.values(byId);
  const parent = byId[t.stackOn];
  const editable = drives && !t.archived && t.stage === "inbox" && !t.branch;
  const seen = new Set();
  let root = t;
  while (byId[root.stackOn] && !seen.has(root.id)) {
    seen.add(root.id);
    root = byId[root.stackOn];
  }
  const rows = [];
  seen.clear();
  function visit(x, depth) {
    if (seen.has(x.id)) return;
    seen.add(x.id);
    rows.push({ x, depth });
    for (const next of tickets) if (next.stackOn === x.id) visit(next, depth + 1);
  }
  visit(root, 0);
  const merged = parent?.stage === "merged";
  const target = merged ? parent.github?.base : parent?.branch;
  const canRestack = parent && (t.github?.headSha || t.handedAt) && drives && !t.archived && ["review", "github"].includes(t.stage) && t.worktree && !t.merging;
  const restack = async () => {
    const question = "Replay only " + t.id + " changes onto " + target +
      (t.pr ? " and push with a lease" : " locally") + (merged && t.pr ? ", then retarget #" + t.pr : "") + "?";
    if (!confirm(question)) return;
    setBusy(true);
    setMessage("");
    try {
      const result = await api.ticketPRAction(t.id, "restack", t.github?.headSha || t.handedAt, target);
      setMessage(result.stackOn ? "Up to date with " + target : "");
      await act(Promise.resolve(result));
    } catch (e) {
      setMessage(e.message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      {editable && <StackPicker tickets={tickets} value={t.stackOn} exclude={t.id} onChange={(stackOn) => act(api.patchTicket(t.id, { stackOn }))} />}
      {rows.length > 1 && (
        <section className="board-stack">
          <details open={!!parent}>
            <summary>PR stack · {rows.length} tickets{merged ? " · Parent merged" : ""}</summary>
            {rows.map(({ x, depth }) => (
              <button type="button" key={x.id} disabled={x.id === t.id} title={x.title}
                style={{ paddingInlineStart: Math.min(depth, 8) * 12 + 4 }} onClick={() => onOpen(x.id)}>
                {depth > 0 && "↳ "}{x.id}{x.pr ? " · #" + x.pr : ""} · {x.title} {x.stage === "merged" && "✓"}
              </button>
            ))}
          </details>
          {parent && t.base && <span className="board-muted">Base {t.base.slice(0, 8)}{!merged && parent.github?.headSha && t.base !== parent.github.headSha && " · Parent changed"}</span>}
          {canRestack && target && <button className="btn" disabled={busy || t.working} onClick={restack}>
            {busy ? "Restacking…" : merged ? "Restack and retarget to " + target : "Restack onto " + target}
          </button>}
          {message && <div role="status">{message}</div>}
        </section>
      )}
    </>
  );
}
