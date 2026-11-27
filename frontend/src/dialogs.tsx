import { useState } from "react";
import { Button, Checkbox, FormControlLabel, TextField } from "@mui/material";
import {
  api,
  size,
  type Contact,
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
type Run = (fn: () => Promise<unknown>) => Promise<void>;
export function SummaryLine({ s }: { s: Summary }) {
  return (
    <p className="notice">
      <b>{s.name}</b> · {s.contacts} contacts · {s.messages} messages ·{" "}
      {s.drafts} drafts · {s.files} files · {size(s.bytes)}
    </p>
  );
}
export function Backup({ v, run }: { v: View; run: Run }) {
  const [s, set] = useState<Selection>({
    contacts: true,
    all: true,
    attachments: true,
    drafts: true,
    settings: true,
    conversations: [],
  });
  const [summary, show] = useState<Summary>();
  const [pass, password] = useState("");
  const change = (next: Selection) => {
    show(undefined);
    set(next);
  };
  return (
    <section>
      <p>
        Your identity and private keys are included. Each selected conversation
        includes its contact and historical keys.
      </p>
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
            label={c.name}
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
      {!s.attachments && (
        <p>
          Omitted attachments and their complete message envelopes cannot be
          exported from this backup.
        </p>
      )}
      <Button onClick={() => run(async () => show(await api.Estimate(s)))}>
        Review selection
      </Button>
      {summary && (
        <>
          <SummaryLine s={summary} />
          <TextField
            fullWidth
            type="password"
            label="Current master password"
            value={pass}
            onChange={(e) => password(e.target.value)}
          />
          <Button
            variant="contained"
            onClick={() =>
              run(async () => {
                try {
                  await api.Backup(pass, s);
                } finally {
                  password("");
                }
              })
            }
          >
            Export encrypted backup
          </Button>
        </>
      )}
    </section>
  );
}

export function Settings({ v, run }: { v: View; run: Run }) {
  const [mins, set] = useState(v.minutes);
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
          helperText="Use 0 to disable the timer"
          value={mins}
          onChange={(e) => set(Number(e.target.value))}
        />
        <Button onClick={() => run(() => api.Settings(mins, v.theme))}>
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
            value={String(value)}
            onChange={(e) => (setter as (s: string) => void)(e.target.value)}
          />
        ))}
        <Button type="submit">Change password</Button>
      </form>
    </section>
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
        <div className="brand">
          <i aria-hidden="true">S</i> Secure Chat
        </div>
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
            <Button variant="contained" type="submit">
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
      </div>
    </main>
  );
}
