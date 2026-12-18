import { useEffect, useState } from "react";
import { api } from "./api.js";

function Source({ url, children }) {
  return /^https:\/\//i.test(url) ? <a href={url} target="_blank" rel="noopener noreferrer">{children}</a> : children;
}

export function GitHubActions({ t, drives, act }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [reload, setReload] = useState(0);
  const g = t.github || {};
  useEffect(() => {
    let live = true;
    setData(null);
    setError("");
    api.ticketGitHub(t.id).then(
      (d) => live && setData(d),
      (e) => live && setError(e.message),
    );
    return () => { live = false; };
  }, [t.id, t.pr, g.headSha, t.ci, g.review, reload]);

  const run = async (action, question) => {
    if (!confirm(question)) return;
    setBusy(action);
    setError("");
    setNotice("");
    try {
      const result = await api.ticketPRAction(t.id, action, data?.head || g.headSha, g.base);
      if (result.stage === "github" && action !== "cancel") setNotice("Already up to date.");
      await act(Promise.resolve(result));
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy("");
    }
  };
  const checks = data?.checks || [];
  const feedback = data?.feedback || [];
  const canAct = drives && !t.archived && t.stage === "github" && g.state !== "closed";
  const button = (key, label, question) => (
    <button type="button" className="btn" disabled={!!busy || t.working} onClick={() => run(key, question)}>
      {busy === key ? label + "…" : label}
    </button>
  );

  return (
    <>
      <div className="board-pr-tools">
        {canAct && (t.merging ? button("cancel", "Cancel merge approval", "Stop DV from merging this PR?") : (
          <>
            {!t.stackOn && g.base && (data?.head || g.headSha) && <>
              {button("rebase", "Rebase onto " + g.base, "Rewrite this branch on " + g.base + " and push with a lease? Changed commits return to Your review.")}
              {button("merge-base", "Merge base into branch", "Merge " + g.base + " into this branch and push the result for your review?")}
            </>}
            {checks.some((c) => c.failed) && button("fix-ci", "Fix CI", "Move to Build and ask the builder to investigate failed checks?")}
            {feedback.length > 0 && !data.feedbackError && button("feedback", "Address feedback", "Move to Build and ask the builder to address outstanding GitHub feedback?")}
          </>
        ))}
        <button type="button" className="btn" disabled={!!busy} onClick={() => setReload((n) => n + 1)}>Refresh details</button>
      </div>
      {error && <div className="board-error" role="alert">{error}</div>}
      {notice && <div className="board-muted">{notice}</div>}
      {!data && !error && <span className="board-muted">Reading checks and feedback…</span>}
      {data && <>
        <details className="board-pr-list">
          <summary>Checks · {checks.length} {checks.some((c) => c.failed) && " · " + checks.filter((c) => c.failed).length + " failed"}</summary>
          {!checks.length && <div className="board-muted">No checks reported.</div>}
          {checks.map((c, i) => <div key={i}><Source url={c.url}>{c.name}</Source> <span className={c.failed ? "board-error" : "board-muted"}>{c.status}</span></div>)}
        </details>
        <details className="board-pr-list">
          <summary>Review feedback · {feedback.length}{data.feedbackError && " · incomplete"}</summary>
          {data.feedbackError && <div className="board-error">{data.feedbackError}</div>}
          {!feedback.length && !data.feedbackError && <div className="board-muted">No unresolved threads or change requests.</div>}
          {feedback.map((f, i) => <div key={i}><Source url={f.url}>{f.author} · {f.path || "Review"}</Source><div>{f.body}</div></div>)}
        </details>
      </>}
    </>
  );
}
