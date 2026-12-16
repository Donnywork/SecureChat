import { Events } from "@wailsio/runtime";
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
  ThemeProvider,
  useMediaQuery,
} from "@mui/material";
import Markdown from "react-markdown";
import "@fontsource-variable/dm-sans/wght.css";
import "@fontsource/dm-serif-text/latin-400.css";
import {
  ArrowUp,
  ArrowUpFromLine,
  FileText,
  Plus,
  ShieldCheck,
  ShieldQuestionMark,
} from "lucide-react";
import "./style.css";
import { api, size, type Contact, type Run, type View } from "./api";
import { Backup } from "./backup";
import { Fingerprints, Gate, ImportPanel, Settings } from "./dialogs";
import { IdentityPanel } from "./identity";
import { MessageExport } from "./message-export";

import { Sidebar, SidebarToggle, type Panel } from "./sidebar";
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
  const [failure, setFailure] = useState("");
  const [importReport, setImportReport] = useState("");
  const [draftError, setDraftError] = useState("");
  const [atBottom, setAtBottom] = useState(true);
  const [busy, work] = useState(false);
  const [cancellable, setCancellable] = useState(false);
  const [progress, count] = useState(0);
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const sidebarToggleRef = useRef<HTMLButtonElement>(null);
  const priorSidebarOpen = useRef(sidebarOpen);
  const toggleSidebar = () => setSidebarOpen((expanded) => !expanded);
  useLayoutEffect(() => {
    if (priorSidebarOpen.current !== sidebarOpen)
      sidebarToggleRef.current?.focus();
    priorSidebarOpen.current = sidebarOpen;
  }, [sidebarOpen]);
  const [text, type] = useState("");
  const [contact, inspect] = useState<Contact>();
  const [preview, image] = useState("");
  const [saveFile, confirmSave] = useState("");
  const [exporting, showExport] = useState(false);
  const revision = useRef(0),
    running = useRef<symbol | null>(null),
    locking = useRef(false),
    follow = useRef(true),
    pendingSave = useRef<Promise<string | null>>(Promise.resolve(null)),
    dirty = useRef(false),
    scope = useRef(""),
    composerInput = useRef<HTMLTextAreaElement>(null),
    exportAction = useRef<HTMLButtonElement>(null),
    restoreExportFocus = useRef(false),
    timeline = useRef<HTMLDivElement>(null),
    anchor = useRef<{ id: string; top: number } | undefined>(undefined),
    lastActive = useRef("");
  const refresh = async () => {
    if (locking.current) return;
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
    running.current = null;
    work(false);
    dirty.current = false;
    scope.current = "";
    set(undefined);
    type("");
    open("");
    inspect(undefined);
    image("");
    confirmSave("");
    showExport(false);
    tell("");
    setFailure("");
    setImportReport("");
    setDraftError("");
    anchor.current = undefined;
    pendingSave.current = Promise.resolve(null);
  };
  const locked = () => {
    clear();
    void refresh().catch((e) => setFailure(String(e)));
  };
  // Lock must still work while another action owns the busy indicator. Hide
  // the session immediately, including while Go finishes an in-flight post.
  const lock = async () => {
    if (locking.current) return;
    locking.current = true;
    const save = pendingSave.current;
    clear();
    try {
      await save;
      await api.Lock();
    } catch (e) {
      setFailure(`Could not lock vault: ${String(e)}`);
    } finally {
      locking.current = false;
      void refresh().catch((e) => setFailure(String(e)));
    }
  };
  const run: Run = async (fn, canCancel = false) => {
    if (running.current || locking.current) return;
    const action = Symbol();
    running.current = action;
    setFailure("");
    work(true);
    setCancellable(canCancel);
    count(0);
    try {
      const saveError = await pendingSave.current;
      if (running.current !== action) return;
      const apply = await fn(saveError);
      if (running.current === action) apply?.();
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e);
      if (running.current === action && message !== "cancelled")
        setFailure(message);
    } finally {
      try {
        if (running.current === action) await refresh();
      } catch (e) {
        if (running.current === action) setFailure(String(e));
      }
      if (running.current === action) {
        running.current = null;
        work(false);
      }
    }
  };
  useEffect(() => {
    void refresh().catch((e) => tell(String(e)));
    const off = [
      Events.On("locked", locked),
      Events.On("import-blocked", () => {
        if (!locking.current)
          tell("Files cannot be imported during read-only recovery.");
      }),
      Events.On("imports", ({ data: s }) => {
        if (locking.current) return;
        if (s) {
          setImportReport(s);
          tell("Import complete. View results in Import.");
        }
        void refresh().catch((e) => tell(String(e)));
      }),
      Events.On("progress", ({ data }) => count(data)),
    ];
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
    follow.current = el.scrollHeight - el.scrollTop - el.clientHeight <= 12;
    setAtBottom(follow.current);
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
    if (!exporting && !busy && restoreExportFocus.current) {
      restoreExportFocus.current = false;
      exportAction.current?.focus();
    }
  }, [exporting, busy]);
  useLayoutEffect(() => {
    const el = timeline.current;
    if (!el || !v) return;
    if (lastActive.current !== v.active || follow.current) {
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
  const prefersDark = useMediaQuery("(prefers-color-scheme: dark)");
  const preference = v?.phase === "open" ? v.theme : "system";
  const mode =
    preference === "system" ? (prefersDark ? "dark" : "light") : preference;
  const theme = useMemo(
    () =>
      createTheme({
        palette: {
          mode,
          primary: { main: mode === "dark" ? "#edeae2" : "#302f2c" },
          background:
            mode === "dark"
              ? { default: "#252522", paper: "#2e2e2b" }
              : { default: "#fbfaf7", paper: "#fffefa" },
        },
        typography: {
          fontFamily: '"DM Sans Variable",system-ui,sans-serif',
          button: { textTransform: "none", fontWeight: 650 },
        },
        shape: { borderRadius: 10 },
        components: {
          MuiButton: { defaultProps: { disableElevation: true } },
          MuiMenuItem: {
            styleOverrides: { root: { gap: 12, fontSize: 14, minWidth: 176 } },
          },
          MuiDialog: { styleOverrides: { paper: { borderRadius: 18 } } },
        },
      }),
    [mode],
  );
  const current = v?.contacts?.find((c) => c.id === v.active);
  useLayoutEffect(() => {
    const el = composerInput.current;
    if (el) {
      el.style.height = "auto";
      el.style.height = `${el.scrollHeight}px`;
    }
  }, [text, current?.id, sidebarOpen]);
  const choose = (id: string) =>
    run(async (saveError) => {
      if (dirty.current && saveError)
        throw new Error(
          "Correct or discard the unsaved edit before switching conversations.",
        );
      await api.Select(id);
      return () => {
        dirty.current = false;
        open("");
        inspect(undefined);
      };
    });
  const edit = (s: string) => {
    if (!v) return;
    type(s);
    dirty.current = true;
    const id = v.active;
    const save: Promise<string | null> = pendingSave.current.then(async () => {
      try {
        await api.Text(id, s);
        if (save === pendingSave.current) setDraftError("");
        return null;
      } catch (e) {
        const error = e instanceof Error ? e.message : String(e);
        if (save === pendingSave.current) setDraftError(error);
        return error;
      }
    });
    pendingSave.current = save;
  };
  const post = () => {
    if (!v) return;
    const save = pendingSave.current;
    const postingEdit = dirty.current;
    void run(async (saveError) => {
      if (postingEdit && saveError !== null) throw saveError;
      await api.Post(v.active, text, v.draft.files ?? []);
      return () => {
        follow.current = true;
        composerInput.current?.focus();
        if (pendingSave.current === save && saveError === null)
          dirty.current = false;
      };
    });
  };
  const close = () => {
    open("");
    inspect(undefined);
    setFailure("");
  };
  const candidate = v?.approvals?.[0];
  const contacts = v?.contacts || [];
  const msgs = v?.messages || [];
  const contactLabel = (c: Contact) =>
    contacts.some((other) => other.id !== c.id && other.name === c.name)
      ? `${c.name} · ${c.id.slice(-8)}`
      : c.name;
  const cannotSend =
    current?.trust === "Blocked" || current?.trust === "Key changed";
  const omitted = v?.draft?.files?.some((f) => !f.blob);
  const outgoing = msgs.filter(
    (m) =>
      m.sender === v?.self.id &&
      !m.missingEnvelope &&
      !m.files?.some((f) => !f.blob),
  );
  const ready = outgoing.filter((m) => !m.exported).length;
  const canPost =
    !busy &&
    !v?.recovery &&
    !cannotSend &&
    !omitted &&
    (!!text.trim() || !!v?.draft?.files?.length);
  const inDialog = !!(
    panel ||
    candidate ||
    contact ||
    preview ||
    saveFile ||
    exporting
  );
  const feedback = (
    <>
      {failure && (
        <Alert severity="error" onClose={() => setFailure("")}>
          {failure}
        </Alert>
      )}
      {busy && (
        <div role="status" className="operation-status">
          <LinearProgress />
          {progress > 0 ? `${size(progress)} processed` : "Working…"}
          {(cancellable || progress > 0) && (
            <Button onClick={() => api.Cancel()}>Cancel operation</Button>
          )}
        </div>
      )}
    </>
  );
  return (
    <ThemeProvider theme={theme}>
      <CssBaseline enableColorScheme />
      <div className="app" data-theme={theme.palette.mode}>
        {!v ? (
          <main className="gate">
            {locking.current ? "Locking vault…" : "Opening vault…"}
          </main>
        ) : v.phase !== "open" ? (
          <Gate key={v.phase} v={v} run={run} busy={busy} />
        ) : (
          <>
            <Sidebar
              recovery={v.recovery}
              self={v.self}
              contacts={contacts}
              active={v.active}
              label={contactLabel}
              choose={choose}
              open={open}
              lock={lock}
              hidden={!sidebarOpen}
              toggle={toggleSidebar}
              toggleRef={sidebarToggleRef}
            />
            <main className="conversation">
              <header>
                {!sidebarOpen && (
                  <SidebarToggle
                    expanded={false}
                    toggle={toggleSidebar}
                    buttonRef={sidebarToggleRef}
                  />
                )}
                <div className="thread-title">
                  <h2 title={current?.name}>
                    {current ? contactLabel(current) : "Workspace"}
                  </h2>
                  {current && (
                    <button
                      className="trust-action"
                      disabled={v.recovery}
                      onClick={() => inspect(current)}
                    >
                      {current.trust === "Verified" ? (
                        <ShieldCheck />
                      ) : (
                        <ShieldQuestionMark />
                      )}
                      {current.trust}
                    </button>
                  )}
                </div>
                {current && (
                  <Button
                    className="export-action"
                    ref={exportAction}
                    variant="text"
                    startIcon={<ArrowUpFromLine size={16} />}
                    disabled={
                      busy || v.recovery || cannotSend || !outgoing.length
                    }
                    onClick={() => {
                      setFailure("");
                      showExport(true);
                    }}
                  >
                    Export messages…
                    {ready > 0 && <span className="ready-count">{ready}</span>}
                  </Button>
                )}
              </header>
              {v.recovery && (
                <Alert
                  severity="warning"
                  action={
                    <Button onClick={() => open("Backup")}>
                      Back up history
                    </Button>
                  }
                >
                  Read-only recovery. The attachment folder is missing. You can
                  read conversations and save a backup without files. To resume
                  editing, lock the vault, reconnect the original folder and
                  unlock again.
                </Alert>
              )}
              {!current && v.recovery ? (
                <div className="empty">
                  <h1>
                    {contacts.length
                      ? "Choose a conversation to read"
                      : "No conversations"}
                  </h1>
                </div>
              ) : !current ? (
                <div className="empty">
                  <h1>
                    {contacts.length
                      ? "Choose a conversation"
                      : "Start a conversation"}
                  </h1>
                  <p>
                    {contacts.length
                      ? "Select a contact in the sidebar to read or write messages."
                      : "Import a contact’s signed identity to exchange encrypted messages."}
                  </p>
                  <div className="empty-actions">
                    <Button
                      variant="contained"
                      onClick={() =>
                        open(contacts.length ? "Contacts" : "Import")
                      }
                    >
                      {contacts.length
                        ? "Choose contact"
                        : "Import an identity"}
                    </Button>
                    <Button onClick={() => open("My identity")}>
                      Share my identity
                    </Button>
                  </div>
                </div>
              ) : (
                <>
                  <div className="timeline" ref={timeline} onScroll={remember}>
                    {msgs.length === 0 && !v.recovery && (
                      <div className="empty">
                        <h2>Message {current.name}</h2>
                        <p>
                          Add messages here, then export them together when
                          you’re ready.
                        </p>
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
                            {!mine && <div className="by">{current.name}</div>}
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
                                  <FileText size={17} aria-hidden="true" />
                                  <b>{f.name}</b>
                                  <small>{size(f.size)}</small>
                                  {v.recovery && f.blob ? (
                                    <small>File unavailable</small>
                                  ) : f.blob ? (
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
                                            run(async () => {
                                              const uri = await api.Preview(
                                                f.blob,
                                              );
                                              return () => image(uri);
                                            })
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
                              <time dateTime={m.created}>
                                {time(m.created)}
                              </time>{" "}
                              ·{" "}
                              {mine && m.files?.some((f) => !f.blob)
                                ? "Attachments omitted from backup"
                                : m.missingEnvelope
                                  ? "Export unavailable"
                                  : mine && !m.exported
                                    ? "Ready to export"
                                    : m.state}
                              {new Date(m.created).getTime() >
                              Date.now() + 300000
                                ? " · Sender time is in the future"
                                : ""}
                            </div>
                          </article>
                        </div>
                      );
                    })}
                  </div>
                  {!atBottom && (
                    <Button
                      className="jump-latest"
                      onClick={() => {
                        if (timeline.current)
                          timeline.current.scrollTop =
                            timeline.current.scrollHeight;
                      }}
                    >
                      Jump to latest
                    </Button>
                  )}
                  <div className="composer">
                    {!!v.draft.files?.length && (
                      <div
                        className="draft-files"
                        aria-label="Attachments in this message"
                      >
                        <strong>
                          {v.draft.files.length}{" "}
                          {v.draft.files.length === 1 ? "file" : "files"} in
                          this message ·{" "}
                          {size(v.draft.files.reduce((n, f) => n + f.size, 0))}
                        </strong>
                        <div>
                          {v.draft.files.map((f, i) => (
                            <Chip
                              key={f.blob || i}
                              label={
                                f.blob
                                  ? f.name
                                  : `${f.name} · Omitted from backup`
                              }
                              title={f.name}
                              disabled={busy || v.recovery}
                              onDelete={() =>
                                run(() => api.Remove(v.active, i, f.blob))
                              }
                            />
                          ))}
                        </div>
                      </div>
                    )}
                    <div className="composer-line">
                      <button
                        className="icon-button attach-action"
                        title="Attach files…"
                        aria-label="Attach files…"
                        disabled={busy || v.recovery}
                        onClick={() =>
                          run(async () => {
                            const report = await api.AttachFiles(v.active);
                            if (report) return () => tell(report);
                          })
                        }
                      >
                        <Plus />
                      </button>
                      <textarea
                        rows={1}
                        ref={composerInput}
                        aria-label="Message"
                        placeholder={
                          v.recovery
                            ? "No saved draft"
                            : `Message ${current.name}…`
                        }
                        value={text}
                        readOnly={busy || v.recovery}
                        onChange={(e) => edit(e.target.value)}
                        onKeyDown={(e) => {
                          if (
                            e.key === "Enter" &&
                            !e.shiftKey &&
                            !e.nativeEvent.isComposing &&
                            e.nativeEvent.keyCode !== 229
                          ) {
                            e.preventDefault();
                            if (canPost) post();
                          }
                        }}
                      />
                      <button
                        className="icon-button post-action"
                        aria-label="Add to chat"
                        title="Add to chat (Enter)"
                        disabled={!canPost}
                        onClick={post}
                      >
                        <ArrowUp />
                      </button>
                    </div>
                    {draftError && (
                      <Alert
                        severity="error"
                        action={
                          <Button
                            disabled={busy}
                            onClick={() =>
                              run(async () => {
                                dirty.current = false;
                                pendingSave.current = Promise.resolve(null);
                                setDraftError("");
                              })
                            }
                          >
                            Discard edit
                          </Button>
                        }
                      >
                        {draftError}. Edit the text to retry.
                      </Alert>
                    )}
                    {cannotSend && (
                      <p className="composer-note">
                        Sending is unavailable while this contact is{" "}
                        {current.trust.toLowerCase()}.
                      </p>
                    )}
                    {omitted && !v.recovery && (
                      <p className="composer-note">
                        Remove the omitted files, then attach originals if
                        needed.
                      </p>
                    )}
                  </div>
                  <div className="composer-hint">
                    {v.recovery ? (
                      "Saved draft · Read only"
                    ) : (
                      <>
                        Enter to add <span>·</span> Shift + Enter for a new line
                      </>
                    )}
                  </div>
                </>
              )}
            </main>
            {exporting && current && (
              <MessageExport
                key={current.id}
                contact={current.id}
                name={current.name}
                messages={outgoing}
                busy={busy}
                close={() => {
                  restoreExportFocus.current = true;
                  showExport(false);
                  setFailure("");
                }}
                run={run}
                feedback={feedback}
                tell={tell}
              />
            )}
            <Dialog
              open={!!panel}
              onClose={busy ? undefined : close}
              fullWidth
              maxWidth={panel === "Backup" ? "md" : "sm"}
              aria-labelledby="panel-title"
            >
              <DialogTitle id="panel-title">{panel}</DialogTitle>
              <DialogContent>
                {panel && !contact && !candidate && feedback}
                {panel === "My identity" ? (
                  <IdentityPanel self={v.self} />
                ) : panel === "Import" ? (
                  <ImportPanel
                    run={run}
                    busy={busy}
                    report={importReport}
                    clearError={() => setFailure("")}
                    imported={(result) => {
                      tell(result);
                      close();
                    }}
                  />
                ) : panel === "Contacts" ? (
                  <>
                    <Button onClick={() => open("Import")}>
                      Import contact
                    </Button>
                    {contacts.map((c) => (
                      <div className="row contact" key={c.id}>
                        <b>{contactLabel(c)}</b>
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
                  <Backup
                    v={v}
                    draftError={draftError}
                    run={run}
                    busy={busy}
                    contactLabel={contactLabel}
                  />
                ) : null}
              </DialogContent>
              <DialogActions>
                <Button disabled={busy} onClick={close}>
                  Close
                </Button>
              </DialogActions>
            </Dialog>
            <Dialog open={!!contact} onClose={() => inspect(undefined)}>
              <DialogTitle>{contact?.name}</DialogTitle>
              {contact && (
                <DialogContent>
                  {!candidate && feedback}
                  {contact.trust === "Key changed" && (
                    <Alert severity="warning">
                      A different key was presented. These are the previously
                      accepted fingerprints. Mark verified only after confirming
                      these retained keys with the contact.
                    </Alert>
                  )}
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
                          return () => inspect(undefined);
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
            <Dialog open={!!candidate} key={candidate?.token || "none"}>
              <DialogTitle
                tabIndex={-1}
                ref={(el: HTMLHeadingElement | null) => {
                  if (
                    el &&
                    candidate &&
                    !el.parentElement?.contains(document.activeElement)
                  )
                    el.focus();
                }}
              >
                Review incoming identity
              </DialogTitle>
              {candidate && (
                <DialogContent>
                  {feedback}
                  <h2>{candidate.candidate.name}</h2>
                  <p>
                    The signature is valid. Confirm the fingerprints
                    independently to establish who owns these keys.
                  </p>
                  <Fingerprints c={candidate.candidate} />
                  <Button
                    disabled={busy}
                    onClick={() =>
                      run(() => api.Decide(candidate.token, false))
                    }
                  >
                    Decline
                  </Button>
                  <Button
                    disabled={busy}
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
        {!inDialog && (busy || failure) && (
          <div className="working">{feedback}</div>
        )}
        <Snackbar
          anchorOrigin={{ vertical: "top", horizontal: "right" }}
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
