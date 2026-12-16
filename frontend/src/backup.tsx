import { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import {
  api,
  size,
  type BackupCatalog,
  type BackupFile,
  type Contact,
  type Run,
  type Selection,
  type Summary,
  type View,
} from "./api";
import { RestoreProfile } from "./dialogs";

const fileKey = (f: BackupFile) => f.contact + "/" + f.blob;
const bytes = (n: number) => n.toLocaleString() + " bytes";
const readable = (n: number) => (n < 1024 ? bytes(n) : size(n));
const canPreview = (f: BackupFile) =>
  /\.(png|jpe?g)$/i.test(f.name) && f.size <= 4 * 1024 * 1024;
type Estimate = { selection: Selection; summary: Summary };

function AttachmentPreview({ file }: { file: BackupFile }) {
  const [open, setOpen] = useState(false);
  const [image, setImage] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    if (!open) return;
    let active = true;
    api.BackupThumbnail(file.blob).then(
      (uri) => {
        if (active) setImage(uri);
      },
      (err) => {
        if (active) setError(String(err));
      },
    );
    return () => {
      active = false;
    };
  }, [open, file.blob]);
  return (
    <div className="backup-preview">
      <Button
        size="small"
        aria-expanded={open}
        aria-label={(open ? "Hide preview of " : "Preview ") + file.name}
        onClick={() => {
          setOpen(!open);
          setImage("");
          setError("");
        }}
      >
        {open ? "Hide preview" : "Preview"}
      </Button>
      {open &&
        (image ? (
          <img src={image} alt={file.name} />
        ) : (
          <small role="status">{error || "Loading preview…"}</small>
        ))}
    </div>
  );
}

function AllCheckbox({
  label,
  total,
  selected,
  onChange,
}: {
  label: string;
  total: number;
  selected: number;
  onChange: (on: boolean) => void;
}) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (ref.current)
      ref.current.indeterminate = selected > 0 && selected < total;
  }, [selected, total]);
  return (
    <label className="backup-all">
      <input
        type="checkbox"
        ref={ref}
        checked={total > 0 && selected === total}
        disabled={total === 0}
        onChange={(e) => onChange(e.target.checked)}
      />
      {label}
    </label>
  );
}

export function Backup({
  v,
  draftError,
  run,
  busy,
  contactLabel,
}: {
  v: View;
  draftError: string;
  run: Run;
  busy: boolean;
  contactLabel: (c: Contact) => string;
}) {
  const [peers, setPeers] = useState(() => v.contacts.map((c) => c.id));
  const [drafts, setDrafts] = useState(true);
  const [contacts, setContacts] = useState(true);
  const [settings, setSettings] = useState(true);
  const [omitted, setOmitted] = useState(() => new Set<string>());
  const [sort, setSort] = useState("largest");
  const [fileLimit, setFileLimit] = useState(50);
  const [catalog, setCatalog] = useState<BackupCatalog>();
  const [catalogError, setCatalogError] = useState("");
  const [partial, setPartial] = useState(false);
  const [reload, setReload] = useState(0);
  const [estimate, setEstimate] = useState<Estimate>();
  const [estimateError, setEstimateError] = useState<{
    selection: Selection;
    message: string;
  }>();
  const [review, setReview] = useState<Estimate>();
  const [acceptedOmissions, acceptOmissions] = useState<Summary>();
  const [pass, setPass] = useState("");
  const [destination, setDestination] = useState("");
  const [saved, setSaved] = useState("");
  const scope = partial ? peers : null;
  useEffect(() => {
    let active = true;
    setCatalog(undefined);
    setCatalogError("");
    api.BackupCatalog(scope).then(
      (result) => {
        if (active) setCatalog(result);
      },
      (err) => {
        if (active) setCatalogError(String(err));
      },
    );
    return () => {
      active = false;
    };
  }, [scope, reload, v.backupRevision]);

  const names = new Map(v.contacts.map((c) => [c.id, contactLabel(c)]));
  const chosenPeers = useMemo(() => new Set(peers), [peers]);
  const includesActiveDraft = drafts && chosenPeers.has(v.active);
  const draftBlocked = includesActiveDraft && !!draftError;
  const available = useMemo(() => {
    return (catalog?.files ?? []).filter(
      (f) => chosenPeers.has(f.contact) && (drafts || !f.draft),
    );
  }, [catalog, chosenPeers, drafts]);
  const picked = useMemo(
    () => available.filter((f) => !omitted.has(fileKey(f))),
    [available, omitted],
  );
  const selection = useMemo<Selection>(
    () => ({
      revision: catalog?.revision,
      contacts,
      drafts,
      settings,
      all: false,
      conversations: peers,
      attachments: !v.recovery,
      pickedFiles: picked.map(({ contact, blob }) => ({ contact, blob })),
      omitEnvelopes: (catalog?.missingEnvelopes ?? []).filter((f) =>
        chosenPeers.has(f.contact),
      ),
    }),
    [
      catalog,
      contacts,
      drafts,
      settings,
      peers,
      picked,
      chosenPeers,
      v.recovery,
    ],
  );
  useEffect(() => {
    if (!catalog) return;
    let active = true;
    const timer = setTimeout(() => {
      api.Estimate(selection).then(
        (summary) => {
          if (active) setEstimate({ selection, summary });
        },
        (err) => {
          if (!active) return;
          if (String(err).includes("vault contents changed"))
            setReload((n) => n + 1);
          else setEstimateError({ selection, message: String(err) });
        },
      );
    }, 100);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [selection, catalog]);

  const ordered = useMemo(
    () =>
      [...available].sort(
        (a, b) =>
          (sort === "largest" ? b.size - a.size : a.size - b.size) ||
          a.name.localeCompare(b.name) ||
          fileKey(a).localeCompare(fileKey(b)),
      ),
    [available, sort],
  );
  const toggleFiles = (files: BackupFile[], on: boolean) =>
    setOmitted((before) => {
      const next = new Set(before);
      for (const f of files) {
        if (on) next.delete(fileKey(f));
        else next.add(fileKey(f));
      }
      return next;
    });
  const summary =
    estimate?.selection === selection ? estimate.summary : undefined;
  const reviewing =
    review?.selection === selection && v.backupReviewed
      ? review.summary
      : undefined;
  const needsConsent =
    !!reviewing?.missingExports?.length && acceptedOmissions !== reviewing;
  useEffect(() => {
    if (!reviewing) setPass("");
  }, [reviewing]);
  const changeReview = () => {
    setReview(undefined);
    setPass("");
  };
  const filesByPeer = new Map<string, BackupFile[]>();
  for (const f of ordered) {
    if (omitted.has(fileKey(f))) continue;
    const list = filesByPeer.get(f.contact);
    if (list) list.push(f);
    else filesByPeer.set(f.contact, [f]);
  }
  return (
    <section className="backup-panel">
      {v.recovery && (
        <Alert severity="warning">
          Recovery backup. This copy keeps file names and sizes, but cannot
          include attachment contents or outgoing export files. Save it
          separately from any complete backup.
        </Alert>
      )}
      <div className="backup-total">
        <div>
          <strong>Estimated backup size</strong>
          <output aria-live="polite">
            {summary
              ? bytes(summary.bytes)
              : catalogError || estimateError?.selection === selection
                ? "Unavailable"
                : "Calculating…"}
          </output>
        </div>
        <small>
          {peers.length} conversations · {picked.length} attachments
        </small>
      </div>
      {draftBlocked && (
        <Alert severity="error">
          The current draft has an unsaved edit ({draftError}). Correct or
          discard the edit, or exclude drafts or this conversation from the
          backup.
        </Alert>
      )}
      {catalogError && (
        <div role="alert">
          {catalogError}{" "}
          <Button
            onClick={() => {
              setPartial(true);
              setReload((n) => n + 1);
            }}
          >
            Load selected conversations
          </Button>
        </div>
      )}
      {estimateError?.selection === selection && (
        <p role="alert">{estimateError.message}</p>
      )}
      {review && !busy && !v.backupReviewed && (
        <p role="alert">Vault contents changed. Review the selection again.</p>
      )}
      {!reviewing ? (
        <>
          <div className="backup-columns">
            <fieldset className="backup-group" disabled={busy}>
              <legend>Conversations</legend>
              <AllCheckbox
                label="All conversations"
                total={v.contacts.length}
                selected={peers.length}
                onChange={(on) =>
                  setPeers(on ? v.contacts.map((c) => c.id) : [])
                }
              />
              <div className="backup-list">
                {v.contacts.length === 0 && <p>No conversations yet.</p>}
                {v.contacts.map((c) => {
                  const included = chosenPeers.has(c.id);
                  const live = included && summary;
                  const catalogSize =
                    catalog &&
                    !catalog.unknownSizes?.[c.id] &&
                    (!partial || scope?.includes(c.id))
                      ? (catalog.conversationBytes[c.id] ?? 0)
                      : undefined;
                  const n = live
                    ? (summary.conversationBytes?.[c.id] ?? 0)
                    : catalogSize;
                  return (
                    <label className="backup-row" key={c.id}>
                      <input
                        type="checkbox"
                        checked={included}
                        onChange={(e) =>
                          setPeers(
                            e.target.checked
                              ? [...peers, c.id]
                              : peers.filter((id) => id !== c.id),
                          )
                        }
                      />
                      <span>{contactLabel(c)}</span>
                      <small title={n === undefined ? undefined : bytes(n)}>
                        {n === undefined
                          ? "—"
                          : (live ? "" : "Full ") + readable(n)}
                      </small>
                    </label>
                  );
                })}
              </div>
            </fieldset>
            <fieldset className="backup-group" disabled={busy}>
              <legend>Attachments</legend>
              <div className="backup-file-tools">
                <AllCheckbox
                  label="All attachments"
                  total={available.length}
                  selected={picked.length}
                  onChange={(on) => toggleFiles(available, on)}
                />
                <TextField
                  select
                  size="small"
                  label="Sort by size"
                  value={sort}
                  onChange={(e) => setSort(e.target.value)}
                >
                  <MenuItem value="largest">Largest first</MenuItem>
                  <MenuItem value="smallest">Smallest first</MenuItem>
                </TextField>
              </div>
              <div className="backup-list">
                {ordered.length === 0 && (
                  <p>
                    {!catalog
                      ? "Loading attachments…"
                      : peers.length
                        ? "No available attachments."
                        : "Select a conversation to see its attachments."}
                  </p>
                )}
                {ordered.slice(0, fileLimit).map((f) => (
                  <div className="backup-file" key={fileKey(f)}>
                    <label className="backup-row">
                      <input
                        type="checkbox"
                        checked={!omitted.has(fileKey(f))}
                        onChange={(e) => toggleFiles([f], e.target.checked)}
                      />
                      <span>
                        {f.name}
                        <small>
                          {names.get(f.contact)}
                          {f.draft && " · Draft"}
                        </small>
                      </span>
                      <small title={bytes(f.size)}>{readable(f.size)}</small>
                    </label>
                    {canPreview(f) && <AttachmentPreview file={f} />}
                  </div>
                ))}
                {ordered.length > fileLimit && (
                  <Button
                    size="small"
                    onClick={() => setFileLimit((n) => n + 50)}
                  >
                    Show more files ({ordered.length - fileLimit} remaining)
                  </Button>
                )}
              </div>
            </fieldset>
          </div>
          <fieldset disabled={busy} className="backup-extra">
            <legend>Also include</legend>
            <label>
              <input
                type="checkbox"
                checked={drafts}
                onChange={(e) => setDrafts(e.target.checked)}
              />
              Drafts in selected conversations
            </label>
            <label>
              <input
                type="checkbox"
                checked={contacts}
                onChange={(e) => setContacts(e.target.checked)}
              />
              All contacts and trust records
            </label>
            <label>
              <input
                type="checkbox"
                checked={settings}
                onChange={(e) => setSettings(e.target.checked)}
              />
              Settings
            </label>
          </fieldset>
          <p className="backup-note">
            The total includes your identity, private keys, required contact
            keys and archive overhead. Omitting a file also excludes its
            complete outgoing message envelope.
          </p>
        </>
      ) : (
        <div className="backup-review">
          <h3>Review selection</h3>
          {reviewing.streamedText && (
            <Alert severity="info">
              This large backup uses format 2. Restore it with this version of
              Secure Chat or a newer version.
            </Alert>
          )}
          {!!reviewing.missingExports?.length && (
            <Alert severity="warning">
              These outgoing messages have missing or damaged encrypted export
              files. You can read them after restoring, but you cannot export
              them again.
              <ul>
                {reviewing.missingExports.map((m, index) => (
                  <li key={index}>
                    {names.get(m.contact)} ·{" "}
                    {new Date(m.created).toLocaleString()}
                  </li>
                ))}
              </ul>
              <label className="backup-all">
                <input
                  type="checkbox"
                  disabled={busy}
                  checked={!needsConsent}
                  onChange={(e) =>
                    acceptOmissions(e.target.checked ? reviewing : undefined)
                  }
                />
                Keep the messages without their export files
              </label>
            </Alert>
          )}
          <p>
            {reviewing.messages} messages · {reviewing.drafts} drafts ·{" "}
            {reviewing.contacts} contacts ·{" "}
            {settings ? "Settings included" : "Settings excluded"}
          </p>
          {v.contacts
            .filter((c) => chosenPeers.has(c.id))
            .map((c) => (
              <details className="backup-review-peer" key={c.id}>
                <summary>
                  {contactLabel(c)} ·{" "}
                  {readable(reviewing.conversationBytes?.[c.id] ?? 0)} ·{" "}
                  {filesByPeer.get(c.id)?.length ?? 0} attachments
                </summary>
                {(filesByPeer.get(c.id) ?? []).map((f) => (
                  <div className="backup-review-file" key={f.blob}>
                    <span>
                      {f.name}
                      {f.draft && " · Draft"}
                    </span>
                    <small>{bytes(f.size)}</small>
                    {canPreview(f) && <AttachmentPreview file={f} />}
                  </div>
                ))}
              </details>
            ))}
          <Button disabled={busy} onClick={changeReview}>
            Edit selection
          </Button>
        </div>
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
                const path = await api.ChooseBackupDestination();
                if (path) {
                  setDestination(path);
                  setSaved("");
                }
              })
            }
          >
            {destination ? "Change location…" : "Choose location…"}
          </Button>
        </div>
      </fieldset>
      {reviewing ? (
        <div className="backup-review">
          <TextField
            type="password"
            fullWidth
            label="Current master password"
            autoComplete="off"
            value={pass}
            onChange={(e) => setPass(e.target.value)}
          />
          <Button
            variant="contained"
            disabled={
              busy || draftBlocked || needsConsent || !pass || !destination
            }
            onClick={() =>
              run(async (saveError) => {
                if (includesActiveDraft && saveError) return;
                try {
                  await api.Backup(
                    pass,
                    { ...selection, revision: reviewing.revision },
                    destination,
                  );
                  setSaved(destination);
                  setDestination("");
                  setReview(undefined);
                } catch (err) {
                  if (String(err).includes("vault contents changed")) {
                    setReview(undefined);
                    setReload((n) => n + 1);
                  }
                  throw err;
                } finally {
                  setPass("");
                }
              }, true)
            }
          >
            Save encrypted backup
          </Button>
        </div>
      ) : (
        <Button
          variant="contained"
          disabled={busy || draftBlocked || !summary}
          onClick={() =>
            run(async (saveError) => {
              if (includesActiveDraft && saveError) return;
              const current = await api.ReviewBackup(selection).catch((err) => {
                if (String(err).includes("vault contents changed"))
                  setReload((n) => n + 1);
                throw err;
              });
              setReview({ selection, summary: current });
              setEstimate({ selection, summary: current });
            })
          }
        >
          Review selection
        </Button>
      )}
      {saved && (
        <p className="notice backup-path" role="status">
          Backup saved to {saved}
        </p>
      )}
      <div className="backup-recovery">
        <p>
          Backups use AES-256-GCM encryption and the master password used at
          export.
        </p>
        <RestoreProfile run={run} busy={busy} />
      </div>
    </section>
  );
}
