import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Alert,
  Button,
  Chip,
  createTheme,
  CssBaseline,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  LinearProgress,
  Snackbar,
  TextField,
  ThemeProvider,
} from "@mui/material";
import Markdown from "react-markdown";
import "@fontsource-variable/dm-sans/wght.css";
import "./style.css";
import { api, size, type Contact, type View } from "./api";
import { Backup, Fingerprints, Gate, Settings } from "./dialogs";

type Panel = "Contacts" | "My identity" | "Import" | "Settings" | "Backup" | "";
const localDate = (s: string) =>
  new Date(s).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
const time = (s: string) =>
  new Date(s).toLocaleTimeString(undefined, {
    hour: "2-digit",
    minute: "2-digit",
  });
function App() {
  const [v, set] = useState<View>();
  const [panel, open] = useState<Panel>("");
  const [notice, tell] = useState("");
  const [identityPath, setIdentityPath] = useState("");
  const [busy, work] = useState(false);
  const [progress, count] = useState(0);
  const [search, filter] = useState("");
  const [paste, typePaste] = useState("");
  const [text, type] = useState("");
  const [contact, inspect] = useState<Contact>();
  const [preview, image] = useState("");
  const [saveFile, confirmSave] = useState("");
  const revision = useRef(0),
    pendingSave = useRef<Promise<string | null>>(Promise.resolve(null)),
    dirty = useRef(false),
    scope = useRef(""),
    timeline = useRef<HTMLDivElement>(null),
    anchor = useRef<{ id: string; top: number } | undefined>(undefined),
    lastActive = useRef("");
  const refresh = async () => {
    const rev = ++revision.current;
    const next = await api.State();
    if (rev !== revision.current) return;
    if (next.active !== scope.current || !dirty.current) {
      type(next.draft.text || "");
      scope.current = next.active;
      dirty.current = false;
    }
    set(next);
  };
  const clear = () => {
    ++revision.current;
    dirty.current = false;
    scope.current = "";
    set(undefined);
    type("");
    open("");
    filter("");
    typePaste("");
    inspect(undefined);
    image("");
    confirmSave("");
    tell("");
    setIdentityPath("");
    anchor.current = undefined;
    void refresh().catch((e) => tell(String(e)));
  };
  const run = async (fn: (saveError: string | null) => Promise<unknown>) => {
    work(true);
    count(0);
    try {
      const saveError = await pendingSave.current;
      await fn(saveError);
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e);
      if (message !== "cancelled") tell(message);
    } finally {
      try {
        await refresh();
      } catch (e) {
        tell(String(e));
      }
      work(false);
    }
  };
  useEffect(() => {
    void refresh().catch((e) => tell(String(e)));
    const off = [
      window.runtime.EventsOn("locked", clear),
      window.runtime.EventsOn("imports", (s: string) => {
        tell(s);
        void refresh().catch((e) => tell(String(e)));
      }),
      window.runtime.EventsOn("progress", count),
    ];
    window.runtime.OnFileDrop(() => {}, false);
    let last = 0;
    const activity = () => {
      if (Date.now() - last > 5000) {
        last = Date.now();
        void api.Activity();
      }
    };
    window.addEventListener("keydown", activity);
    window.addEventListener("pointerdown", activity);
    return () => {
      off.forEach((f) => f());
      window.removeEventListener("keydown", activity);
      window.removeEventListener("pointerdown", activity);
    };
  }, []);
  const remember = () => {
    const el = timeline.current;
    if (!el) return;
    const top = el.getBoundingClientRect().top;
    const first = Array.from(
      el.querySelectorAll<HTMLElement>("[data-msg]"),
    ).find((m) => m.getBoundingClientRect().bottom > top);
    if (first)
      anchor.current = {
        id: first.dataset.msg!,
        top: first.getBoundingClientRect().top - top,
      };
  };
  useLayoutEffect(() => {
    const el = timeline.current;
    if (!el || !v) return;
    if (lastActive.current !== v.active) {
      el.scrollTop = el.scrollHeight;
      lastActive.current = v.active;
      remember();
    } else if (anchor.current) {
      const a = anchor.current;
      const msg = Array.from(
        el.querySelectorAll<HTMLElement>("[data-msg]"),
      ).find((m) => m.dataset.msg === a.id);
      if (msg)
        el.scrollTop +=
          msg.getBoundingClientRect().top -
          el.getBoundingClientRect().top -
          a.top;
    }
  }, [v]);
  const theme = useMemo(
    () =>
      createTheme({
        palette: {
          mode: v?.theme || "light",
          primary: { main: v?.theme === "dark" ? "#91d8ca" : "#086555" },
        },
        typography: {
          fontFamily: '"DM Sans Variable",system-ui,sans-serif',
          button: { textTransform: "none", fontWeight: 650 },
        },
        shape: { borderRadius: 10 },
      }),
    [v?.theme],
  );
  const current = v?.contacts?.find((c) => c.id === v.active);
  const choose = (id: string) =>
    run(async () => {
      dirty.current = false;
      await api.Select(id);
      open("");
      inspect(undefined);
    });
  const edit = (s: string) => {
    if (!v) return;
    type(s);
    dirty.current = true;
    const id = v.active;
    pendingSave.current = pendingSave.current.then(async () => {
      try {
        await api.Text(id, s);
        return null;
      } catch (e) {
        const error = String(e);
        tell(error);
        return error;
      }
    });
  };
  const send = (copy: boolean, id = "") => {
    if (!v) return;
    const save = pendingSave.current;
    const exportingEdit = !id && dirty.current;
    void run(async (saveError) => {
      if (exportingEdit && saveError !== null) throw saveError;
      await api.Export(v.active, id, copy);
      if (pendingSave.current === save && saveError === null) dirty.current = false;
      tell(copy ? "Encrypted message copied" : "Encrypted message exported");
    });
  };
  const close = () => {
    open("");
    inspect(undefined);
    typePaste("");
  };
  const candidate = v?.approvals?.[0];
  const contacts = v?.contacts || [];
  const msgs = v?.messages || [];
  return (
    <ThemeProvider theme={theme}>
      <CssBaseline />
      <div className="app" data-theme={theme.palette.mode}>
        {!v ? (
          <main className="gate">Opening vault…</main>
        ) : v.phase !== "open" ? (
          <Gate key={v.phase} v={v} run={run} />
        ) : (
          <>
            <aside>
              <div className="brand">
                <i aria-hidden="true">S</i> Secure Chat
              </div>
              <Button variant="contained" onClick={() => open("Contacts")}>
                ＋ New chat
              </Button>
              <TextField
                size="small"
                label="Find conversation"
                value={search}
                onChange={(e) => filter(e.target.value)}
              />
              <div className="label">Conversations</div>
              <nav>
                {contacts
                  .filter((c) =>
                    c.name.toLowerCase().includes(search.toLowerCase()),
                  )
                  .map((c) => (
                    <button
                      className={v.active === c.id ? "selected" : ""}
                      key={c.id}
                      onClick={() => choose(c.id)}
                    >
                      <b className="avatar">{c.name.slice(0, 1)}</b>
                      <span>{c.name}</span>
                      {c.new > 0 && <small>{c.new}</small>}
                    </button>
                  ))}
              </nav>
              <footer>
                {(
                  [
                    "Contacts",
                    "My identity",
                    "Import",
                    "Settings",
                    "Backup",
                  ] as Panel[]
                ).map((p) => (
                  <button key={p} onClick={() => open(p)}>
                    {p}
                  </button>
                ))}
                <button onClick={() => run(() => api.Lock())}>
                  Lock vault
                </button>
              </footer>
            </aside>
            <main className="conversation">
              <header>
                <div>
                  <div className="label">
                    {current ? "Conversation" : "Workspace"}
                  </div>
                  <h2>{current?.name || "Conversations"}</h2>
                </div>
                {current && (
                  <Chip
                    size="small"
                    label={current.trust}
                    onClick={() => inspect(current)}
                  />
                )}
                <span className="vaultstate">● Vault unlocked</span>
              </header>
              {!current ? (
                <div className="empty">
                  <span className="brandmark">S</span>
                  <h1>Start a conversation</h1>
                  <p>
                    Import a contact’s signed identity to exchange encrypted
                    messages.
                  </p>
                  <Button variant="contained" onClick={() => open("Import")}>
                    Import an identity
                  </Button>
                  <Button onClick={() => open("My identity")}>
                    Share my identity
                  </Button>
                </div>
              ) : (
                <>
                  <div className="timeline" ref={timeline} onScroll={remember}>
                    {msgs.length === 0 && (
                      <div className="empty">
                        <h2>A new conversation</h2>
                        <p>Write a message or drop files into the composer.</p>
                      </div>
                    )}
                    {msgs.map((m, i) => {
                      const mine = m.sender === v.self.id;
                      const date = localDate(m.created);
                      return (
                        <div key={m.sender + m.id} data-msg={m.sender + m.id}>
                          {(i === 0 ||
                            date !== localDate(msgs[i - 1].created)) && (
                            <div className="date">{date}</div>
                          )}
                          <article className={mine ? "mine" : ""}>
                            <div className="by">
                              {mine ? "You" : current.name} · {time(m.created)}
                            </div>
                            <div className="bubble">
                              <Markdown
                                skipHtml
                                allowedElements={[
                                  "p",
                                  "strong",
                                  "em",
                                  "code",
                                  "pre",
                                  "ul",
                                  "ol",
                                  "li",
                                  "blockquote",
                                  "h1",
                                  "h2",
                                  "h3",
                                  "br",
                                  "a",
                                ]}
                                components={{
                                  a: ({ children }) => <span>{children}</span>,
                                }}
                              >
                                {m.text}
                              </Markdown>
                              {(m.files || []).map((f, j) => (
                                <div className="file" key={j}>
                                  <b>{f.name}</b>
                                  <small>{size(f.size)}</small>
                                  {f.blob ? (
                                    <>
                                      <Button
                                        size="small"
                                        onClick={() => confirmSave(f.blob)}
                                      >
                                        Save
                                      </Button>
                                      {/\.(jpe?g|png)$/i.test(f.name) && (
                                        <Button
                                          size="small"
                                          onClick={() =>
                                            run(async () =>
                                              image(await api.Preview(f.blob)),
                                            )
                                          }
                                        >
                                          Preview
                                        </Button>
                                      )}
                                    </>
                                  ) : (
                                    <small>Omitted from backup</small>
                                  )}
                                </div>
                              ))}
                            </div>
                            <div className="meta">
                              {m.state}
                              {new Date(m.created).getTime() >
                              Date.now() + 300000
                                ? " · Sender time is in the future"
                                : ""}
                              {mine && (
                                <button onClick={() => send(false, m.id)}>
                                  Export again
                                </button>
                              )}
                            </div>
                          </article>
                        </div>
                      );
                    })}
                  </div>
                  <div className="composer">
                    {(v.draft.files || []).map((f) => (
                      <Chip
                        key={f.blob}
                        label={f.name}
                        onDelete={() => run(() => api.Remove(v.active, f.blob))}
                      />
                    ))}
                    <textarea
                      aria-label="Message"
                      placeholder={`Message ${current.name}…`}
                      value={text}
                      readOnly={busy}
                      onChange={(e) => edit(e.target.value)}
                    />
                    <div className="row">
                      <Button onClick={() => run(() => api.Pick())}>
                        ＋ Attach
                      </Button>
                      <span className="spacer" />
                      <Button disabled={busy} onClick={() => send(true)}>
                        Copy armored
                      </Button>
                      <Button
                        variant="contained"
                        disabled={busy}
                        onClick={() => send(false)}
                      >
                        Encrypt &amp; export
                      </Button>
                    </div>
                  </div>
                </>
              )}
            </main>
            <Dialog open={!!panel} onClose={close} fullWidth maxWidth="sm">
              <DialogTitle>{panel}</DialogTitle>
              <DialogContent>
                {panel === "My identity" ? (
                  <>
                    <h2>{v.self.name}</h2>
                    <p>
                      Share one public identity file with your contact. Export saves it in
                      the Secure Chat Exports folder in your home directory.
                    </p>
                    <Button
                      disabled={busy}
                      variant="contained"
                      onClick={() => run(async () => {
                        setIdentityPath("");
                        setIdentityPath(await api.ExportIdentity());
                      })}
                    >
                      Export identity
                    </Button>
                    <Button disabled={busy} onClick={() => run(async () => {
                      setIdentityPath("");
                      await api.Identity(false);
                      tell("Public identity saved");
                    })}>
                      Save as…
                    </Button>
                    <Button disabled={busy} onClick={() => run(async () => {
                      await api.Identity(true);
                      tell("Public identity copied");
                    })}>
                      Copy armored identity
                    </Button>
                    {identityPath && <p role="status" className="identity-path">Saved to <code>{identityPath}</code></p>}
                    <details>
                      <summary>Compare public key fingerprints</summary>
                      <p>
                        Your contacts use your public signing key to verify messages from you
                        and your public encryption key to send messages only you can open.
                        Compare both fingerprints with your contact. This export contains only
                        public identity information.
                      </p>
                      <Fingerprints c={v.self} />
                    </details>
                  </>
                ) : panel === "Import" ? (
                  <div className="fields">
                    <p>
                      Drop files anywhere, choose files, or paste an armored
                      identity or message.
                    </p>
                    <Button
                      variant="outlined"
                      onClick={() => run(() => api.Pick())}
                    >
                      Choose files
                    </Button>
                    <TextField
                      multiline
                      minRows={3}
                      label="Armored text"
                      value={paste}
                      onChange={(e) => typePaste(e.target.value)}
                    />
                    <Button
                      disabled={!paste}
                      onClick={() =>
                        run(async () => {
                          tell(await api.Paste(paste));
                          typePaste("");
                          open("");
                        })
                      }
                    >
                      Import text
                    </Button>
                  </div>
                ) : panel === "Contacts" ? (
                  <>
                    <Button onClick={() => open("Import")}>
                      Import contact
                    </Button>
                    {contacts.map((c) => (
                      <div className="row contact" key={c.id}>
                        <b>{c.name}</b>
                        <Chip
                          size="small"
                          label={c.trust}
                          onClick={() => inspect(c)}
                        />
                        <span className="spacer" />
                        <Button onClick={() => choose(c.id)}>Open chat</Button>
                      </div>
                    ))}
                  </>
                ) : panel === "Settings" ? (
                  <Settings v={v} run={run} />
                ) : panel === "Backup" ? (
                  <Backup v={v} run={run} />
                ) : null}
              </DialogContent>
              <DialogActions>
                <Button onClick={close}>Close</Button>
              </DialogActions>
            </Dialog>
            <Dialog open={!!contact} onClose={() => inspect(undefined)}>
              <DialogTitle>{contact?.name}</DialogTitle>
              {contact && (
                <DialogContent>
                  <p>
                    Compare both fingerprints over an independent channel before
                    verifying this contact.
                  </p>
                  <Fingerprints c={contact} />
                  {["Verified", "Blocked", "Unverified"].map((s) => (
                    <Button
                      key={s}
                      onClick={() =>
                        run(async () => {
                          await api.Trust(
                            contact.id,
                            s,
                            contact.sign_fp,
                            contact.kem_fp,
                          );
                          inspect(undefined);
                        })
                      }
                    >
                      {s === "Verified"
                        ? "Mark verified"
                        : s === "Blocked"
                          ? "Block"
                          : "Mark unverified"}
                    </Button>
                  ))}
                </DialogContent>
              )}
            </Dialog>
            <Dialog open={!!candidate}>
              <DialogTitle>Review incoming identity</DialogTitle>
              {candidate && (
                <DialogContent>
                  <h2>{candidate.candidate.name}</h2>
                  <p>
                    The signature is valid. Confirm the fingerprints
                    independently to establish who owns these keys.
                  </p>
                  <Fingerprints c={candidate.candidate} />
                  <Button
                    onClick={() =>
                      run(() => api.Decide(candidate.token, false))
                    }
                  >
                    Decline
                  </Button>
                  <Button
                    variant="contained"
                    onClick={() => run(() => api.Decide(candidate.token, true))}
                  >
                    Accept identity
                  </Button>
                </DialogContent>
              )}
            </Dialog>
            <Dialog open={!!preview} onClose={() => image("")}>
              <DialogTitle>Image preview</DialogTitle>
              <DialogContent>
                {preview && (
                  <img
                    src={preview}
                    alt="Selected attachment"
                    style={{ maxWidth: "100%" }}
                  />
                )}
              </DialogContent>
              <DialogActions>
                <Button onClick={() => image("")}>Close</Button>
              </DialogActions>
            </Dialog>
            <Dialog open={!!saveFile} onClose={() => confirmSave("")}>
              <DialogTitle>Save decrypted attachment?</DialogTitle>
              <DialogContent>
                The selected file will be readable outside your encrypted vault.
              </DialogContent>
              <DialogActions>
                <Button onClick={() => confirmSave("")}>Cancel</Button>
                <Button
                  onClick={() =>
                    run(async () => {
                      const id = saveFile;
                      confirmSave("");
                      await api.SaveAttachment(id);
                    })
                  }
                >
                  Choose destination
                </Button>
              </DialogActions>
            </Dialog>
          </>
        )}
        {busy && (
          <div className="working" role="status">
            <LinearProgress />
            {progress > 0 ? (
              <>
                {size(progress)} processed{" "}
                <Button size="small" onClick={() => api.Cancel()}>
                  Cancel
                </Button>
              </>
            ) : (
              "Working…"
            )}
          </div>
        )}
        <Snackbar
          open={!!notice}
          autoHideDuration={6500}
          onClose={() => tell("")}
        >
          <Alert severity="info" onClose={() => tell("")}>
            {notice}
          </Alert>
        </Snackbar>
      </div>
    </ThemeProvider>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
