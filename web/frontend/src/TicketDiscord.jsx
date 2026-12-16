import { useEffect, useId, useState } from "react";
import { api } from "./api.js";
import { IconBell, IconChevronDown } from "./icons.jsx";

export function TicketDiscord({ ticket, drives, reload }) {
  const [open, setOpen] = useState(false);
  const panel = useId();
  const dest = ticket.discord;
  if (!drives && !dest) return null;

  return <section className="ticket-discord" aria-label="Discord milestones">
    <div className="td-summary">
      <IconBell size={14} /><span>Discord milestones</span>
      {dest && <a className="td-channel" href={`https://discord.com/channels/${dest.guildId}/${dest.id}`} target="_blank" rel="noreferrer">#{dest.name}</a>}
      {drives && <button className="btn td-toggle" aria-expanded={open} aria-controls={panel} onClick={() => setOpen(!open)}>
        {dest ? "Manage" : "Choose channel"} <IconChevronDown size={12} />
      </button>}
    </div>
    {dest?.error && <p className="td-warning" role="status">Delivery delayed. {dest.error}. DV will retry.</p>}
    {open && <ChannelPicker id={panel} ticket={ticket} onSaved={async () => { await reload(); setOpen(false); }} />}
  </section>;
}

function ChannelPicker({ id, ticket, onSaved }) {
  const dest = ticket.discord;
  const [guilds, setGuilds] = useState(null);
  const [guild, setGuild] = useState("");
  const [channels, setChannels] = useState(null);
  const [channel, setChannel] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let active = true;
    setError(""); setGuilds(null); setGuild("");
    api.discordGuilds().then(items => {
      if (!active) return;
      setGuilds(items);
      setGuild(items.some(g => g.id === dest?.guildId) ? dest.guildId : items.length === 1 ? items[0].id : "");
    }, e => active && setError(e.message));
    return () => { active = false; };
  }, [attempt, dest?.guildId]);

  useEffect(() => {
    if (!guild) return;
    let active = true;
    setChannels(null); setChannel(""); setError("");
    api.discordChannels(guild).then(items => {
      if (!active) return;
      setChannels(items);
      if (items.some(c => c.id === dest?.id)) setChannel(dest.id);
    }, e => active && setError(e.message));
    return () => { active = false; };
  }, [guild, dest?.id]);

  async function save(channelId) {
    setBusy(true); setError("");
    try {
      await api.ticketDiscord(ticket.id, channelId ? guild : "", channelId);
      await onSaved();
    } catch (e) { setError(e.message); }
    finally { setBusy(false); }
  }

  return <div id={id} className="td-picker">
    <p>Starting a broadcast posts the current stage. Future posts cover approvals, reviews, pull requests and CI.</p>
    <div className="td-fields">
      <label>Server<select value={guild} disabled={busy || !guilds?.length} onChange={e => { setGuild(e.target.value); setChannel(""); setChannels(null); }}>
        <option value="">{!guilds && !error ? "Loading servers…" : guilds?.length === 0 ? "Bot has no servers" : "Choose a server"}</option>
        {guilds?.map(g => <option key={g.id} value={g.id}>{g.name}</option>)}
      </select></label>
      <label>Channel<select value={channel} disabled={busy || !guild || !channels?.length} onChange={e => setChannel(e.target.value)}>
        <option value="">{guild && !channels && !error ? "Loading channels…" : channels?.length === 0 ? "No writable channels" : "Choose a channel"}</option>
        {channels?.map(c => <option key={c.id} value={c.id}>#{c.name}{c.category ? ` · ${c.category}` : ""}</option>)}
      </select></label>
    </div>
    {error && <div className="td-warning" role="alert">{error} <button className="btn" disabled={busy} onClick={() => setAttempt(a => a + 1)}>Retry</button></div>}
    <div className="td-actions">
      {dest && <button className="btn" disabled={busy} onClick={() => save("")}>Stop broadcasting</button>}
      <button className="btn td-save" disabled={busy || !channel || channel === dest?.id} onClick={() => save(channel)}>
        {busy ? "Saving…" : dest ? "Change channel" : "Start broadcasting"}
      </button>
    </div>
  </div>;
}
