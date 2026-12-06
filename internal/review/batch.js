const sessionInput = document.querySelector("#session-file");
const maxSessionBytes = 40 * 1024 * 1024;

document.querySelector("#save-session").addEventListener("click", () => {
  const session = {
    version: 1,
    report: document.body.dataset.report,
    current,
    pages: pages.map(page => ({
      text: editorFor(page).value,
      reviewed: reviewedFor(page).checked,
    })),
    fields: saveFieldSession(),
  };
  const json = JSON.stringify(session);
  if (new Blob([json]).size > maxSessionBytes) {
    status.textContent = "This session is too large to save. Export the corrected text instead.";
    return;
  }
  saveFile("clip-review-session.json", json, "application/json");
  dirty = false;
});

document.querySelector("#load-session").addEventListener("click", () => sessionInput.click());
sessionInput.addEventListener("change", async () => {
  const file = sessionInput.files[0];
  sessionInput.value = "";
  if (!file) return;
  try {
    if (file.size > maxSessionBytes) throw new Error("Session file is too large.");
    const session = JSON.parse(await file.text());
    if (session.version !== 1 || session.report !== document.body.dataset.report ||
        !Array.isArray(session.pages) || session.pages.length !== pages.length ||
        !session.pages.every(page => page && typeof page.text === "string" && typeof page.reviewed === "boolean") ||
        !Number.isInteger(session.current) || session.current < 0 || session.current >= pages.length) {
      throw new Error("Choose a saved session for this exact report.");
    }
    if (dirty && !window.confirm("Replace the unsaved edits in this tab?")) return;
    restoreFieldSession(session.fields);
    pages.forEach((page, index) => {
      editorFor(page).value = session.pages[index].text;
      reviewedFor(page).checked = session.pages[index].reviewed;
    });
    showPage(session.current);
    dirty = false;
    status.textContent = "Session restored.";
  } catch (error) {
    status.textContent = error instanceof Error ? error.message : "Could not restore this session.";
  }
});

document.querySelector("#document-archive")?.addEventListener("click", () => {
  const documents = new Map();
  for (const page of pages) {
    const source = page.dataset.source;
    const name = String(documents.size + 1);
    if (!documents.has(source)) documents.set(source, {name, text: []});
    documents.get(source).text.push(editorFor(page).value);
  }
  const files = new Map();
  for (const [source, doc] of documents) {
    const safe = source.replace(/[^\p{L}\p{N}._ -]/gu, "_");
    files.set(doc.name + "-" + safe + ".txt", doc.text.join("\n\n"));
  }
  saveFile("clip-reviewed-documents.zip", zipText(files), "application/zip");
});
