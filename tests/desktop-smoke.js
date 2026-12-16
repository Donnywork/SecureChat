async function desktopSmoke(identity, canChangeAppearance) {
  const { Call, Events, getTransport, setTransport } = await import("/wails/runtime.js");
  const api = new Proxy({}, {
    get: (_, method) => (...args) => Call.ByName(`main.Desktop.${method}`, ...args),
  });
  const refresh = () => Events.Emit("imports", "");
  const has = (text) => document.body.innerText.includes(text);
  const button = (name, root = document) => [...root.querySelectorAll('button, [role="menuitem"]')].find(b => (b.getAttribute("aria-label") || b.textContent) === name);
  const editor = () => document.querySelector('textarea[aria-label="Message"]');
  const exportChecks = () => [...document.querySelectorAll(".export-list input")];

  function until(check, description) {
    if (check()) return Promise.resolve();
    return new Promise((resolve, reject) => {
      const observer = new MutationObserver(() => {
        if (check()) {
          observer.disconnect();
          clearTimeout(timer);
          resolve();
        }
      });
      const timer = setTimeout(() => {
        observer.disconnect();
        reject(Error(`Timed out waiting for ${description}`));
      }, 5000);
      observer.observe(document.body, { childList: true, subtree: true, attributes: true, characterData: true });
    });
  }

  function fill(input, value) {
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(input), "value").set.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  }

  async function selectOption(control, label) {
    control.dispatchEvent(new KeyboardEvent("keydown", {key: "ArrowDown", bubbles: true}));
    const option = () => [...document.querySelectorAll('[role="listbox"] [role="option"]')].find(el => el.textContent === label);
    await until(option, "themed option " + label);
    option().click();
    await until(() => control.textContent.includes(label) && control.getAttribute("aria-expanded") === "false", "selected " + label);
  }

  function nextWindow(action) {
    return new Promise((resolve, reject) => {
      const off = Events.On("smoke-window", ({data}) => {
        off();
        if (data === action + " ok") resolve(); else reject(Error(data));
      });
    });
  }

  const edit = (value) => fill(editor(), value);

  try {
    await until(() => has("Create your vault"), "onboarding");
    await api.Open("Synthetic smoke identity", "smoke password", "smoke password", true);
    refresh();
    await until(() => has("Start a conversation"), "open vault");
    button("Profile menu").click();
    await until(() => button("My identity"), "profile menu");
    button("Settings").click();
    await until(() => document.querySelector('[role="combobox"]')?.textContent === "Follow system", "default system appearance");
    const system = matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    const opposite = system === "dark" ? "Light" : "Dark";
    const mode = () => document.querySelector(".app").dataset.theme;
    if (mode() !== system) throw Error("Unlocked appearance differs from the system");
    const appearance = document.querySelector('[role="combobox"]');
    if (canChangeAppearance) {
      Events.Emit("smoke-appearance", opposite.toLowerCase());
      await until(() => mode() === opposite.toLowerCase(), "live system appearance change while unlocked");
      Events.Emit("smoke-appearance", system);
      await until(() => mode() === system, "original system appearance");
    }
    await selectOption(appearance, opposite);
    await until(() => mode() === opposite.toLowerCase() && !document.querySelector(".operation-status"), "explicit appearance");
    await selectOption(appearance, "Follow system");
    await until(() => mode() === system && !document.querySelector(".operation-status"), "following system again");
    button("Close", appearance.closest('[role="dialog"]')).click();
    button("Profile menu").click();
    await until(() => button("My identity"), "profile menu after settings");
    button("My identity").click();
    await until(() => button("Browse…"), "identity folder picker");
    await selectOption(document.querySelector('[role="combobox"][aria-label="Save location"]'), "Downloads (home folder)");
    button("Browse…").click();
    await until(() => has("No folder selected"), "cancelled folder choice");
    button("Browse…").click();
    await until(() => document.querySelector(".chosen-folder")?.textContent.endsWith("chosen folder"), "chosen identity folder");
    button("Save identity file").click();
    await until(() => document.querySelector(".identity-result code")?.textContent.endsWith(".pqidentity"), "saved identity file path");
    document.querySelector("details summary").click();
    await until(() => has("Signing fingerprint") && has("Encryption fingerprint"), "both public fingerprints");
    button("Close", document.querySelector(".identity-panel").closest('[role="dialog"]')).click();
    await api.Lock();
    await until(() => has("Welcome back"), "locked vault");
    await api.Open("", "smoke password", "", false);
    refresh();
    await until(() => has("Start a conversation"), "reopened vault");

    button("Import").click();
    await until(() => button("Paste text"), "paste tab");
    button("Paste text").click();
    await until(() => document.querySelector("#import-pasted-text")?.getClientRects().length, "paste input");
    const paste = document.querySelector("#import-pasted-text");
    const box = paste.getBoundingClientRect();
    if (document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2) !== paste) throw Error("The paste input is covered");
    document.querySelector('label[for="import-pasted-text"]').click();
    if (document.activeElement !== paste || !button("Import text").disabled) throw Error("The paste input did not take focus or allowed an empty import");
    fill(paste, "partial text");
    button("Import text").click();
    await until(() => has("including the BEGIN and END lines") && !button("Import text").disabled, "paste validation");
    if (paste.value !== "partial text") throw Error("A failed import cleared the paste input");
    paste.focus();
    fill(paste, identity);
    if (document.activeElement !== paste) throw Error("Pasting caused the input to lose focus");
    button("Import text").click();
    await until(() => button("Accept identity") && !button("Accept identity").disabled, "pasted identity review");
    const [approval] = (await api.State()).approvals;
    button("Accept identity").click();
    await until(() => button("Smoke peer"), "accepted identity");
    await api.Select(approval.candidate.id);
    await api.Text(approval.candidate.id, "saved short draft");
    refresh();
    await until(() => editor()?.value === "saved short draft", "saved draft");
    // Click while the import notification is being delivered, before React
    // has rendered the new attachment. The original draft must survive.
    const offDrop = Events.On("imports", ({data}) => {
      if (!String(data).includes("diagram.png")) return;
      offDrop();
      if (!has("diagram.png")) button("Add to chat").click();
    });
    Events.Emit("smoke-drop");
    await until(() => has("draft changed") && has("diagram.png") && !document.querySelector(".operation-status"), "stale composer rejection");
    const afterDrop = await api.State();
    if (afterDrop.messages.length || afterDrop.draft.text !== "saved short draft" || afterDrop.draft.files.length !== 1) throw Error("Stale post changed the timeline or draft");
    await api.Remove(approval.candidate.id, 0, afterDrop.draft.files[0].blob);
    refresh();
    await until(() => !document.querySelector(".composer .MuiChip-root"), "removed test drop");
    const expandedWidth = document.querySelector("main.conversation").clientWidth;
    button("Collapse sidebar").click();
    await until(() => button("Expand sidebar") && !document.querySelector("aside").getClientRects().length, "collapsed sidebar");
    if (document.querySelector("main.conversation").clientWidth <= expandedWidth || editor().value !== "saved short draft") throw Error("Collapsing lost the draft or failed to free space");
    button("Expand sidebar").click();
    await until(() => button("Collapse sidebar") && document.querySelector("aside").getClientRects().length, "restored sidebar");
    button("Attach files…").click();
    await until(() => has("2 files in this message") && has("first.pqmsg") && has("second.pqmsg"), "two files in one draft");

    const oversized = "x".repeat(1024 * 1024 + 1);
    edit(oversized);
    button("Add to chat").click();
    await until(() => has("message text exceeds 1 MiB") && !button("Add to chat").disabled, "rejected edit");
    if (editor().value !== oversized || (await api.State()).messages.length) throw Error("Posted or discarded an unsaved edit");
    button("Profile menu").click();
    await until(() => button("Backup"), "backup after rejected edit");
    button("Backup").click();
    await until(() => has("current draft has an unsaved edit") && document.querySelector(".backup-total output")?.textContent.includes("bytes"), "draft error in backup dialog");
    if (!button("Review selection").disabled) throw Error("Offered a backup of stale text");
    document.querySelector(".backup-extra input").click();
    await until(() => button("Review selection")?.matches(":enabled"), "allow backup without drafts");
    button("Review selection").click();
    await until(() => has("0 drafts") && button("Edit selection")?.matches(":enabled"), "excluded failed draft");
    button("Close", document.querySelector(".backup-panel").closest('[role="dialog"]')).click();
    await until(() => !document.querySelector(".backup-panel"), "closed backup with unsaved edit");
    if (editor().value !== oversized) throw Error("Backup discarded an unsaved edit");
    for (const text of ["first message", "second message", "keep for later"]) {
      edit(text);
      editor().dispatchEvent(new KeyboardEvent("keydown", {key:"Enter", bubbles:true}));
      await until(() => editor()?.value === "" && [...document.querySelectorAll("article")].some(a => a.textContent.includes(text)), "posted separate message");
    }
    button("Attach files…").click();
    await until(() => document.querySelector(".operation-status"), "pending file picker");
    button("Profile menu").click();
    await until(() => button("Lock vault"), "lock action during pending operation");
    button("Lock vault").click();
    await until(() => has("Welcome back"), "manual lock during pending operation");
    if (editor() || has("first message") || (await api.State()).phase !== "locked") throw Error("Lock left the vault open");
    Events.Emit("smoke-release-picker");
    await until(() => !document.querySelector(".operation-status"), "pending action returned");
    await api.Open("", "smoke password", "", false);
    await api.Select(approval.candidate.id);
    refresh();
    await until(() => document.querySelectorAll("article").length === 3, "persisted messages");

    // Also deliver a successful response from the old session after lock.
    // A cancelled native picker alone exercises only the error path.
    const original = getTransport();
    let finishAttach;
    const started = new Promise((resolve, reject) => {
      setTransport({ call: (_, __, ___, args) => {
        setTransport(original);
        if (args?.methodName !== "main.Desktop.AttachFiles") {
          reject(Error("Unexpected call during delayed attachment check"));
          return Promise.resolve();
        }
        return new Promise(finish => { finishAttach = finish; resolve(); });
      }});
    });
    button("Attach files…").click();
    await started;
    await api.Lock();
    await until(() => has("Welcome back"), "locked before successful reply");
    finishAttach("Attached 0 of 1 · private-file.jpg: unavailable");
    await api.Open("", "smoke password", "", false);
    await api.Select(approval.candidate.id);
    refresh();
    await until(() => document.querySelectorAll("article").length === 3, "reopened after delayed reply");
    if (has("private-file.jpg")) throw Error("A previous session displayed a private filename");
    edit("unfinished draft");
    document.querySelector("button.export-action").click();
    await until(() => exportChecks().filter(c => c.checked).length === 3, "three preselected messages");
    button("Clear selection").click();
    await until(() => exportChecks().every(c => !c.checked) && button("Save messages…").disabled, "cleared selection");
    button("Select unexported").click();
    await until(() => exportChecks().every(c => c.checked), "selected all unexported messages");
    exportChecks()[2].click();
    button("Save 2 messages…").click();
    await until(() => has("Export cancelled") && !button("Save 2 messages…").disabled, "cancelled batch save");
    if ((await api.State()).messages.some(m => m.exported)) throw Error("Cancellation marked a message exported");
    button("Save 2 messages…").click();
    await until(() => has("Saved 2 messages") && !document.querySelector(".export-list"), "one published batch");
    await until(() => document.activeElement === document.querySelector("button.export-action"), "keyboard focus after saving");
    const state = await api.State();
    if (state.messages.filter(m => m.exported).length !== 2 || state.messages[2].exported || state.draft.text !== "unfinished draft") throw Error("Export changed unselected messages or draft");

    document.querySelector("button.export-action").click();
    await until(() => button("Save 1 message…"), "one new message preselected");
    if (button("Copy armored")) throw Error("The clipboard export is still available");
    button("Select all").click();
    await until(() => exportChecks().every(c => c.checked) && button("Save 3 messages…"), "selected previously exported messages");
    button("Select unexported").click();
    await until(() => exportChecks().map(c => c.checked).join(",") === "false,false,true", "restored unexported selection");
    button("Close", document.querySelector(".export-list").closest('[role="dialog"]')).click();
    await until(() => !document.querySelector(".export-list"), "closed export dialog");

    button("Attach files…").click();
    await until(() => has("diagram.png") && !document.querySelector(".operation-status"), "draft image for backup");
    if (!has("Export unavailable") || has("Ready to export")) throw Error("Missing export still looks available before backup");
    button("Profile menu").click();
    await until(() => button("Backup"), "backup menu");
    button("Backup").click();
    await until(() => has("Save location") && button("Choose location…"), "backup location before review");
    const total = () => document.querySelector(".backup-total output").textContent;
    const fileRows = () => [...document.querySelectorAll(".backup-file")];
    const ready = () => button("Review selection")?.matches(":enabled");
    await until(() => ready() && fileRows().length === 3 && total().includes("bytes"), "backup picker and archive bytes");
    const fullSize = total();
    const peerRow = document.querySelector(".backup-group .backup-row");
    if (!peerRow.innerText.includes("Smoke peer") || !peerRow.querySelector("small").title.includes("bytes")) throw Error("Missing per-conversation estimate");
    peerRow.querySelector("input").click();
    await until(() => ready() && total() !== fullSize && !fileRows().length, "deselected conversation");
    peerRow.querySelector("input").click();
    await until(() => ready() && total() === fullSize && fileRows()[0]?.innerText.includes("diagram.png"), "largest attachment first");
    await selectOption(document.querySelector('.backup-file-tools [role="combobox"]'), "Smallest first");
    if (!fileRows()[0].innerText.includes("first.pqmsg")) throw Error("Incorrect attachment order");
    button("Preview diagram.png").click();
    await until(() => document.querySelector(".backup-preview img"), "draft thumbnail");
    const thumbnail = document.querySelector(".backup-preview img");
    await thumbnail.decode();
    if (!thumbnail.naturalWidth || thumbnail.naturalWidth > 240) throw Error("Unexpected thumbnail dimensions");
    fileRows()[0].querySelector("input").click();
    await until(() => ready() && total() !== fullSize && has("2 attachments"), "partial selection estimate");
    button("Choose location…").click();
    await until(() => button("Choose location…")?.matches(":disabled"), "backup location dialog in progress");
    await until(() => button("Choose location…")?.matches(":enabled"), "cancelled backup location");
    button("Choose location…").click();
    await until(() => button("Change location…")?.matches(":enabled") && has("smoke.pqbackup"), "chosen backup location");
    button("Review selection").click();
    await until(() => !document.querySelector(".operation-status") && (button("Save encrypted backup") || document.querySelector(".MuiAlert-standardError")), "finished backup review");
    if (!button("Save encrypted backup")?.disabled) throw Error(`Backup review did not require a password: ${document.querySelector(".MuiAlert-standardError")?.innerText || "no error shown"}`);
    const previousConsent = document.querySelector(".backup-review input[type=checkbox]");
    if (!previousConsent || previousConsent.checked) throw Error("Expected an explicit decision on the missing export file");
    previousConsent.click();
    await api.Text(approval.candidate.id, "edited after review");
    refresh();
    await until(() => has("Vault contents changed") && ready() && !button("Save encrypted backup"), "stale backup review");
    if (!has("smoke.pqbackup")) throw Error("Backup review discarded the chosen destination");
    button("Review selection").click();
    await until(() => button("Save encrypted backup") && !document.querySelector(".operation-status"), "updated backup review");
    const detail = document.querySelector(".backup-review-peer");
    detail.querySelector("summary").click();
    if (detail.innerText.includes("first.pqmsg") || !detail.innerText.includes("second.pqmsg") || !detail.innerText.includes("diagram.png")) throw Error("Review differs from selection");
    fill(document.querySelector('.backup-review input[type="password"]'), "smoke password");
    const consent = document.querySelector(".backup-review input[type=checkbox]");
    if (!consent || consent.checked || !has("missing or damaged encrypted export") || !button("Save encrypted backup").disabled) throw Error("Unavailable export file did not require consent");
    consent.click();
    await until(() => button("Save encrypted backup")?.matches(":enabled"), "enabled backup save");
    button("Save encrypted backup").click();
    await until(() => has("Backup saved to") && has("smoke.pqbackup"), "saved backup path");
    await until(() => button("Restore a backup")?.matches(":enabled"), "restore action after saving");
    button("Restore a backup").click();
    const newName = () => document.querySelector('input[name="restore-profile"]');
    await until(newName, "restore profile field");
    fill(newName(), "smoke-recovered");
    await until(() => button("Continue to restore")?.matches(":enabled"), "restore launcher");
    const restored = nextWindow("restore");
    button("Continue to restore").click();
    await restored;
    await api.Lock();
    await until(() => button("Restore a backup") && button("Open another vault…"), "vault actions on lock screen");
    const opened = nextWindow("open");
    button("Open another vault…").click();
    await opened;
    if ((await api.State()).phase !== "locked") throw Error("Opening another vault unlocked the original");
    const offline = new Promise(resolve => Events.On("smoke-offline", resolve));
    Events.Emit("smoke-disconnect");
    await offline;
    await api.Open("", "smoke password", "", false);
    await api.Select(approval.candidate.id);
    refresh();
    await until(() => has("Read-only recovery") && has("first message") && button("Back up history"), "recovery history");
    if (!editor()?.readOnly || !button("Add to chat").disabled || !button("Attach files…").disabled || !has("File unavailable")) throw Error("Recovery exposed editing or unavailable attachments");
    Events.Emit("smoke-drop");
    await until(() => has("Files cannot be imported during read-only recovery"), "rejected recovery drop");
    button("Back up history").click();
    await until(() => has("Recovery backup") && button("Review selection")?.matches(":enabled"), "recovery backup");
    button("Review selection").click();
    await until(() => has("Keep the messages without their export files") && has("0 attachments"), "recovery omissions");
    Events.Emit("smoke-result", "ok");
  } catch (err) {
    Events.Emit("smoke-result", String(err));
  }
}
