async function desktopSmoke(identity) {
  const api = window.go.main.Desktop;
  const refresh = () => window.runtime.EventsEmit("imports", "");
  const has = (text) => document.body.innerText.includes(text);
  const button = (text) => [...document.querySelectorAll("button")].find((b) => b.textContent === text);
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

  async function exportWith(label) {
    const action = button(label);
    action.click();
    await until(() => action.disabled, `${label} to start`);
    await until(() => !action.disabled, `${label} to finish`);
  }

  try {
    await until(() => has("Create your vault"), "onboarding");
    await api.Open("Synthetic smoke identity", "smoke password", "smoke password", true);
    refresh();
    await until(() => has("Start a conversation"), "open vault");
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
    button("Attach files…").click();
    await until(() => has("2 files in this message") && has("first.pqmsg") && has("second.pqmsg"), "two files in one draft");

    // Observe the export boundary without opening a file dialog or writing to the user's clipboard.
    const exports = [];
    api.Export = async () => { exports.push((await api.State()).draft.text); };
    const oversized = "x".repeat(1024 * 1024 + 1);
    edit(oversized);
    // Click immediately, then try the other export path after the save has settled.
    for (const label of ["Encrypt & export", "Copy armored"]) {
      await exportWith(label);
      if (exports.length) throw Error(`${label} exported a stale draft after the save failed`);
      if (!has("message text exceeds 1 MiB")) throw Error("Missing draft save error");
      if (editor().value !== oversized) throw Error(`${label} discarded the rejected edit`);
    }
    edit("corrected draft");
    await exportWith("Encrypt & export");
    if (exports.length !== 1 || exports[0] !== "corrected draft") throw Error("Correction did not reach export");
    window.runtime.EventsEmit("smoke-result", "ok");
  } catch (err) {
    window.runtime.EventsEmit("smoke-result", String(err));
  }
}
