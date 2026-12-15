async function desktopWindowSmoke(action) {
  const { Call, Events } = await import("/wails/runtime.js");
  const button = name => [...document.querySelectorAll("button")].find(b => b.textContent === name);
  async function waitFor(check, label) {
    for (let i = 0; i < 200; i++) {
      if (check()) return;
      await new Promise(resolve => setTimeout(resolve, 50));
    }
    throw Error("Timed out waiting for " + label);
  }
  function password(value) {
    const input = document.querySelector('input[type="password"]');
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set.call(input, value);
    input.dispatchEvent(new Event("input", {bubbles: true}));
  }
  try {
    if (action === "restore") {
      await waitFor(() => button("Select backup and review"), "restore form");
      password("smoke password");
      button("Select backup and review").click();
      await waitFor(() => button("Restore into a new vault"), "backup review");
      if (!document.body.innerText.includes("3 messages")) throw Error("Incorrect restore summary");
      button("Restore into a new vault").click();
    }
    await waitFor(() => button("Unlock vault"), "selected vault");
    password("smoke password");
    button("Unlock vault").click();
    await waitFor(() => document.querySelector("aside"), "unlocked vault");
    const state = await Call.ByName("main.Desktop.State");
    const expected = action === "restore" ? "Synthetic smoke identity" : "Smoke peer";
    if (state.self.name !== expected) throw Error("Unlocked the wrong identity");
    if (action === "restore") {
      await Call.ByName("main.Desktop.Select", state.contacts[0].id);
      const restored = await Call.ByName("main.Desktop.State");
      const files = restored.messages[0].files;
      if (!restored.messages[2].missingEnvelope || restored.messages[2].text !== "keep for later" || restored.messages[1].missingEnvelope) throw Error("Restore lost text or marked the wrong message unavailable");
      await Events.Emit("imports", "");
      await waitFor(() => document.body.innerText.includes("Export unavailable"), "missing export status");
      document.querySelector("button.export-action").click();
      await waitFor(() => document.querySelectorAll(".export-list input").length === 1, "only intact exports offered");
      if (restored.draft.text !== "edited after review" || files[0].blob || !files[1].blob || restored.draft.files[0].name !== "diagram.png") throw Error("Restored files differ from review");
    }
    Events.Emit("smoke-window-result", "ok");
  } catch (err) {
    Events.Emit("smoke-window-result", String(err));
  }
}
