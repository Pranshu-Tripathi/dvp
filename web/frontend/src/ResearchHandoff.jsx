import { createContext, useContext, useEffect, useState } from "react";
import { api } from "./api.js";

export const ExploreTarget = createContext(null);

export function DesignLink({ ticket }) {
  const open = useContext(ExploreTarget);
  const pin = ticket.design;
  if (!pin?.revision) return null;
  return <details className="ex-pin">
    <summary>Design · {pin.title} · {pin.revision.slice(0,7)}</summary>
    <button className="btn" onClick={() => open(pin.chat)}>Open investigation</button>
    <pre>{pin.text}</pre>
  </details>;
}

export function ResearchHandoff({ x }) {
  const { folder, run } = x;
  const [board, setBoard] = useState(null);
  const [ticket, setTicket] = useState("");
  const [failure, setFailure] = useState("");
  const [sending, setSending] = useState(false);
  const [issued, setIssued] = useState("");
  const docs = folder.documents || [];
  useEffect(() => {
    api.board().then(setBoard, e => setFailure(e.message));
  }, [issued]);

  async function handoff(e) {
    e.preventDefault();
    const form = e.currentTarget;
    const data = Object.fromEntries(new FormData(form));
    setFailure("");
    setSending(true);
    try {
      const saved = await api.handoff(data);
      setIssued(saved.id);
      setTicket("");
      form.reset();
    } catch (e) { setFailure(e.message); }
    finally { setSending(false); }
  }

  return <section className="ex-scroll">
    <div className="ex-doc">
      <h3>Research outcome</h3>
      <form className="ex-form" onSubmit={e => {
        e.preventDefault();
        run("conclude", { folder: folder.id, text: e.currentTarget.elements.note.value });
      }}>
        <textarea required key={folder.conclusion} aria-label="Conclusion" name="note" rows={4} defaultValue={folder.conclusion}
          placeholder="Record the decision, evidence and next steps. You can conclude without creating a ticket." />
        <div className="ex-tools">
          <button className="btn" disabled={!!x.busy}>{folder.conclusion ? "Update decision" : "Conclude investigation"}</button>
          {folder.conclusion && <button type="button" disabled={!!x.busy} className="btn" onClick={() => run("conclude", { folder:folder.id, text:"" })}>Reopen</button>}
        </div>
      </form>
      <h3>Jira reference</h3>
      {folder.jira ? <div className="ex-tools"><a href={"https://" + folder.jira.site + "/browse/" + folder.jira.key} target="_blank" rel="noreferrer">
        {folder.jira.key} · {folder.jira.summary}</a>
        <button className="btn" disabled={!!x.busy} onClick={() => run("jira", { folder:folder.id, text:"" })}>Unlink</button></div> :
        <form className="ex-tools" onSubmit={e => {
          e.preventDefault();
          run("jira", { folder:folder.id, text:e.currentTarget.elements.issue.value });
        }}>
          <input name="issue" aria-label="Jira key" placeholder="ABC-123" required />
          <button className="btn" disabled={!!x.busy}>Link via acli</button>
        </form>}
      <small>Reads the issue summary. Linking leaves Jira and the Board unchanged.</small>
      <h3>Delivery handoff</h3>
      {board?.tickets.filter(t => t.design?.folder === folder.id).map(t => <div key={t.id}>{t.id} · {t.title} · {t.stage}</div>)}
      {issued && <div role="status">Design pinned to {issued} in Inbox.</div>}
      {failure && <div role="alert">{failure}</div>}
      {!docs.length ? <p>Save a design first if you want to hand it off.</p> : board && (board.drives ?
        <form onSubmit={handoff} className="ex-form">
          <small>Pin one saved design. Chats, experiment files and future revisions stay in Explore. No agent will start.</small>
          <select required aria-label="Design" name="revision" defaultValue="">
            <option value="" disabled>Choose a saved design</option>
            {docs.map(d => <option key={d.id} value={d.history.at(-1).id}>{d.title} · v{d.history.length}</option>)}
          </select>
          <select aria-label="Destination ticket" name="ticket" value={ticket} onChange={e => setTicket(e.target.value)}>
            <option value="">New Inbox ticket</option>
            {board.tickets.filter(t => t.stage === "inbox" && !t.archived && !t.design && !t.worktree).map(t => <option key={t.id} value={t.id}>{t.id} · {t.title}</option>)}
          </select>
          {!ticket && <>
            <input aria-label="Deliverable" name="title" required placeholder="Name the deliverable" />
            <textarea aria-label="Requirements" name="request" placeholder="Define the requirements" rows={4} />
          </>}
          <button className="btn" disabled={sending || !!x.busy}>{ticket ? "Attach design to " + ticket : "Create Inbox ticket"}</button>
        </form> : <p>Open the main checkout to hand off a design.</p>)}
    </div>
  </section>;
}
