import { useCallback, useEffect, useState } from "react";
import { api } from "./api.js";
import { Modal } from "./Overlays.jsx";

// A single choice keeps a named base and a parent PR mutually exclusive.
export function BasePicker({ tickets = [], t, onChange, publishing = false, disabled = false }) {
  const [list, setList] = useState(null);
  const fixed = publishing && !!t.stackOn;
  useEffect(() => {
    if (fixed) return;
    let live = true;
    api.boardBases().then(
      (d) => live && setList(d),
      (e) => live && setList({ error: e.message }),
    );
    return () => { live = false; };
  }, [fixed]);

  const parents = tickets.filter((p) => p.id !== t.id && p.branch && p.pr && !p.archived && p.stage !== "merged" && p.github?.state !== "closed");
  const branches = new Set(list?.branches || []);
  if (t.baseBranch) branches.add(t.baseBranch);
  branches.delete(t.branch);
  const choose = (value) => onChange(value.startsWith("branch:")
    ? { baseBranch: value.slice(7), stackOn: "" }
    : { baseBranch: "", stackOn: value });
  return (
    <label className="board-stack-picker">
      <span>Base branch</span>
      {fixed ? <strong>{t.baseBranch} · stacked on {t.stackOn}</strong> : (
        <select value={t.stackOn || (t.baseBranch ? "branch:" + t.baseBranch : "")} disabled={disabled} onChange={(e) => choose(e.target.value)}>
          {!publishing && <option value="">Default branch{list?.defaultBranch && " · " + list.defaultBranch}</option>}
          {t.stackOn && !parents.some((p) => p.id === t.stackOn) && <option value={t.stackOn} disabled>{t.stackOn} · unavailable</option>}
          {parents.length > 0 && (
            <optgroup label="Stack on a pull request">
              {parents.map((p) => <option key={p.id} value={p.id}>{p.id} · #{p.pr} · {p.branch}</option>)}
            </optgroup>
          )}
          {branches.size > 0 && (
            <optgroup label="Remote branches">
              {[...branches].map((name) => <option key={name} value={"branch:" + name}>{name}</option>)}
            </optgroup>
          )}
        </select>
      )}
      {!fixed && !list && <span className="board-muted">Loading branches…</span>}
      {list?.error && <span className="board-error" title={list.error}>Couldn’t list remote branches.</span>}
    </label>
  );
}

// Both board layouts use this for drops, opening a PR, and approving a
// branch that has no PR yet. An existing PR keeps its GitHub target.
export function usePublication(board, byId, load) {
  const [request, setRequest] = useState(null);
  const ask = useCallback((t, stage) => {
    if (!board.remote || t.pr || t.slice || t.nothing || t.stage !== "review" || !["github", "merged"].includes(stage)) return false;
    if (t.stackOn && stage === "merged") return false;
    const baseBranch = t.stackOn ? byId[t.stackOn]?.branch : t.baseBranch || board.base || "main";
    setRequest({ ticket: { ...t, baseBranch }, approve: stage === "merged" });
    return true;
  }, [board.remote, board.base, byId]);
  const dialog = request && <PublishDialog {...request} load={load} close={() => setRequest(null)} />;
  return [ask, dialog];
}

function PublishDialog({ ticket, approve, load, close }) {
  const [branch, setBranch] = useState(ticket.baseBranch);
  const [preview, setPreview] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    let live = true;
    setError("");
    setPreview(null);
    api.publishTicket(ticket.id, { action: "preview", baseBranch: branch }).then(
      (p) => live && setPreview(p),
      (e) => live && setError(e.message),
    );
    return () => { live = false; };
  }, [ticket.id, branch, refresh]);

  const action = preview?.rebase ? "rebase" : approve ? "approve" : "publish";
  const submit = async () => {
    setBusy(true);
    try {
      await api.publishTicket(ticket.id, { action, baseBranch: branch, head: preview.head, baseSha: preview.baseSha });
      await load();
      close();
    } catch (e) {
      setError(e.message);
      setBusy(false);
      load();
    }
  };
  const label = { rebase: "Rebase locally and review", approve: "Open PR and approve", publish: "Open pull request" }[action];
  return (
    <Modal className="board-form board-publish" onClose={() => !busy && close()}>
      <div>
        <div className="board-form-head">Confirm pull request</div>
        <strong>{ticket.id} · {ticket.title}</strong>
        <div className="board-publish-source"><span>Source branch</span><code>{ticket.branch}</code></div>
        <BasePicker publishing t={{ ...ticket, baseBranch: branch }} disabled={busy}
          onChange={({ baseBranch }) => { setPreview(null); setBranch(baseBranch); }} />
        {error ? (
          <div className="board-error" role="alert">{error} <button className="btn" onClick={() => setRefresh((n) => n + 1)}>Refresh</button></div>
        ) : !preview ? <div className="board-hint">Comparing branches…</div> : (
          <div aria-live="polite">
            <div className="board-publish-stats">{preview.commits} commit{preview.commits !== 1 && "s"} · {preview.files} changed file{preview.files !== 1 && "s"}</div>
            <div className="board-hint">
              {preview.rebase ? "This comparison includes history from the original base. Replay just this ticket’s commits locally and review the new diff before publishing. Nothing will be pushed."
                : approve ? "Approval allows DV to merge once checks and GitHub rules permit."
                : "Opening this pull request leaves merge approval to you."}
            </div>
          </div>
        )}
        <div className="board-form-foot">
          <span className="spacer" />
          <button className="btn" onClick={close} disabled={busy}>Cancel</button>
          <button className="primary" onClick={submit} disabled={busy || !preview || !!error}>{busy ? "Working…" : label}</button>
        </div>
      </div>
    </Modal>
  );
}
