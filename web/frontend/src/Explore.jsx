import { Voice } from "./Voice.jsx";
import { useEffect, useRef, useState } from "react";
import { ExploreChat, md } from "./ExploreChat.jsx";
import { api } from "./api.js";
import { ResearchHandoff } from "./ResearchHandoff.jsx";
import { ResearchDocs } from "./ResearchDocs.jsx";

// Only the final answer is durable. Keep in-flight calls keyed by Claude
// tool ID so parallel results settle the correct row even out of order.
function progress(live, event) {
  if (event.delta) return { ...live, partial: live.partial + event.delta, blocks: [{ kind: "text" }] };
  if (event.block) return { ...live, blocks: [event.block] };
  if (event.questions) return { ...live, question: event.questions[0], blocks: [] };
  const call = event.call;
  if (!call) return live;
  const found = live.items.some(item => item.toolId === call.toolId);
  if (!found && call.result) return live;
  const items = found ? live.items.map(item => item.toolId === call.toolId ? { ...item, ...call } : item) :
    [...live.items, { ...call, summaryOnly: true }];
  return { ...live, items, blocks: [] };
}

export function useExplore(active, models) {
  const [pick, setPick] = useState({ model: "", effort: "" });
  const [data, setData] = useState({});
  const [id, setID] = useState("");
  const [context, setContext] = useState({});
  const [tab, setTab] = useState("Chat");
  const [paper, setPaper] = useState(null);
  const [drafts, setDrafts] = useState({});
  const [live, setLive] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const pending = useRef(null);
  const { space, tips = {}, trunk } = data;
  const chats = space?.chats || [];
  const chat = chats.find(c => c.id === id);
  const folders = space?.folders || [];
  const folder = folders.find(f => f.id === chat?.folder);
  const selected = chat?.branch || context.branch || (tips.main ? "main" : tips[trunk] ? trunk : Object.keys(tips)[0]) || "";
  const commit = chat?.commit || context.commit || tips[selected];
  function changeContext(branch, commit) {
    if (chat) run("context", { branch, commit });
    else setContext({ branch, commit });
  }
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
      const turn = action === "ask" || action === "prototype";
      if (turn) setLive({ since: new Date().toISOString(), partial: "", blocks: [], items: [] });
      const result = await api.explore(request, controller.signal, turn ? event => setLive(prev => progress(prev, event)) : null);
      setData(result);
      if (request) open(result.selected);
      if (turn) setText("");
      return result;
    } catch (e) {
      setError(e.name === "AbortError" ? "Stopped. Reload to check for a completed reply." : e.message);
    } finally {
      setLive(null);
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
  return { tab, setTab, paper, setPaper, editPaper, folders, folder, chats, chat, tips, selected, commit, changeContext, open, run, busy, error, text: drafts[id] || "", setText,
    models, pick, setPick, live, stop: () => pending.current?.abort() };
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
  const { chat, busy, error } = x;
  const menu = useRef(null);
  useEffect(() => {
    if (menu.current) menu.current.open = false;
  }, [chat, busy, x.selected, x.tab]);
  const experiment = chat?.experiment;
  const tab = x.folder ? x.tab : "Chat";
  return <main className="ex-pane">
    {phone && <details ref={menu} className="ex-menu" onClick={e => { if (e.target.closest(".ex-item, .ex-quick")) menu.current.open = false; }}><summary>Explore · Workspace</summary><ExploreList x={x} /></details>}
    {chat && <header className="ex-bar">
      {x.folder && <strong className="ex-path" title={x.folder.title + " / " + chat.title}>
        {x.folder.title}{chat.title !== x.folder.title && " / " + chat.title}
      </strong>}
      {chat && !x.folder && <FolderAction x={x} action="promote" label="Move to investigation" />}
    </header>}
    {x.folder && <div className="ex-tabs">{["Chat", "Documents", "Outcome"].map(name =>
      <button key={name} aria-pressed={tab === name} onClick={() => x.setTab(name)}>{name}</button>)}</div>}
    {error && <div className="ex-error" role="alert">{error}</div>}
    {tab === "Outcome" && <ResearchHandoff key={x.folder.id} x={x} />}
    {tab === "Documents" && <ResearchDocs x={x} md={md} />}
    {tab === "Chat" && <>
    {x.folder && !experiment && <div className="ex-launch"><FolderAction x={x} action="experiment" label="+ Experiment from this commit" /></div>}
    {experiment && (phone ? <details className="ex-experiment"><summary>Experiment controls</summary>
      <Experiment key={chat.id} x={x} /></details> : <Experiment key={chat.id} x={x} />)}
    <ExploreChat x={x} phone={phone}
      voice={<Voice key={chat?.id || "quick"} disabled={!!busy} value={x.text} change={x.setText} />}
      saveFinding={x.folder && (q => x.editPaper({
        title: q.text.slice(0,64), text: q.answer + "\n\n_Source commit " + q.commit + "_", dirty: true
      }))} /></>}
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
