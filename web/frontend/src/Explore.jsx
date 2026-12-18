import { useEffect, useRef, useState } from "react";
import { ExploreChat } from "./ExploreChat.jsx";
import { api } from "./api.js";

export function useExplore(active, models) {
  const [pick, setPick] = useState({ model: "", effort: "" });
  const [data, setData] = useState({});
  const [id, setID] = useState("");
  const [context, setContext] = useState({});
  const [drafts, setDrafts] = useState({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const pending = useRef(null);
  const { space, tips = {}, trunk } = data;
  const chats = space?.chats || [];
  const chat = chats.find(c => c.id === id);
  const selected = chat?.branch || context.branch || (tips.main ? "main" : tips[trunk] ? trunk : Object.keys(tips)[0]) || "";
  const commit = chat?.commit || context.commit || tips[selected];
  function changeContext(branch, commit) {
    if (chat) run("context", { branch, commit });
    else setContext({ branch, commit });
  }
  const setText = text => setDrafts(prev => ({ ...prev, [id]: text }));
  function open(next) {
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
      if (action === "ask") setText("");
      return result;
    } catch (e) {
      setError(e.name === "AbortError" ? "Stopped. Reload to check for a completed reply." : e.message);
    } finally {
      pending.current = null;
      setBusy("");
    }
  }
  useEffect(() => { if (active) run("load"); }, [active]);
  return { chats, chat, tips, selected, commit, changeContext, open, run, busy, error, text: drafts[id] || "", setText,
    models, pick, setPick, stop: () => pending.current?.abort() };
}

export function ExploreList({ x }) {
  return <nav className="ex-list" aria-label="Explore history">
    <button className="btn" disabled={!!x.busy} onClick={() => x.open("")}>+ Quick Ask</button>
    <h4>Recent questions</h4>
    {x.chats.map(c => <button key={c.id} disabled={!!x.busy} className="ex-item" aria-current={c === x.chat}
      onClick={() => x.open(c.id)}>{c.title}<small>{c.branch} · {c.commit.slice(0,7)}</small></button>)}
  </nav>;
}

export function Explore({ x, phone }) {
  const { chat, busy, error } = x;
  const menu = useRef(null);
  useEffect(() => {
    if (menu.current) menu.current.open = false;
  }, [chat, busy, x.selected, x.tab]);
  return <main className="ex-pane">
    {phone && <details ref={menu} className="ex-menu"><summary>Explore · Workspace</summary><ExploreList x={x} /></details>}
    {error && <div className="ex-error" role="alert">{error}</div>}
    <ExploreChat x={x} phone={phone} />
  </main>;
}
