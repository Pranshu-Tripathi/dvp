import { useEffect, useRef, useState } from "react";
import MarkdownIt from "markdown-it";
import { Markdown } from "./links.js";
import { IconBranch, IconRefresh } from "./icons.jsx";
import { api } from "./api.js";
import "./explore.css";

const md = new MarkdownIt().disable("image");
md.renderer.rules.link_open = (tokens, i, options, env, self) => {
  tokens[i].attrSet("target", "_blank");
  tokens[i].attrSet("rel", "noreferrer");
  return self.renderToken(tokens, i, options);
};

export function useExplore(active) {
  const [data, setData] = useState({});
  const [id, setID] = useState("");
  const [branch, setBranch] = useState("");
  const [drafts, setDrafts] = useState({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const pending = useRef(null);
  const { space, tips = {}, trunk } = data;
  const chats = space?.chats || [];
  const chat = chats.find(c => c.id === id);
  const selected = chat?.branch || branch || (tips.main ? "main" : tips[trunk] ? trunk : Object.keys(tips)[0]) || "";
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
  return { chats, chat, tips, selected, setBranch, open, run, busy, error, text: drafts[id] || "", setText,
    stop: () => pending.current?.abort() };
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
  const { chat, busy, error, run, text, setText, selected, tips } = x;
  const end = useRef(null);
  const menu = useRef(null);
  useEffect(() => {
    end.current?.scrollIntoView({ block: "nearest" });
    if (menu.current) menu.current.open = false;
  }, [chat, busy]);
  const ask = e => {
    e.preventDefault();
    if (!busy && text.trim() && selected) run("ask", { text });
  };
  const moved = chat && chat.commit !== tips[selected];
  return <main className="ex-pane">
    {phone && <details ref={menu} className="ex-menu"><summary>Explore · Workspace</summary><ExploreList x={x} /></details>}
    <header className="ex-bar">
      <IconBranch size={15} />
      {chat ? <strong>{selected}</strong> : <select aria-label="Local branch" disabled={!!busy} value={selected} onChange={e => x.setBranch(e.target.value)}>
        {Object.keys(tips).map(name => <option key={name}>{name}</option>)}
      </select>}
      <code>{(chat?.commit || tips[selected])?.slice(0,7)}</code>
      {moved && (tips[selected] ? <button className="btn" disabled={!!busy} onClick={() => run("refresh")}>Use {tips[selected].slice(0,7)}</button> : "Branch deleted")}
      <button className="btn" aria-label="Reload local branches and history" title="Reload local branches and history" disabled={!!busy} onClick={() => run("load")}><IconRefresh size={14} /></button>
    </header>
    <section className="ex-scroll">
      {!chat && <div className="ex-intro">
        <small>Explore / Quick Ask</small>
        <h2>How does it work today?</h2>
        <p>{selected ? "Ask about a local commit. Claude reads a temporary snapshot without switching branches or editing files." : busy ? "Loading local branches…" : "No local branch available."}</p>
      </div>}
      {chat?.turns.map((q,i) => <article className="ex-turn" key={i}>
        <div className="ex-question">{q.text}</div>
        <small>Claude · {q.commit.slice(0,7)}</small>
        <Markdown md={md} className="markdown agent-text" text={q.answer} />
      </article>)}
      <div ref={end} />
    </section>
    <form className="ex-compose" onSubmit={ask}>
      {error && <p role="alert">{error}</p>}
      <textarea aria-label="Question" rows={3} placeholder="Ask about this branch…" disabled={busy === "ask"} value={text}
        onChange={e => setText(e.target.value)} onKeyDown={e => { if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) ask(e); }} />
      <footer>{busy === "ask" ? <><small role="status">Reading the snapshot…</small><button type="button" className="btn" onClick={x.stop}>Stop</button></> :
        <><small>Read only · local snapshot</small><button className="btn ex-primary" disabled={!!busy || !selected || !text.trim()}>Ask</button></>}
      </footer>
    </form>
  </main>;
}
