import { useRef, useState } from "react";
import {
  Button,
  Checkbox,
  FormControlLabel,
  Tab,
  Tabs,
  TextField,
} from "@mui/material";
import {
  api,
  size,
  type Contact,
  type Run,
  type Summary,
  type Selection,
  type View,
} from "./api";

export function Fingerprints({ c }: { c: Contact }) {
  return (
    <dl className="fingerprints">
      <dt>Signing fingerprint · SHA-256</dt>
      <dd>{c.sign_fp}</dd>
      <dt>Encryption fingerprint · SHA-256</dt>
      <dd>{c.kem_fp}</dd>
    </dl>
  );
}

export function ImportPanel({
  run,
  busy,
  report,
  imported,
  clearError,
}: {
  run: Run;
  busy: boolean;
  report: string;
  imported: (result: string) => void;
  clearError: () => void;
}) {
  const [method, choose] = useState<"files" | "text">("files");
  const [text, edit] = useState("");
  return (
    <section className="fields">
      <Tabs
        value={method}
        aria-label="Import method"
        onChange={(_, value) => {
          choose(value);
          clearError();
        }}
      >
        <Tab
          id="import-files-tab"
          aria-controls="import-files"
          label="Files"
          value="files"
          disabled={busy}
        />
        <Tab
          id="import-text-tab"
          aria-controls="import-text"
          label="Paste text"
          value="text"
          disabled={busy}
        />
      </Tabs>
      <div
        id="import-files"
        role="tabpanel"
        aria-labelledby="import-files-tab"
        hidden={method !== "files"}
      >
        <p>Choose message or identity files, or drop them into the window.</p>
        <Button
          variant="outlined"
          disabled={busy}
          onClick={() => run(() => api.Pick())}
        >
          Choose files
        </Button>
        {report && (
          <div className="import-results">
            <h3>Last file import</h3>
            <pre>{report}</pre>
          </div>
        )}
      </div>
      <div
        id="import-text"
        role="tabpanel"
        aria-labelledby="import-text-tab"
        hidden={method !== "text"}
      >
        <label className="import-text-label" htmlFor="import-pasted-text">
          Paste an encrypted message or public identity
        </label>
        <p id="import-text-help">Include the BEGIN and END lines.</p>
        <textarea
          id="import-pasted-text"
          className="import-textbox"
          aria-describedby="import-text-help"
          rows={5}
          value={text}
          spellCheck={false}
          autoCapitalize="off"
          autoComplete="off"
          readOnly={busy}
          onChange={(e) => edit(e.target.value)}
        />
        <Button
          variant="contained"
          disabled={busy || !text.trim()}
          onClick={() =>
            run(async () => {
              const result = await api.Paste(text);
              return () => imported(result);
            })
          }
        >
          Import text
        </Button>
      </div>
    </section>
  );
}

export function SummaryLine({ s }: { s: Summary }) {
  return (
    <p className="notice">
      <b>{s.name}</b> · {s.contacts} contacts · {s.messages} messages ·{" "}
      {s.drafts} drafts · {s.files} files · {size(s.bytes)}
    </p>
  );
}
export function Backup({
  v,
  run,
  busy,
  contactLabel,
}: {
  v: View;
  run: Run;
  busy: boolean;
  contactLabel: (c: Contact) => string;
}) {
  const [s, set] = useState<Selection>({
    contacts: true,
    all: true,
    attachments: true,
    drafts: true,
    settings: true,
    conversations: [],
  });
  const [review, show] = useState<{ selection: Selection; summary: Summary }>();
  const revision = useRef(0);
  const [pass, password] = useState("");
  const [destination, setDestination] = useState("");
  const [savedPath, setSavedPath] = useState("");
  const change = (next: Selection) => {
    revision.current++;
    show(undefined);
    password("");
    set(next);
  };
  return (
    <section>
      <p>
        Your identity and private keys are included. Each selected conversation
        includes its contact and historical keys. Drafts and attachments follow
        the conversation selection.
      </p>
      <fieldset disabled={busy} className="backup-options">
        <legend>Include in backup</legend>
        <div className="checks">
          {(
            ["contacts", "all", "attachments", "drafts", "settings"] as const
          ).map((k) => (
            <FormControlLabel
              key={k}
              control={
                <Checkbox
                  checked={s[k]}
                  onChange={(e) => change({ ...s, [k]: e.target.checked })}
                />
              }
              label={
                k === "all"
                  ? "All conversations"
                  : k[0].toUpperCase() + k.slice(1)
              }
            />
          ))}
        </div>
        {!s.all &&
          v.contacts.map((c) => (
            <FormControlLabel
              key={c.id}
              label={contactLabel(c)}
              control={
                <Checkbox
                  checked={s.conversations.includes(c.id)}
                  onChange={(e) =>
                    change({
                      ...s,
                      conversations: e.target.checked
                        ? [...s.conversations, c.id]
                        : s.conversations.filter((x) => x !== c.id),
                    })
                  }
                />
              }
            />
          ))}
      </fieldset>
      {!s.attachments && (
        <p>
          Omitted attachments and their complete message envelopes cannot be
          exported from this backup.
        </p>
      )}
      <fieldset className="destination" disabled={busy}>
        <legend>Save location</legend>
        <div className="folder-controls">
          <span className="backup-path">
            {destination || "Choose where to save the .pqbackup file."}
          </span>
          <Button
            variant="outlined"
            onClick={() =>
              run(async () => {
                setDestination(await api.ChooseBackupDestination());
                setSavedPath("");
              })
            }
          >
            {destination ? "Change location…" : "Choose location…"}
          </Button>
        </div>
      </fieldset>
      <Button
        disabled={busy}
        onClick={() =>
          run(async () => {
            const requested = revision.current;
            password("");
            const summary = await api.Estimate(s);
            if (requested === revision.current) show({ selection: s, summary });
          })
        }
      >
        Review selection
      </Button>
      {review && !busy && !v.backupReviewed && (
        <p role="status">Vault contents changed. Review the selection again.</p>
      )}
      {review && v.backupReviewed && (
        <div className="backup-review">
          <SummaryLine s={review.summary} />
          <TextField
            fullWidth
            type="password"
            label="Current master password"
            autoComplete="off"
            value={pass}
            onChange={(e) => password(e.target.value)}
          />
          <Button
            variant="contained"
            disabled={busy || !pass || !destination}
            onClick={() =>
              run(async () => {
                try {
                  await api.Backup(pass, review.selection, destination);
                  setSavedPath(destination);
                  setDestination("");
                  show(undefined);
                } finally {
                  password("");
                }
              }, true)
            }
          >
            Save encrypted backup
          </Button>
        </div>
      )}
      {savedPath && (
        <p className="notice backup-path" role="status">
          Backup saved to {savedPath}
        </p>
      )}
      <RestoreHelp />
    </section>
  );
}

export function Settings({ v, run }: { v: View; run: Run }) {
  const [mins, set] = useState(String(v.minutes)),
    [saved, setSaved] = useState("");
  const validMinutes = /^\d+$/.test(mins) && Number(mins) <= 240;
  const [old, setOld] = useState(""),
    [next, setNext] = useState(""),
    [confirm, setConfirm] = useState("");
  return (
    <section>
      <FormControlLabel
        control={
          <Checkbox
            checked={v.theme === "dark"}
            onChange={() =>
              run(() =>
                api.Settings(v.minutes, v.theme === "dark" ? "light" : "dark"),
              )
            }
          />
        }
        label="Dark theme"
      />
      <div className="row">
        <TextField
          type="number"
          label="Auto-lock after minutes"
          helperText="0–240 minutes. Use 0 to disable auto-lock."
          slotProps={{ htmlInput: { min: 0, max: 240, step: 1 } }}
          value={mins}
          onChange={(e) => {
            set(e.target.value);
            setSaved("");
          }}
        />
        <Button
          disabled={!validMinutes}
          onClick={() =>
            run(async () => {
              await api.Settings(Number(mins), v.theme);
              setSaved("Auto-lock setting saved.");
            })
          }
        >
          Save timer
        </Button>
      </div>
      <h3>Change master password</h3>
      <p>Previously exported backups keep their original password.</p>
      <form
        className="fields"
        onSubmit={(e) => {
          e.preventDefault();
          void run(async () => {
            await api.Password(old, next, confirm);
            setOld("");
            setNext("");
            setConfirm("");
            setSaved("Master password changed.");
          });
        }}
      >
        {[
          [old, setOld, "Current password"],
          [next, setNext, "New password"],
          [confirm, setConfirm, "Confirm new password"],
        ].map(([value, setter, label]) => (
          <TextField
            key={String(label)}
            required
            label={String(label)}
            type="password"
            autoComplete="off"
            helperText={
              label === "New password"
                ? "Use at least 10 characters."
                : undefined
            }
            value={String(value)}
            onChange={(e) => (setter as (s: string) => void)(e.target.value)}
          />
        ))}
        <Button
          type="submit"
          disabled={!old || next.length < 10 || next !== confirm}
        >
          Change password
        </Button>
      </form>
      <p role="status">{saved}</p>
    </section>
  );
}

function RestoreHelp() {
  return (
    <details className="verify-identity">
      <summary>Restore into a fresh profile</summary>
      <p>
        Launch this app again with <code>--profile recovered</code> using an
        unused profile name. Choose <b>Restore a backup</b> on the setup screen.
        Use the backup password to unlock the restored vault.
      </p>
    </details>
  );
}

export function Gate({ v, run }: { v: View; run: Run }) {
  const [name, setName] = useState(""),
    [pass, setPass] = useState(""),
    [confirm, setConfirm] = useState(""),
    [restore, setRestore] = useState(false),
    [review, setReview] = useState<Summary>();
  const create = v.phase === "new";
  return (
    <main className="gate">
      <div className="gatepanel">
        <div className="brand">Secure Chat</div>
        {v.restoreWarning && <p role="alert">{v.restoreWarning}</p>}
        <h1>
          {restore
            ? "Restore your vault"
            : create
              ? "Create your vault"
              : "Welcome back"}
        </h1>
        <p>
          {restore
            ? "Select your encrypted backup and enter the password used to create it."
            : create
              ? "Your master password protects this device. If you lose it, there is no password recovery."
              : "Unlock your local conversation history."}
        </p>
        {review ? (
          <>
            <SummaryLine s={review} />
            <Button
              variant="contained"
              onClick={() =>
                run(async () => {
                  await api.FinishRestore(true);
                  setReview(undefined);
                  setRestore(false);
                })
              }
            >
              Restore into a new vault
            </Button>
          </>
        ) : (
          <form
            className="fields"
            autoComplete="off"
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () => {
                if (restore) {
                  const s = await api.ReviewRestore(pass);
                  if (s.name) setReview(s);
                } else await api.Open(name, pass, confirm, create);
                setPass("");
                setConfirm("");
              });
            }}
          >
            {create && !restore && (
              <TextField
                label="Display name"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            )}
            <TextField
              label={restore ? "Backup password" : "Master password"}
              helperText={
                create && !restore ? "Use at least 10 characters." : undefined
              }
              type="password"
              required
              value={pass}
              onChange={(e) => setPass(e.target.value)}
            />
            {create && !restore && (
              <TextField
                label="Confirm master password"
                type="password"
                required
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
              />
            )}
            <Button
              variant="contained"
              type="submit"
              disabled={
                create &&
                !restore &&
                (pass.length < 10 || pass !== confirm || !name.trim())
              }
            >
              {restore
                ? "Select backup and review"
                : create
                  ? "Create encrypted vault"
                  : "Unlock vault"}
            </Button>
          </form>
        )}
        {create && (
          <Button
            onClick={() =>
              run(async () => {
                if (restore) await api.FinishRestore(false);
                setReview(undefined);
                setPass("");
                setRestore(!restore);
              })
            }
          >
            {restore ? "Back to setup" : "Restore a backup"}
          </Button>
        )}
        {!create && <RestoreHelp />}
      </div>
    </main>
  );
}
