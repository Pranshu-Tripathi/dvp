import { useEffect, useRef, useState } from "react";
import { api } from "./api.js";
import { say } from "./Notices.jsx";

async function samples(blob) {
  const audio = await new OfflineAudioContext(1, 1, 16000).decodeAudioData(await blob.arrayBuffer());
  const context = new OfflineAudioContext(1, Math.min(16000*300, audio.length), 16000);
  const source = context.createBufferSource();
  source.buffer = audio;
  source.connect(context.destination);
  source.start();
  const values = (await context.startRendering()).getChannelData(0);
  const pcm = new DataView(new ArrayBuffer(values.length * 2));
  for (let i = 0; i < values.length; i++) {
    pcm.setInt16(i * 2, Math.max(-1, Math.min(1, values[i])) * 32767, true);
  }
  return pcm.buffer;
}

// Recording and transcription belong to the original composer. Stop the
// microphone when leaving that composer, even when its pane stays mounted.
export function Voice({ value, change, disabled }) {
  const [phase, setPhase] = useState("");
  const root = useRef(null);
  const current = useRef(null);
  const draft = useRef();
  draft.current = { value, change };
  const release = job => {
    clearTimeout(job.timer);
    job.stream?.getTracks().forEach(track => track.stop());
    job.observer?.disconnect();
    job.controller.abort();
  };
  function cancel() {
    const job = current.current;
    if (!job) return;
    current.current = null;
    release(job);
    setPhase("");
  }
  useEffect(() => {
    const hide = () => { if (document.hidden) cancel(); };
    document.addEventListener("visibilitychange", hide);
    return () => {
      document.removeEventListener("visibilitychange", hide);
      cancel();
    };
  }, []);
  function fail(job, e) {
    if (current.current !== job) return;
    cancel();
    say("Could not transcribe", e.message);
  }
  async function record() {
    if (!navigator.mediaDevices?.getUserMedia || !window.MediaRecorder || !window.OfflineAudioContext) {
      say("Microphone unavailable", "Use a browser with audio recording on HTTPS or localhost.");
      return;
    }
    const job = { controller:new AbortController() };
    current.current = job;
    setPhase("Starting");
    job.observer = new MutationObserver(() => { if (root.current?.closest("[hidden]")) cancel(); });
    for (let el = root.current; el; el = el.parentElement) job.observer.observe(el, { attributes:true, attributeFilter:["hidden"] });
    try {
      job.stream = await navigator.mediaDevices.getUserMedia({ audio:true });
      if (current.current !== job) return release(job);
      const recorder = new MediaRecorder(job.stream);
      job.recorder = recorder;
      const chunks = [];
      recorder.ondataavailable = e => chunks.push(e.data);
      recorder.onerror = e => fail(job, e.error || new Error("Recording interrupted"));
      recorder.onstop = async () => {
        if (current.current !== job) return;
        clearTimeout(job.timer);
        job.stream.getTracks().forEach(track => track.stop());
        setPhase("Transcribing");
        try {
          const audio = await samples(new Blob(chunks, { type:recorder.mimeType }));
          const { text } = await api.transcribe(audio, job.controller.signal);
          if (current.current !== job) return;
          const { value, change } = draft.current;
          change([value.trimEnd(), text].filter(Boolean).join(" "));
          cancel();
        } catch (e) { fail(job, e); }
      };
      recorder.start();
      setPhase("Recording");
      job.timer = setTimeout(() => { if (recorder.state === "recording") recorder.stop(); }, 300000);
    } catch (e) { fail(job, e); }
  }

  return <span className="voice" ref={root}>
    {!phase ? <button type="button" className="ghost" disabled={disabled} title="Dictate into draft with local Whisper" aria-label="Dictate" onClick={record}>
      <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
        <rect x="9" y="2" width="6" height="13" rx="3" /><path d="M5 11a7 7 0 0 0 14 0M12 18v4m-4 0h8" />
      </svg>
    </button> : <>
      {phase === "Recording" ? <button className="btn" type="button" onClick={() => current.current?.recorder.stop()}>Stop &amp; transcribe</button> : <small role="status">{phase}…</small>}
      <button type="button" className="ghost" aria-label="Cancel dictation" onClick={cancel}>×</button>
    </>}
  </span>;
}
