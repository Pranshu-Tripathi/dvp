import { useState } from "react";
import { api } from "./api.js";
import { Modal } from "./Overlays.jsx";

export function JiraLink({ source }) {
  if (!source) return null;
  return <a className="board-id" href={`https://${source.site}/browse/${encodeURIComponent(source.key)}`} target="_blank" rel="noreferrer">{source.key}</a>;
}

export function JiraImportButton({ board, load }) {
  const [open, setOpen] = useState(false);
  if (!board.drives) return null;
  return <>
    <button className="btn" onClick={() => setOpen(true)}>Import from Jira</button>
    {open && <JiraImport board={board} onClose={() => setOpen(false)} load={load} />}
  </>;
}

function JiraImport({ board, onClose, load }) {
  const [config, setConfig] = useState({ site: "", project: "", jql: "", ...board.jira });
  const [preview, setPreview] = useState(null);
  const [selected, setSelected] = useState([]);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const existing = new Map(board.tickets.filter(t => t.jira && t.jira.site === preview?.config.site).map(t => [t.jira.id, t.id]));

  function edit(key, value) {
    setConfig({ ...config, [key]: value });
    setPreview(null);
    setSelected([]);
    setMessage("");
    setError("");
  }

  async function search() {
    setBusy("preview");
    setError("");
    setMessage("");
    setPreview(null);
    setSelected([]);
    try {
      const result = await api.jiraPreview(config);
      setConfig(result.config);
      setPreview(result);
      load();
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy("");
    }
  }

  async function add() {
    setBusy("import");
    setError("");
    try {
      const { added } = await api.jiraImport(preview.config.site, selected);
      await load();
      setSelected([]);
      setMessage(added ? `Added ${added} ${added === 1 ? "ticket" : "tickets"} to the Inbox.` : "Already on this board.");
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy("");
    }
  }

  return (
    <Modal className="board-form jira-import" onClose={() => !busy && onClose()}>
      <div className="board-form-head">Import from Jira</div>
      <label className="board-field"><span>Jira site</span>
        <input autoFocus disabled={!!busy} value={config.site} placeholder="Use the active acli site" onChange={e => edit("site", e.target.value)} />
      </label>
      <label className="board-field"><span>Project key</span>
        <input disabled={!!busy || !!config.jql.trim()} value={config.project} placeholder="All projects" onChange={e => edit("project", e.target.value)} />
      </label>
      <label className="board-field"><span>Custom JQL</span>
        <textarea disabled={!!busy} rows={2} value={config.jql} placeholder="Open issues assigned to me" onChange={e => edit("jql", e.target.value)} />
      </label>
      <div className="board-hint">A custom query replaces the project and assignment filters. Preview saves this board’s search.</div>
      <button className="btn" disabled={!!busy} onClick={search}>{busy === "preview" ? "Searching Jira…" : "Preview issues"}</button>
      {preview && <>
        {preview.truncated && <p className="board-hint">Showing the first 100 matches. Narrow the search to see others.</p>}
        {!preview.issues?.length && <p>No matching issues.</p>}
        <ul className="board-followup-list">{preview.issues?.map(issue =>
          <li key={issue.id}><label className="check">
            <input type="checkbox" disabled={!!busy || existing.has(issue.id)} checked={selected.includes(issue.id)} onChange={e => setSelected(e.target.checked ? [...selected, issue.id] : selected.filter(id => id !== issue.id))} />
            <span><strong>{issue.key}</strong> {issue.fields.summary}{existing.has(issue.id) && <small className="board-followup-request">Already added · {existing.get(issue.id)}</small>}</span>
          </label></li>
        )}</ul>
      </>}
      {error && <p className="board-error" role="alert">{error}</p>}
      {message && <p role="status">{message}</p>}
      <div className="board-form-foot">
        <button className="btn" disabled={!!busy} onClick={onClose}>Close</button>
        <button className="btn" disabled={!!busy || !selected.length} onClick={add}>{busy === "import" ? "Importing…" : `Import to Inbox${selected.length ? ` (${selected.length})` : ""}`}</button>
      </div>
    </Modal>
  );
}
