import { useState } from "react";
import { cx } from "./util.js";
import { IconArrowUp, IconStop } from "./icons.jsx";

export function ConversationStart({ box, suggestions, onSuggestion, error }) {
  return (
    <div className="agent-start">
      <h1 className="agent-start-title">How can I help you today?</h1>
      {box}
      {suggestions && (
        <div className="agent-suggestions">
          {suggestions.map(s => <button key={s} onClick={() => onSuggestion(s)}>{s}</button>)}
        </div>
      )}
      {error && <div className="agent-note error" role="alert">{error}</div>}
    </div>
  );
}

export function ComposerCard({ children, command, onFiles }) {
  const [dropping, setDropping] = useState(false);
  return (
    <div
      className={cx("composer-card", dropping && "dropping", command && "command")}
      onDragOver={(e) => {
        if (!onFiles || !e.dataTransfer.types.includes("Files")) return;
        e.preventDefault();
        setDropping(true);
      }}
      onDragLeave={(e) => e.currentTarget.contains(e.relatedTarget) || setDropping(false)}
      onDrop={(e) => {
        if (!onFiles || !e.dataTransfer.files.length) return;
        e.preventDefault();
        setDropping(false);
        onFiles([...e.dataTransfer.files]);
      }}
    >
      {children}
    </div>
  );
}

export function SendButton({ stopping, onStop, stopTitle = "Stop (Esc)", onSend, disabled, title = "Send (Enter, Shift+Enter for a new line)" }) {
  return stopping ? (
    <button className="composer-send stop" onClick={onStop} title={stopTitle}>
      <IconStop size={12} />
    </button>
  ) : (
    <button className="composer-send" onClick={onSend} disabled={disabled} title={title}>
      <IconArrowUp size={15} />
    </button>
  );
}

export function PromptText({ children }) {
  return <div className="agent-prompt-text">{children}</div>;
}

export function Reply({ children, copyRef }) {
  return <div className="agent-reply" ref={copyRef}>{children}</div>;
}
