import { useEffect, useState } from "react";
import { api } from "./api.js";
import { IconBranch, IconCheck, IconDownload, IconFile, IconLayers, IconRefresh } from "./icons.jsx";

const groups = { prompts: "Prompts", skills: "Skills" };
const roles = { "system.md": "Shared", "scope.md": "Scope", "plan.md": "Plan", "plan-review.md": "Plan review", "build.md": "Build", "review.md": "Review" };
const fileCount = count => `${count} ${count === 1 ? "file" : "files"}`;

function Commit({ source, sha }) {
  return <a className="pl-commit" href={`https://github.com/${source.repo}/commit/${sha}`} target="_blank" rel="noreferrer">
    <IconBranch size={12} />{sha.slice(0, 7)}
  </a>;
}

function Change({ file }) {
  return <details className="pl-file">
    <summary>
      <span className={`pl-status ${file.status.toLowerCase()}`}>{file.status}</span>
      <span className="pl-path">{file.path}</span>
      {roles[file.path] && <span className="pl-role">{roles[file.path]}</span>}
    </summary>
    {file.mode && <p>{file.mode}</p>}
    {file.status !== "Added" && <div className="pl-excerpt"><strong>Saved</strong><pre>{file.before || "(empty file)"}</pre></div>}
    {file.status !== "Removed" && <div className="pl-excerpt"><strong>Incoming</strong><pre>{file.after || "(empty file)"}</pre></div>}
  </details>;
}

export function TicketPromptPin({ pin }) {
  if (!pin?.version) return null;
  return <div className="ticket-prompt-pin">
    <span><IconLayers size={13} /> Pinned instructions <code title={pin.version}>{pin.version.slice(0,7)}</code></span>
    {Object.entries(groups).map(([key, label]) => pin[key] && <span key={key}>{label} <code title={pin[key]}>{pin[key].slice(0, 7)}</code></span>)}
  </div>;
}

export function PromptLibrary({ project }) {
  const [library, setLibrary] = useState(null);
  const [source, setSource] = useState({ repo: "", folder: "", ref: "" });
  const [preview, setPreview] = useState(null);
  const [selection, setSelection] = useState([]);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let active = true;
    api.promptLibrary().then(data => {
      if (active) { setLibrary(data); setSource(data.source); setError(""); }
    }, e => active && setError(e.message));
    return () => { active = false; };
  }, [attempt]);

  function edit(key, value) {
    setSource({ ...source, [key]: value });
    setPreview(null);
    setNotice("");
    setError("");
  }

  async function check(e) {
    e.preventDefault();
    setError("");
    setNotice("");
    setPreview(null);
    setBusy("preview");
    try {
      const result = await api.previewPrompts(source);
      setSource(result.source);
      setPreview(result);
      setSelection(Object.keys(groups).filter(name => result.groups[name].count > 0 && !result.groups[name].current));
    } catch (e) { setError(e.message); }
    finally { setBusy(""); }
  }

  async function apply() {
    setBusy("apply");
    setError("");
    try {
      const saved = await api.applyPrompts(preview.id, selection);
      setLibrary(saved);
      setPreview(null);
      setNotice(`Saved ${selection.map(name => groups[name].toLowerCase()).join(" and ")} for ${project}.`);
    } catch (e) {
      setError(e.message);
      if (e.status === 409) setPreview(null);
    } finally { setBusy(""); }
  }

  return <section className="prompt-library" aria-label="Project prompts and skills">
    <header className="pl-head"><h2>Prompts &amp; skills</h2><p>Each ticket in <strong>{project}</strong> pins these files when its first role starts. Split tickets inherit their parent’s version.</p></header>
    {!library && !error && <p role="status">Loading saved source…</p>}
    {library && <>
      <PromptEditor key={library.version} library={library} busy={busy} saved={data => {
        setLibrary(data); setPreview(null); setNotice("Project instructions saved for future tickets.");
      }} setBusy={setBusy} />
      <form className="pl-panel pl-source" onSubmit={check}>
        <h3><IconBranch size={16} /> GitHub source</h3>
        <label>Repository<input autoComplete="off" spellCheck={false} required placeholder="owner/repository" value={source.repo} disabled={!!busy} onChange={e => edit("repo", e.target.value)} /></label>
        <div className="pl-pair">
          <label>Folder<input spellCheck={false} placeholder="Repository root" value={source.folder} disabled={!!busy} onChange={e => edit("folder", e.target.value)} /></label>
          <label>Branch, tag or commit<input spellCheck={false} placeholder="Default branch" value={source.ref} disabled={!!busy} onChange={e => edit("ref", e.target.value)} /></label>
        </div>
        <div className="pl-actions">
          <button className="btn" disabled={!!busy || !source.repo.trim()}><IconRefresh size={13} /> {busy === "preview" ? "Fetching preview…" : "Preview changes"}</button>
        </div>
      </form>
      {preview && <section className="pl-panel pl-preview" aria-label="Import preview">
        <header className="pl-line"><h3>Import preview</h3><Commit source={preview.source} sha={preview.commit} /></header>
        {Object.entries(groups).map(([name, label]) => {
          const group = preview.groups[name];
          const changes = group.changes || [];
          const available = !group.current && (group.count > 0 || changes.length > 0);
          return <div className="pl-group" key={name}>
            <label className="pl-choice">
              <input type="checkbox" checked={selection.includes(name)} disabled={!available || !!busy} onChange={e => setSelection(e.target.checked ? [...selection, name] : selection.filter(item => item !== name))} />
              <span><strong>{label}</strong><small>{group.current ? "Up to date" : !available ? "None in this folder" : !group.count ? "Remove all saved files in this group" : fileCount(group.count)}</small></span>
              {changes.length > 0 && <span className="pl-count">{changes.length} changed</span>}
            </label>
            {changes.length > 0 && <div className="pl-changes">{changes.map(file => <Change key={file.path} file={file} />)}</div>}
          </div>;
        })}
        <div className="pl-actions"><button className="btn pl-primary" disabled={!selection.length || !!busy} onClick={apply}><IconDownload size={14} />{busy === "apply" ? "Applying…" : "Apply selection"}</button></div>
      </section>}
    </>}
    {error && <div className="pl-error" role="alert">{error} {!library && <button className="btn" onClick={() => setAttempt(attempt + 1)}>Retry</button>}</div>}
    {notice && <div className="pl-notice" role="status"><IconCheck size={14} />{notice}</div>}
    {library && Object.keys(library.groups).length > 0 && <section className="pl-installed">
      <h3>Saved in this project</h3>
      {Object.entries(groups).map(([name, label]) => {
        const group = library.groups[name];
        if (!group) return null;
        const Icon = name === "skills" ? IconLayers : IconFile;
        return <div className="pl-panel pl-saved" key={name}>
          <div className="pl-line"><h4><Icon size={15} />{label}</h4><Commit source={group.source} sha={group.commit} /></div>
          <div className="pl-location">{[group.source.repo, group.source.folder].filter(Boolean).join(" / ")}</div>
          <details><summary>{fileCount(group.files.length)}</summary><ul>{group.files.map(path => <li key={path}>{path}{name === "prompts" && roles[path] && <span className="pl-role">{roles[path]}</span>}</li>)}</ul></details>
        </div>;
      })}
    </section>}
  </section>;
}

function PromptEditor({ library, busy, setBusy, saved }) {
  const [name, setName] = useState("system.md");
  const [drafts, setDrafts] = useState({});
  const [error, setError] = useState("");
  const history = library.edits?.[name] || [];
  const latest = history.at(-1);
  const local = latest && !latest.reset;
  const current = local ? latest.text : library.base[name] || "";
  const text = drafts[name] ?? current;

  async function save(reset) {
    setBusy("edit");
    setError("");
    try {
      saved(await api.editPrompt({ name, text, reset, version: library.version }));
    } catch (e) { setError(e.message); }
    finally { setBusy(""); }
  }

  return <section className="pl-panel pl-source">
    <h3><IconFile size={16} /> Project system prompts</h3>
    <label>Applies to
      <select value={name} disabled={!!busy || text !== current} onChange={e => setName(e.target.value)}>
        {Object.entries(roles).map(([key,label]) => <option key={key} value={key}>{label} · {key}</option>)}
      </select>
    </label>
    <label>{local ? "Local override" : library.base[name] != null ? "From GitHub" : "Project instructions"}
      <textarea rows={9} value={text} disabled={!!busy} placeholder="Add instructions to DV’s built-in workflow…"
        onChange={e => setDrafts({ [name]: e.target.value })} />
    </label>
    <small>Shared instructions apply to all roles. Local overrides take priority over GitHub imports. DV keeps its required workflow.</small>
    {history.length > 0 && <label>Revision history
      <select value="" disabled={!!busy} onChange={e => setDrafts({ [name]: history[e.target.value].text })}>
        <option value="" disabled>Load a previous edit…</option>
        {history.map((item,i) => <option key={i} value={i} disabled={item.reset}>v{i+1} · {new Date(item.at).toLocaleString()}{item.reset && " · Reset"}</option>).reverse()}
      </select>
    </label>}
    {error && <div role="alert" className="pl-error">{error}</div>}
    <div className="pl-actions">
      {local && <button className="btn" disabled={!!busy} onClick={() => save(true)}>Use default</button>}
      {text !== current && <button className="btn" disabled={!!busy} onClick={() => setDrafts({})}>Discard</button>}
      <button className="btn pl-primary" disabled={!!busy || text === current} onClick={() => save(false)}>Save revision</button>
    </div>
  </section>;
}
