async function desktopSmoke(identity) {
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

  const edit = (value) => fill(editor(), value);

  try {
    await until(() => has("Create your vault"), "onboarding");
    await api.Open("Synthetic smoke identity", "smoke password", "smoke password", true);
    refresh();
    await until(() => has("Start a conversation"), "open vault");
    button("Profile menu").click();
    await until(() => button("My identity"), "profile menu");
    button("My identity").click();
    await until(() => button("Browse…"), "identity folder picker");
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

    button("Profile menu").click();
    await until(() => button("Backup"), "backup menu");
    button("Backup").click();
    await until(() => has("Save location") && button("Choose location…"), "backup location before review");
    button("Choose location…").click();
    await until(() => button("Choose location…")?.matches(":disabled"), "backup location dialog in progress");
    await until(() => button("Choose location…")?.matches(":enabled"), "cancelled backup location");
    button("Choose location…").click();
    await until(() => button("Change location…")?.matches(":enabled") && has("smoke.pqbackup"), "chosen backup location");
    button("Review selection").click();
    await until(() => !document.querySelector(".operation-status") && (button("Save encrypted backup") || document.querySelector(".MuiAlert-standardError")), "finished backup review");
    if (!button("Save encrypted backup")?.disabled) throw Error(`Backup review did not require a password: ${document.querySelector(".MuiAlert-standardError")?.innerText || "no error shown"}`);
    await api.Text(approval.candidate.id, "edited after review");
    refresh();
    await until(() => has("Vault contents changed") && !button("Save encrypted backup"), "stale backup review");
    if (!has("smoke.pqbackup")) throw Error("Backup review discarded the chosen destination");
    button("Review selection").click();
    await until(() => button("Save encrypted backup") && !document.querySelector(".operation-status"), "updated backup review");
    fill(document.querySelector('.backup-review input[type="password"]'), "smoke password");
    await until(() => button("Save encrypted backup")?.matches(":enabled"), "enabled backup save");
    button("Save encrypted backup").click();
    await until(() => has("Backup saved to") && has("smoke.pqbackup"), "saved backup path");
    Events.Emit("smoke-result", "ok");
  } catch (err) {
    Events.Emit("smoke-result", String(err));
  }
}
