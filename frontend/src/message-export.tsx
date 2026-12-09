import { useState } from "react";
import {
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
} from "@mui/material";
import { api, type Message } from "./api";

const limit = 128;
const firstIDs = (messages: Message[]) =>
  new Set(messages.slice(0, limit).map((m) => m.id));

export function MessageExport({
  contact,
  name,
  messages,
  busy,
  close,
  run,
  feedback,
  tell,
}: {
  contact: string;
  name: string;
  messages: Message[];
  busy: boolean;
  close: () => void;
  run: (fn: () => Promise<void>) => Promise<void>;
  feedback: React.ReactNode;
  tell: (s: string) => void;
}) {
  const unexported = messages.filter((m) => !m.exported);
  const [selected, select] = useState(() => firstIDs(unexported));
  const selection = messages.filter((m) => selected.has(m.id));
  const count = selection.length;
  const [status, setStatus] = useState("");
  function update(next: Set<string>) {
    select(next);
    setStatus("");
  }
  function publish() {
    void run(async () => {
      setStatus("");
      try {
        const path = await api.ExportSelection(
          contact,
          selection.map((m) => m.id),
        );
        close();
        tell(`Saved ${count} ${count === 1 ? "message" : "messages"} to ${path}`);
      } catch (err) {
        if ((err instanceof Error ? err.message : String(err)) !== "cancelled")
          throw err;
        setStatus("Export cancelled. Your selection is ready to try again.");
      }
    });
  }
  const saveLabel = count
    ? `Save ${count} ${count === 1 ? "message" : "messages"}…`
    : "Save messages…";
  return (
    <Dialog
      open
      onClose={busy ? undefined : close}
      fullWidth
      maxWidth="sm"
      aria-labelledby="export-title"
    >
      <DialogTitle id="export-title">Export messages</DialogTitle>
      <DialogContent>
        {feedback}
        <p>Choose messages for {name}. They’ll share one encrypted file.</p>
        <div
          className="export-controls"
          role="group"
          aria-label="Message selection"
        >
          <Button
            size="small"
            disabled={busy || !unexported.length}
            onClick={() => update(firstIDs(unexported))}
          >
            {unexported.length > limit
              ? `Select first ${limit} unexported`
              : "Select unexported"}
          </Button>
          <Button
            size="small"
            disabled={busy || !messages.length}
            onClick={() => update(firstIDs(messages))}
          >
            {messages.length > limit ? `Select first ${limit}` : "Select all"}
          </Button>
          <Button
            size="small"
            disabled={busy || !count}
            onClick={() => update(new Set())}
          >
            Clear selection
          </Button>
        </div>
        <div className="export-list">
          {messages.map((m) => (
            <label key={m.id}>
              <input
                type="checkbox"
                checked={selected.has(m.id)}
                disabled={
                  busy || (!selected.has(m.id) && count >= limit)
                }
                onChange={(e) => {
                  const next = new Set(selected);
                  if (e.target.checked) next.add(m.id);
                  else next.delete(m.id);
                  update(next);
                }}
              />
              <span>
                <b>{m.text || m.files?.map((f) => f.name).join(", ")}</b>
                <small>
                  {new Date(m.created).toLocaleString()} ·{" "}
                  {m.exported ? "Previously exported" : "Ready to export"}
                  {m.files?.length ? ` · ${m.files.length} attached` : ""}
                </small>
              </span>
            </label>
          ))}
        </div>
        <p className="export-count" role="status">
          {count} selected
          {messages.length > limit && ` · Up to ${limit} per file`}
        </p>
        {status && (
          <p className="export-count" role="status">
            {status}
          </p>
        )}
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={close}>
          Close
        </Button>
        <span className="spacer" />
        <Button
          variant="contained"
          disabled={busy || !count}
          onClick={publish}
        >
          {saveLabel}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
