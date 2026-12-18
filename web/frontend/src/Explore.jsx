import { Voice } from "./Voice.jsx";
import { useEffect, useRef, useState } from "react";
import MarkdownIt from "markdown-it";
import { EFFORTS, prettyModel, useModelMenu } from "./Picker.jsx";
import { Markdown } from "./links.js";
import { IconBranch, IconRefresh } from "./icons.jsx";
import { api } from "./api.js";
import { ResearchHandoff } from "./ResearchHandoff.jsx";
import { ResearchDocs } from "./ResearchDocs.jsx";

const md = new MarkdownIt().disable("image");
md.renderer.rules.link_open = (tokens, i, options, env, self) => {
  tokens[i].attrSet("target", "_blank");
  tokens[i].attrSet("rel", "noreferrer");
  return self.renderToken(tokens, i, options);
};

export function useExplore(active, models) {
  const [pick, setPick] = useState({ model: "", effort: "" });
  const [data, setData] = useState({});
  const [id, setID] = useState("");
  const [branch, setBranch] = useState("");
  const [tab, setTab] = useState("Chat");
  const [paper, setPaper] = useState(null);
  const [drafts, setDrafts] = useState({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const pending = useRef(null);
  const { space, tips = {}, trunk } = data;
  const chats = space?.chats || [];
  const chat = chats.find(c => c.id === id);
  const folders = space?.folders || [];
  const folder = folders.find(f => f.id === chat?.folder);
  const selected = chat?.branch || branch || (tips.main ? "main" : tips[trunk] ? trunk : Object.keys(tips)[0]) || "";
  const setText = text => setDrafts(prev => ({ ...prev, [id]: text }));
  function open(next) {
    if (next !== id) setTab("Chat");
    setID(next);
    setError("");
  }

  async function run(action, args = {}) {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(action);
    setError("");
    try {
      const request = action === "load" ? null : { version: space.version, action, branch: selected, chat: id, ...args };
      const result = await api.explore(request, controller.signal);
      setData(result);
      if (request) open(result.selected);
      if (action === "ask" || action === "prototype") setText("");
      return result;
    } catch (e) {
      setError(e.name === "AbortError" ? "Stopped. Reload to check for a completed reply." : e.message);
    } finally {
      pending.current = null;
      setBusy("");
    }
  }
  useEffect(() => { if (active) run("load"); }, [active]);
  function editPaper(doc = {}) {
    if (paper?.dirty && !window.confirm("Discard unsaved document changes?")) return;
    setPaper({ title: "", text: "", ...doc, folder: folder.id, version: space.version });
    setTab("Documents");
  }
  return { tab, setTab, paper, setPaper, editPaper, folders, folder, chats, chat, tips, selected, setBranch, open, run, busy, error, text: drafts[id] || "", setText,
    models, pick, setPick, stop: () => pending.current?.abort() };
}

export function ExploreList({ x }) {
  return <nav className="ex-list" aria-label="Explore history">
    <button className="btn ex-quick" disabled={!!x.busy} onClick={() => x.open("")}>+ Quick Ask</button>
    <FolderAction x={x} action="folder" label="+ Investigation" />
    {x.folders.length > 0 && <h4>Investigations</h4>}
    {x.folders.map(f => <details key={f.id} open={f === x.folder}>
      <summary>{f.title}{f.conclusion && " · Concluded"}</summary>
      {x.chats.filter(c => c.folder === f.id).map(c => <button key={c.id} disabled={!!x.busy}
        className="ex-item" aria-current={c === x.chat} onClick={() => x.open(c.id)}>
        {c.title}<small>{c.experiment ? c.retired ? "Retired experiment" : "Experiment" : c.branch} · {c.turns?.length || 0} {c.turns?.length === 1 ? "answer" : "answers"}</small>
      </button>)}
      <FolderAction x={x} action="thread" folder={f} label="+ Thread" />
      <FolderAction x={x} action="rename" folder={f} label="Rename" />
    </details>)}
    <h4>Recent questions</h4>
    {x.chats.filter(c => !c.folder).map(c => <button key={c.id} disabled={!!x.busy} className="ex-item" aria-current={c === x.chat}
      onClick={() => x.open(c.id)}>{c.title}<small>{c.branch} · {c.commit.slice(0,7)}</small></button>)}
  </nav>;
}

export function Explore({ x, phone }) {
  const { chat, busy, error, run, text, setText, selected, tips } = x;
  const choices = useModelMenu(x.models, x.pick.model).filter(m => !m.id.startsWith("agy/"));
  const model = choices.find(m => m.id === x.pick.model);
  const levels = model?.efforts || [];
  const end = useRef(null);
  const menu = useRef(null);
  useEffect(() => {
    end.current?.scrollIntoView({ block: "nearest" });
    if (menu.current) menu.current.open = false;
  }, [chat, busy, x.selected, x.tab]);
  const experiment = chat?.experiment;
  const working = busy === "ask" || busy === "prototype";
  const ask = e => {
    e.preventDefault();
    if (!busy && text.trim() && selected) run(experiment ? "prototype" : "ask", { text, ...x.pick });
  };
  const moved = chat && !experiment && chat.commit !== tips[selected];
  const tab = x.folder ? x.tab : "Chat";
  return <main className="ex-pane">
    {phone && <details ref={menu} className="ex-menu" onClick={e => { if (e.target.closest(".ex-item, .ex-quick")) menu.current.open = false; }}><summary>Explore · Workspace</summary><ExploreList x={x} /></details>}
    <header className="ex-bar">
      {x.folder && <strong className="ex-path" title={x.folder.title + " / " + chat.title}>
        {x.folder.title}{chat.title !== x.folder.title && " / " + chat.title}
      </strong>}
      <IconBranch size={15} />
      {chat ? <strong className="ex-ref" title={selected}>{selected}</strong> : <select aria-label="Local branch" disabled={!!busy} value={selected} onChange={e => x.setBranch(e.target.value)}>
        {Object.keys(tips).map(name => <option key={name}>{name}</option>)}
      </select>}
      <code>{experiment && "base "}{(chat?.commit || tips[selected])?.slice(0,7)}</code>
      {moved && (tips[selected] ? <button className="btn" disabled={!!busy} onClick={() => run("refresh")}>Use {tips[selected].slice(0,7)}</button> : "Branch deleted")}
      <button className="btn" aria-label="Reload local branches and history" title="Reload local branches and history" disabled={!!busy} onClick={() => run("load")}><IconRefresh size={14} /></button>
      {chat && !x.folder && <FolderAction x={x} action="promote" label="Move to investigation" />}
    </header>
    {x.folder && <div className="ex-tabs">{["Chat", "Documents", "Outcome"].map(name =>
      <button key={name} aria-pressed={tab === name} onClick={() => x.setTab(name)}>{name}</button>)}</div>}
    {error && <div className="ex-error" role="alert">{error}</div>}
    {tab === "Outcome" && <ResearchHandoff key={x.folder.id} x={x} />}
    {tab === "Documents" && <ResearchDocs x={x} md={md} />}
    {tab === "Chat" && <>
    {x.folder && !experiment && <div className="ex-launch"><FolderAction x={x} action="experiment" label="+ Experiment from this commit" /></div>}
    {experiment && (phone ? <details className="ex-experiment"><summary>Experiment controls</summary>
      <Experiment key={chat.id} x={x} /></details> : <Experiment key={chat.id} x={x} />)}
    <section className="ex-scroll">
      {!chat && <div className="ex-intro">
        <small>Explore / Quick Ask</small>
        <h2>How does it work today?</h2>
        <p>{selected ? "Ask about a local commit. Claude reads a temporary snapshot without switching branches or editing files." : busy ? "Loading local branches…" : "No local branch available."}</p>
      </div>}
      {chat && !experiment && !chat.turns?.length && <div className="ex-intro"><h2>{chat.title}</h2>
        <p>Ask about this branch or compare approaches. Threads in this investigation share recent findings.</p></div>}
      {chat?.turns?.map((q,i) => <article className="ex-turn" key={i}>
        <div className="ex-question">{q.text}</div>
        <small>{x.models.find(m => m.id === q.model)?.label || prettyModel(q.model) || "Claude"}
          {q.effort && " · " + (EFFORTS[q.effort] || q.effort)} · {q.commit.slice(0,7)}</small>
        <Markdown md={md} className="markdown agent-text" text={q.answer} />
        {x.folder && <button className="btn" onClick={() => x.editPaper({
          title: q.text.slice(0,64), text: q.answer + "\n\n_Source commit " + q.commit + "_", dirty: true
        })}>Save finding…</button>}
      </article>)}
      <div ref={end} />
    </section>
    {!chat?.retired && <form className="ex-compose" onSubmit={ask}>

      <div className="ex-options">
        <label>Model
          <select aria-label="Model" value={x.pick.model} disabled={!!busy || !choices.length}
            onChange={e => {
              const next = choices.find(m => m.id === e.target.value);
              x.setPick({ model: next.id, effort: next.efforts?.includes(x.pick.effort) ? x.pick.effort : "" });
            }}>
            {!model && <option value={x.pick.model}>{x.pick.model || "Default"}</option>}
            {choices.map(m => <option key={m.id} value={m.id}>{m.label || m.id || "Default"}{m.tag && " · " + m.tag}</option>)}
          </select>
        </label>
        <label>Effort
          <select aria-label="Effort" value={x.pick.effort} disabled={!!busy || !levels.length}
            onChange={e => x.setPick({ ...x.pick, effort: e.target.value })}>
            <option value="">Default</option>
            {levels.map(level => <option key={level} value={level}>{EFFORTS[level] || level}</option>)}
          </select>
        </label>
      </div>
      <textarea aria-label="Question" rows={3} placeholder={experiment ? "Describe a change to this prototype…" : "Ask about this branch…"} disabled={!!busy} value={text}
        onChange={e => setText(e.target.value)} onKeyDown={e => { if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) ask(e); }} />
      <footer><Voice key={chat?.id || "quick"} disabled={!!busy} value={text} change={setText} />{working ? <><small role="status">{experiment ? "Working in the experiment…" : "Reading the snapshot…"}</small><button type="button" className="btn" onClick={x.stop}>Stop</button></> :
        <><small>{experiment ? phone ? "Worktree edits" : "Claude can edit this worktree. Run commands in Terminal." : "Read only · local snapshot"}</small><button className="btn ex-primary" disabled={!!busy || !selected || !text.trim()}>{experiment ? "Edit prototype" : "Ask"}</button></>}
      </footer>
    </form>}</>}
  </main>;
}

function FolderAction({ x, action, folder, label }) {
  const [editing, setEditing] = useState(false);
  const [destination, setDestination] = useState("");
  if (!editing) return <button disabled={!!x.busy} className="btn" onClick={() => setEditing(true)}>{label}</button>;
  const move = action === "promote";
  const rename = action === "rename";
  return <form className="ex-form" onSubmit={async e => {
    e.preventDefault();
    const fields = Object.fromEntries(new FormData(e.currentTarget));
    if (await x.run(action, { folder: folder?.id, ...fields })) setEditing(false);
  }}>
    {move && <select aria-label="Destination" name="folder" value={destination} onChange={e => setDestination(e.target.value)}><option value="">New investigation</option>
      {x.folders.map(f => <option key={f.id} value={f.id}>{f.title}</option>)}</select>}
    <input hidden={move && !!destination} disabled={move && !!destination} name="title" aria-label="Name" autoFocus maxLength={80} required placeholder={action === "experiment" ? "Experiment name" : action === "thread" ? "Thread name" : "Investigation name"}
      defaultValue={rename ? folder.title : move ? x.chat.title : ""} />
    {!move && !rename && action !== "experiment" && <select name="branch" aria-label="Local branch" defaultValue={x.selected}>
      {Object.keys(x.tips).map(name => <option key={name}>{name}</option>)}</select>}
    <div><button disabled={!!x.busy} className="btn ex-primary">{action === "experiment" ? "Create worktree" : "Save"}</button>
      <button type="button" className="btn" onClick={() => setEditing(false)}>Cancel</button></div>
  </form>;
}

function Experiment({ x }) {
  const [status, setStatus] = useState("");
  const { chat, busy } = x;
  async function inspect() {
    try { setStatus((await api.experimentStatus(chat.id)).status || "No changes"); }
    catch (e) { setStatus(e.message); }
  }
  if (chat.retired) return <div className="ex-launch">Checkout retired · branch retained</div>;
  return <div className="ex-launch">
    <div className="ex-tools">
      <button className="btn" disabled={!!busy} onClick={() => x.terminal(chat.id).catch(e => setStatus(e.message))}>Open terminal</button>
      <button className="btn" disabled={!!busy} onClick={inspect}>Check changes</button>
      <button className="btn" disabled={!!busy} onClick={() => x.editPaper({ title:chat.title + " results", dirty:true,
        text:"## " + chat.title + "\n\nBranch " + chat.branch + " from " + chat.commit + "\n\n" + status })}>Record results</button>
      <button className="btn" disabled={!!busy} onClick={() => {
        if (window.confirm("Close any experiment terminals first. Remove this clean checkout? Its branch and research history will be kept.")) x.run("retire");
      }}>Retire checkout</button>
    </div>
    <small>{chat.experiment}</small>
    {status && <pre>{status}</pre>}
  </div>;
}
