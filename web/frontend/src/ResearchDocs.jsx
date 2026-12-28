import { Voice } from "./Voice.jsx";
import { useState } from "react";
import { Markdown } from "./links.js";
import { api } from "./api.js";

export function ResearchDocs({ x, md }) {
  const { folder, paper, setPaper, editPaper, busy } = x;
  const [preview, setPreview] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const docs = folder.documents || [];
  const draft = paper?.folder === folder.id ? paper : null;
  const doc = docs.find(d => d.id === draft?.id);
  const latest = doc?.history.at(-1);
  const changed = latest?.id !== draft?.history?.at(-1)?.id;
  const update = fields => setPaper({ ...draft, ...fields, dirty: true });
  const save = async () => {
    const result = await x.run("document", { folder: folder.id, document: draft.id, title: draft.title, text: draft.text });
    if (!result) return;
    const saved = result.space.folders.find(f => f.id === folder.id).documents.find(d => d.title === draft.title.trim());
    setPaper({ ...saved, folder: folder.id });
    setPreview(true);
  };

  async function restore(id) {
    const revision = doc.history.find(r => r.id === id);
    if (draft.dirty && !window.confirm("Replace this draft with the saved revision?")) return;
    setLoading(true);
    setError("");
    try {
      const { text } = await api.revision(id);
      setPaper(current => current !== draft ? current : { ...draft, title: revision.title, text, dirty: true });
      setPreview(true);
    } catch (e) { setError(e.message); }
    finally { setLoading(false); }
  }

  return <section className="ex-scroll">
    <div className="ex-doc">
      <div className="ex-tools">
        <select aria-label="Document" disabled={!!busy} value={draft?.id || ""} onChange={e => {
          editPaper(docs.find(d => d.id === e.target.value));
          setPreview(true);
        }}>
          <option value="" disabled>Choose a document</option>
          {docs.map(d => <option key={d.id} value={d.id}>{d.title}</option>)}
        </select>
        <button className="btn" disabled={!!busy} onClick={() => { editPaper(); setPreview(false); }}>+ Document</button>
      </div>
      {!draft && <p>Keep findings, designs and decisions together. Use Markdown and Mermaid diagrams. Recent answers and saved documents are included in thread context as space allows.</p>}
      {draft && <>
        <input aria-label="Document title" placeholder="Document title" value={draft.title} disabled={!!busy || loading} onChange={e => update({ title:e.target.value })} />
        <div className="ex-tools">
          {!preview && <Voice key={draft.id || "new"} value={draft.text} change={text => update({ text })} disabled={!!busy || loading} />}
          <button className="btn" onClick={() => setPreview(!preview)}>{preview ? "Edit" : "Preview"}</button>
          {latest && <select aria-label="Revision history" disabled={loading || !!busy} value="" onChange={e => restore(e.target.value)}>
            <option value="" disabled>History · v{doc.history.length}</option>
            {doc.history.map((r,i) => <option key={r.id} value={r.id}>v{i+1} · {new Date(r.at).toLocaleString()} · {r.commit.slice(0,7)}</option>).reverse()}
          </select>}
          <button className="btn ex-primary" disabled={!!busy || loading || changed || !draft.text.trim() || !draft.title.trim() || (!draft.dirty && !!doc)}
            onClick={save}>Save revision</button>
          <button className="btn" disabled={!!busy} onClick={() => setPaper(null)}>Close{draft.dirty && " and discard"}</button>
        </div>
        {doc && !draft.dirty && !changed && <DesignExport key={latest.id} doc={doc} x={x} />}
        {error && <div role="alert">{error}</div>}
        {changed && <div role="alert">A newer revision exists. Copy your draft and reopen the document.</div>}
        {preview ? <Markdown md={md} className="markdown agent-text" text={draft.text} /> :
          <textarea rows={18} aria-label="Markdown" placeholder="Write a finding, a decision or an architecture proposal…" value={draft.text} disabled={!!busy || loading} onChange={e => update({ text:e.target.value })} />}
      </>}
    </div>
  </section>;
}

function DesignExport({ x, doc }) {
  const [error, setError] = useState("");
  const [opening, setOpening] = useState(false);
  const latest = doc.history.at(-1);
  const links = doc.history.filter(r => r.artifact);
  function download() {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([doc.text], { type:"text/markdown;charset=utf-8" }));
    a.download = doc.title.replace(/[^a-zA-Z0-9_.-]+/g, "-") + "-v" + doc.history.length + ".md";
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }

  async function publish() {
    setOpening(true);
    setError("");
    try { await x.terminal(latest.id, true); }
    catch (e) { setError(e.message); }
    finally { setOpening(false); }
  }

  return <details className="ex-export">
    <summary>Export or publish · v{doc.history.length}</summary>
    <p>Review the exact Markdown below for sensitive information. Only this document is staged for an interactive Claude Code session. Choose who can see the Artifact in Claude.</p>
    <pre>{doc.text}</pre>
    <div className="ex-tools">
      <button className="btn" onClick={download}>Download Markdown</button>
      <button disabled={opening || !!x.busy} className="btn" onClick={publish}>Create private Claude Artifact</button>
    </div>
    {error && <div role="alert">{error}</div>}
    {links.map(r => <p key={r.id}><a href={r.artifact} target="_blank" rel="noreferrer">Artifact · v{doc.history.indexOf(r)+1}</a>
      {r !== latest && " · Design has changed"}</p>)}
    <form className="ex-tools" onSubmit={e => {
      e.preventDefault();
      const fields = Object.fromEntries(new FormData(e.currentTarget));
      x.run("artifact", { folder:x.folder.id, ...fields });
    }}>
      <input type="url" required name="text" aria-label="Artifact URL" placeholder="Paste the Claude Artifact URL" />
      <select name="document" aria-label="Published revision" defaultValue={latest.id}>
        {doc.history.map((r,i) => <option key={r.id} value={r.id}>v{i+1}</option>)}
      </select>
      <button disabled={!!x.busy} className="btn">Save link</button>
    </form>
  </details>;
}
