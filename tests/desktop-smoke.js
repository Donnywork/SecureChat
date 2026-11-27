async function desktopSmoke(identity) {
  const api = window.go.main.Desktop;
  const refresh = () => window.runtime.EventsEmit("imports", "");
  const has = (text) => document.body.innerText.includes(text);
  const button = (name) => [...document.querySelectorAll('button, [role="menuitem"]')].find(b => (b.getAttribute("aria-label") || b.textContent) === name);
  const editor = () => document.querySelector('textarea[aria-label="Message"]');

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

  function edit(value) {
    const input = editor();
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  }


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
    button("Close").click();
    await api.Lock();
    await until(() => has("Welcome back"), "locked vault");
    await api.Open("", "smoke password", "", false);
    refresh();
    await until(() => has("Start a conversation"), "reopened vault");

    await api.Paste(identity);
    const [approval] = (await api.State()).approvals;
    await api.Decide(approval.token, true);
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
    await api.Lock();
    await until(() => has("Welcome back"), "lock with queued messages");
    await api.Open("", "smoke password", "", false);
    await api.Select(approval.candidate.id);
    refresh();
    await until(() => document.querySelectorAll("article").length === 3, "persisted messages");
    edit("unfinished draft");
    document.querySelector("button.export-action").click();
    await until(() => document.querySelectorAll(".export-list input:checked").length === 3, "three preselected messages");
    document.querySelectorAll(".export-list input")[2].click();
    button("Save file…").click();
    await until(() => has("Export cancelled") && !button("Save file…").disabled, "cancelled batch save");
    if ((await api.State()).messages.some(m => m.exported)) throw Error("Cancellation marked a message exported");
    button("Save file…").click();
    await until(() => has("Saved 2 messages") && !document.querySelector(".export-list"), "one published batch");
    await until(() => document.activeElement === document.querySelector("button.export-action"), "keyboard focus after saving");
    const state = await api.State();
    if (state.messages.filter(m => m.exported).length !== 2 || state.messages[2].exported || state.draft.text !== "unfinished draft") throw Error("Export changed unselected messages or draft");
    window.runtime.EventsEmit("smoke-result", "ok");
  } catch (err) {
    window.runtime.EventsEmit("smoke-result", String(err));
  }
}
