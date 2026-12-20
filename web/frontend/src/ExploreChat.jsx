import { Fragment, useEffect, useLayoutEffect, useRef, useState } from "react";
import MarkdownIt from "markdown-it";
import { ComposerCard, ConversationStart, PromptText, Reply, SendButton } from "./Conversation.jsx";
import { EFFORTS, ModelPicker, Picker, prettyModel, useModelMenu } from "./Picker.jsx";
import { Markdown } from "./links.js";
import { IconBranch, IconLock, IconRefresh } from "./icons.jsx";
import { TOUCH, useMedia } from "./util.js";
import { api } from "./api.js";
import { Activity, ToolActivity } from "./Agent.jsx";
import { Request, RequestTitle } from "./AgentPrompt.jsx";

// Snapshot paths need not match the live checkout. Don't embed local media.
export const md = new MarkdownIt().disable("image");
md.renderer.rules.link_open = (tokens, i, options, env, self) => {
  tokens[i].attrSet("target", "_blank");
  tokens[i].attrSet("rel", "noreferrer");
  return self.renderToken(tokens, i, options);
};

function Checkpoints({ tip, value, disabled, onPick }) {
  const [page, setPage] = useState({ commits: [] });
  const [skip, setSkip] = useState(0);
  useEffect(() => {
    let ignore = false;
    api.history(tip, skip, "").then(next => {
      if (!ignore) setPage(p => ({ ...next, commits: [...p.commits, ...next.commits] }));
    }, err => { if (!ignore) setPage(p => ({ ...p, error: err.message })); });
    return () => { ignore = true; };
  }, [tip, skip]);
  const choices = page.commits.map(c => ({
    id: c.sha, label: c.short + " · " + c.subject, description: c.author + " · " + c.when,
    tag: c.sha === tip ? "Latest" : "",
  }));
  return <Picker title={"Checkpoint · " + value} label={<code>{value.slice(0,7)}</code>}
    value={value} disabled={disabled} choices={choices} search="Find commit or SHA" onPick={onPick}
    more={page.error ? <div role="alert">{page.error}</div> : page.more &&
      <button onClick={() => setSkip(page.commits.length)}>Load earlier commits</button>} />;
}

function ContextRow({ x }) {
  const { chat, selected, tips, commit, busy, changeContext } = x;
  const tip = tips[selected];
  if (chat?.experiment) return <div className="ex-context">
    <IconLock size={13} /> Experiment · {selected} · base {commit.slice(0,7)} · Worktree edits
  </div>;
  return <div className="ex-context">
    <Picker title="Local branch" search="Find local branch" disabled={!!busy} value={selected}
      label={<><IconBranch size={14} /><span>{selected || "Local branch"}</span></>}
      choices={Object.keys(tips).map(id => ({ id, label: id, tag: tips[id].slice(0,7) }))}
      onPick={branch => { if (branch !== selected) changeContext(branch, tips[branch]); }} />
    {tip ? <Checkpoints key={tip} tip={tip} value={commit} disabled={!!busy}
      onPick={sha => changeContext(selected, sha)} /> :
      <small>{busy ? "Loading…" : selected ? "Branch deleted" : "No local branches"}</small>}
    {tip && tip !== commit && <button className="mini" disabled={!!busy}
      onClick={() => changeContext(selected, tip)}>Use latest {tip.slice(0,7)}</button>}
    <button className="mini" title="Reload local branches and history" disabled={!!busy}
      onClick={() => x.run("load")}><IconRefresh size={13} /></button>
    <small><IconLock size={12} /> Read only</small>
  </div>;
}

function ContextChange({ previous, branch, commit }) {
  if (!previous || (previous.branch === branch && previous.commit === commit)) return null;
  return <div className="ex-change">Switched to {branch} · {commit.slice(0,7)}</div>;
}

export function ExploreChat({ x, phone, voice, saveFinding }) {
  const { chat, busy, run, text, setText, selected, commit, pick, live } = x;
  const question = live?.question;
  const choices = useModelMenu(x.models, pick.model).filter(m => !m.id.startsWith("agy/"));
  const model = choices.find(m => m.id === pick.model);
  const input = useRef(null);
  const end = useRef(null);
  const follow = useRef(true);
  const enterSends = !useMedia(TOUCH);
  const turns = chat?.turns || [];
  const working = busy === "ask" || busy === "prototype";
  const blank = !turns.length && !working && !chat?.retired;
  const canSend = !busy && !!text.trim() && !!commit;
  function send() {
    if (canSend) run(chat?.experiment ? "prototype" : "ask", { text, commit, ...pick });
  }
  useLayoutEffect(() => {
    if (!input.current) return;
    input.current.style.height = "auto";
    input.current.style.height = Math.min(input.current.scrollHeight, 320) + "px";
  }, [text, blank]);
  useLayoutEffect(() => { follow.current = true; }, [chat?.id]);
  useLayoutEffect(() => { if (working) follow.current = true; }, [working]);
  useLayoutEffect(() => {
    if (follow.current) end.current?.scrollIntoView({ block: "nearest" });
  }, [chat, working, live]);
  useEffect(() => {
    if (!working || question) return;
    const escape = e => { if (e.key === "Escape") x.stop(); };
    window.addEventListener("keydown", escape);
    return () => window.removeEventListener("keydown", escape);
  }, [working, question, x.stop]);
  const box = !chat?.retired && <div className="agent-composer">
    <ComposerCard>
      <ContextRow x={x} />
      <textarea aria-label="Question" ref={input} rows={blank ? 2 : 1} value={working ? "" : text}
        placeholder={chat?.experiment ? "Describe a change to this prototype…" : "Ask about this branch…"}
        readOnly={!!busy} onChange={e => setText(e.target.value)}
        onKeyDown={e => {
          e.stopPropagation();
          if (e.nativeEvent.isComposing) return;
          if (e.key === "Escape" && working) x.stop();
          if (e.key === "Enter" && !e.shiftKey && (enterSends || e.ctrlKey || e.metaKey)) {
            e.preventDefault();
            send();
          }
        }} />
      <div className="composer-bar">
        {!!choices.length && <ModelPicker disabled={!!busy} label={model?.label || pick.model || "Default"}
          models={choices} model={pick.model} efforts={model?.efforts} effort={pick.effort} usual
          onPick={patch => {
            if (busy) return;
            const next = { ...pick, ...patch };
            if (!choices.find(m => m.id === next.model)?.efforts?.includes(next.effort)) next.effort = "";
            x.setPick(next);
          }} />}
        <span className="spacer" />
        {voice}
        <SendButton stopping={working} onStop={x.stop} onSend={send} disabled={!canSend}
          title={chat?.experiment ? "Edit prototype" : "Ask"} />
      </div>
    </ComposerCard>
  </div>;
  return <section className="agent-pane ex-chat">
    {blank ? <ConversationStart box={!phone && box}
      suggestions={!chat?.experiment && ["Explain how this repository fits together", "Walk me through the latest change", "How do I run the tests?"]}
      onSuggestion={s => { setText(s); input.current?.focus(); }} /> :
      <div className="agent-scroll" onScroll={e => {
        const el = e.currentTarget;
        follow.current = el.scrollHeight - el.clientHeight - el.scrollTop < 64;
      }}><div className="agent-log">
        {turns.map((q,i) => <Fragment key={i}>
          <ContextChange previous={turns[i-1]} branch={q.branch} commit={q.commit} />
          <div className="agent-prompt"><PromptText>{q.text}</PromptText></div>
          <small title={q.commit}>{q.branch || selected} · {q.commit.slice(0,7)} · {x.models.find(m => m.id === q.model)?.label || prettyModel(q.model) || "Claude"}
            {q.effort && " · " + (EFFORTS[q.effort] || q.effort)}</small>
          <Reply><Markdown md={md} className="markdown agent-text" text={q.answer} /></Reply>
          {saveFinding && <button className="btn" onClick={() => saveFinding(q)}>Save finding…</button>}
        </Fragment>)}
        <ContextChange previous={turns.at(-1)} branch={selected} commit={commit} />
        {working && <>
          <div className="agent-prompt pending"><PromptText>{text}</PromptText></div>
          {live && <ToolActivity items={live.items} />}
          {live?.partial && <Reply><Markdown md={md} className="markdown agent-text" text={live.partial} /></Reply>}
          <Activity live={live} items={live?.items || []} since={live?.since} />
          {question && <div className="agent-ask prompt">
            <div className="agent-ask-head prompt-head"><RequestTitle req={question} /></div>
            <Request key={question.id} req={question} active grab phone={phone} sendAnswer={api.exploreAnswer} />
          </div>}
        </>}
        <div ref={end} />
      </div></div>}
    {(!blank || phone) && box}
  </section>;
}
