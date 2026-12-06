"use strict";

const pages = [...document.querySelectorAll("[data-page]")];
const isBatch = document.body.dataset.batch === "true";
const editorFor = page => page.querySelector("textarea");
const reviewedFor = page => page.querySelector(".reviewed-check");
const flagged = () => pages.filter(page => (page.dataset.flagged === "true" || page.dataset.templateFlagged === "true") && !reviewedFor(page).checked);
const selector = document.querySelector("#page-select");
const previous = document.querySelector("#previous");
const next = document.querySelector("#next");
const nextFlagged = document.querySelector("#flagged");
const status = document.querySelector("#export-status");
let current = 0;
let dirty = false;

function showPage(index) {
  current = index;
  pages.forEach((page, position) => { page.hidden = position !== index; });
  selector.selectedIndex = index;
  pages.forEach((page, position) => {
    let state = "";
    if (reviewedFor(page).checked) state = " · Reviewed";
    else if (page.dataset.flagged === "true" || page.dataset.templateFlagged === "true") state = " · Needs review";
    selector.options[position].textContent = page.dataset.source + " · " + page.dataset.page + state;
  });
  previous.disabled = index === 0;
  next.disabled = index === pages.length - 1;
  const pending = flagged();
  nextFlagged.disabled = pending.length === 0 || (pending.length === 1 && pending[0] === pages[index]);
}

function csvCell(value) {
  // Neutralize spreadsheet formulas in user-edited and OCR-derived cells.
  const safe = /^[\s\u0000-\u001f\ufeff]*[=+@-]/u.test(value) ? "'" + value : value;
  return '"' + safe.replaceAll('"', '""') + '"';
}

function exportCSV() {
  const records = [];
  let width = 1;
  for (const page of pages) {
    const lines = page.querySelector("textarea").value.split(/\r?\n/);
    lines.forEach((line, index) => {
      if (!line.trim()) return;
      const cells = line.replace(/^ +| +$/g, "").split(/\t| {2,}/).map(cell => cell.trim());
      width = Math.max(width, cells.length);
      const source = isBatch ? [page.dataset.source] : [];
      records.push([...source, page.dataset.page, String(index + 1), ...cells]);
    });
  }
  const columns = [...(isBatch ? ["source"] : []), "page", "row", ...Array.from({length: width}, (_, index) => "column_" + (index + 1))];
  const rows = records.map(row => Array.from({length: columns.length}, (_, index) => csvCell(row[index] ?? "")).join(","));
  return [columns.join(","), ...rows].join("\r\n") + "\r\n";
}

function exportMarkdown() {
  return pages.map(page => {
    const text = page.querySelector("textarea").value;
    const longest = (text.match(/`+/g) || []).reduce((max, chunk) => Math.max(max, chunk.length), 2);
    const fence = "`".repeat(longest + 1);
    return "## Page " + page.dataset.page + "\n\n" + fence + "text\n" + text + "\n" + fence;
  }).join("\n\n") + "\n";
}

function download(format) {
  let text;
  if (format === "csv") {
    text = exportCSV();
  } else if (format === "md") {
    text = exportMarkdown();
  } else {
    text = pages.map(page => page.querySelector("textarea").value).join("\n\n");
  }
  const mime = {csv: "text/csv", md: "text/markdown", txt: "text/plain"};
  saveFile("clip-reviewed." + format, text, mime[format] + ";charset=utf-8");
}

function saveFile(filename, content, mime) {
  const url = URL.createObjectURL(new Blob([content], {type: mime}));
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10000);
  status.textContent = "Downloaded " + filename;
}

selector.addEventListener("change", () => showPage(selector.selectedIndex));
previous.addEventListener("click", () => showPage(current - 1));
next.addEventListener("click", () => showPage(current + 1));
nextFlagged.addEventListener("click", () => {
  const pending = flagged();
  const nextPage = pending.find(page => pages.indexOf(page) > current) ?? pending[0];
  if (nextPage) showPage(pages.indexOf(nextPage));
});

for (const page of pages) {
  const editor = editorFor(page);
  reviewedFor(page).addEventListener("change", () => {
    dirty = true;
    showPage(current);
  });
  const zoom = page.querySelector(".scan-zoom");
  if (zoom) {
    zoom.addEventListener("click", () => {
      const enlarged = page.querySelector(".scans").classList.toggle("zoomed");
      zoom.setAttribute("aria-pressed", String(enlarged));
    });
  }
  editor.addEventListener("input", () => { dirty = true; });
  page.querySelector(".column-break").addEventListener("click", () => {
    editor.setRangeText("\t", editor.selectionStart, editor.selectionEnd, "end");
    editor.focus();
    dirty = true;
  });
}
for (const button of document.querySelectorAll("[data-export]")) {
  button.addEventListener("click", () => download(button.dataset.export));
}
window.addEventListener("beforeunload", event => {
  if (!dirty) return;
  event.preventDefault();
  event.returnValue = "";
});

showPage(Math.max(0, pages.indexOf(flagged()[0])));
