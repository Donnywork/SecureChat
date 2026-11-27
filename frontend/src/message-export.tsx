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
  const [selected, select] = useState(
    () =>
      new Set(
        messages
          .filter((m) => !m.exported)
          .slice(0, limit)
          .map((m) => m.id),
      ),
  );
  const [status, setStatus] = useState("");
  function publish(copy: boolean) {
    void run(async () => {
      setStatus("");
      try {
        const ids = messages.filter((m) => selected.has(m.id)).map((m) => m.id);
        const path = await api.ExportSelection(contact, ids, copy);
        close();
        tell(
          copy
            ? "Encrypted message copied"
            : `Saved ${ids.length} ${ids.length === 1 ? "message" : "messages"} to ${path}`,
        );
      } catch (err) {
        if ((err instanceof Error ? err.message : String(err)) !== "cancelled")
          throw err;
        setStatus("Export cancelled. Your selection is ready to try again.");
      }
    });
  }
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
        <div className="export-list">
          {messages.map((m) => (
            <label key={m.id}>
              <input
                type="checkbox"
                checked={selected.has(m.id)}
                disabled={
                  busy || (!selected.has(m.id) && selected.size >= limit)
                }
                onChange={(e) => {
                  const next = new Set(selected);
                  if (e.target.checked) next.add(m.id);
                  else next.delete(m.id);
                  select(next);
                  setStatus("");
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
          {status ||
            `${selected.size} selected${messages.length > limit ? ` · Up to ${limit} per file` : ""}`}
        </p>
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={close}>
          Close
        </Button>
        <span className="spacer" />
        {selected.size === 1 && (
          <Button disabled={busy} onClick={() => publish(true)}>
            Copy armored
          </Button>
        )}
        <Button
          variant="contained"
          disabled={busy || !selected.size}
          onClick={() => publish(false)}
        >
          Save file…
        </Button>
      </DialogActions>
    </Dialog>
  );
}
