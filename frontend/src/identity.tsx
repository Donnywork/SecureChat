import { useState } from "react";
import { Button, MenuItem, Select } from "@mui/material";
import { api, type Contact } from "./api";
import { Fingerprints } from "./dialogs";

type Destination = "exports" | "downloads" | "chosen";
type Feedback = { text: string; path?: string; error?: boolean };

export function IdentityPanel({ self }: { self: Contact }) {
  const [location, select] = useState<Destination>("exports");
  const [folder, setFolder] = useState("");
  const [feedback, report] = useState<Feedback>();
  const [busy, setBusy] = useState(false);

  async function act(action: () => Promise<Feedback>) {
    setBusy(true);
    report(undefined);
    try {
      report(await action());
    } catch (err) {
      report({
        text: err instanceof Error ? err.message : String(err),
        error: true,
      });
    } finally {
      setBusy(false);
    }
  }

  function browse() {
    void act(async () => {
      const path = await api.ChooseIdentityFolder();
      if (!path) return { text: "No folder selected. Nothing was saved." };
      setFolder(path);
      select("chosen");
      return { text: "Folder selected. Choose Save identity file to finish." };
    });
  }

  return (
    <section className="identity-panel">
      <div className="identity-person">
        <span className="identity-monogram" aria-hidden="true">
          {Array.from(self.name)[0]}
        </span>
        <div>
          <h2>{self.name}</h2>
          <p>Share this identity so a contact can message you.</p>
        </div>
      </div>
      <fieldset className="destination" disabled={busy}>
        <legend>Save location</legend>
        <div className="folder-controls">
          <Select
            className="folder-select"
            size="small"
            disabled={busy}
            inputProps={{ "aria-label": "Save location" }}
            value={location}
            onChange={(e) => {
              select(e.target.value as Destination);
              report(undefined);
            }}
          >
            <MenuItem value="exports">
              Secure Chat Exports (home folder)
            </MenuItem>
            <MenuItem value="downloads">Downloads (home folder)</MenuItem>
            {folder && <MenuItem value="chosen">{folder}</MenuItem>}
          </Select>
          <Button variant="outlined" onClick={browse}>
            Browse…
          </Button>
        </div>
        {location === "chosen" && <p className="chosen-folder">{folder}</p>}
      </fieldset>
      <div className="identity-actions">
        <Button
          disabled={busy}
          variant="contained"
          onClick={() =>
            void act(async () => ({
              text: "Public identity saved",
              path: await api.ExportIdentity(location),
            }))
          }
        >
          Save identity file
        </Button>
        <Button
          disabled={busy}
          onClick={() =>
            void act(async () => {
              await api.CopyIdentity();
              return {
                text: "Public identity copied. Your contact can paste it into Import.",
              };
            })
          }
        >
          Copy as text
        </Button>
      </div>
      {feedback && (
        <div
          className="identity-result"
          data-error={feedback.error || undefined}
          role={feedback.error ? "alert" : "status"}
        >
          <strong>{feedback.text}</strong>
          {feedback.path && (
            <>
              <code>{feedback.path}</code>
              <span>Give this .pqidentity file to your contact.</span>
            </>
          )}
        </div>
      )}
      <details className="verify-identity">
        <summary>Compare public key fingerprints</summary>
        <p>
          Compare both values with your contact over a separate channel. They
          verify your signatures with the first key and encrypt messages to you
          with the second.
        </p>
        <Fingerprints c={self} />
      </details>
    </section>
  );
}
