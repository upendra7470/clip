const templateFields = document.querySelector("#template-fields");
const templateName = document.querySelector("#template-name");
const templateMarker = document.querySelector("#template-marker");
const templateInput = document.querySelector("#template-file");
const exportFields = document.querySelector("#export-fields");
let appliedTemplate = null;
let results = [];

const element = (tag, text = "") => {
  const node = document.createElement(tag);
  node.textContent = text;
  return node;
};

function fieldInput(label, value, options = {}) {
  const container = element("label", label);
  const input = element("input");
  Object.assign(input, options, {value});
  container.append(input);
  return {container, input};
}

function addTemplateField(field = {name: "", label: "", words: 1}) {
  if (templateFields.children.length >= 20) {
    status.textContent = "A template supports up to 20 fields.";
    return;
  }
  const row = element("div");
  row.className = "field-row";
  const name = fieldInput("Field name", field.name, {maxLength: 100});
  name.input.dataset.name = "";
  const label = fieldInput("Printed label", field.label, {maxLength: 120});
  label.input.dataset.label = "";
  const words = fieldInput("Value words", field.words, {type: "number", min: 1, max: 12});
  words.input.dataset.words = "";
  const use = element("button", "Use selected text");
  use.type = "button";
  use.addEventListener("click", () => {
    const editor = editorFor(pages[current]);
    const selection = editor.value.slice(editor.selectionStart, editor.selectionEnd).trim();
    if (!selection || selection.length > 120 || selection.includes("\n")) {
      status.textContent = "Select one printed label in the OCR text first.";
      return;
    }
    label.input.value = selection;
    label.input.focus();
  });
  const remove = element("button", "Remove field");
  remove.type = "button";
  remove.addEventListener("click", () => row.remove());
  row.append(name.container, label.container, words.container, use, remove);
  templateFields.append(row);
}

function readTemplate() {
  return validateTemplate({
    version: 1,
    name: templateName.value.trim(),
    marker: templateMarker.value.trim(),
    fields: [...templateFields.children].map(row => ({
      name: row.querySelector("[data-name]").value.trim(),
      label: row.querySelector("[data-label]").value.trim(),
      words: Number(row.querySelector("[data-words]").value),
    })),
  });
}

function normalizeWords(text) {
  return text.normalize("NFKC").toLocaleLowerCase("en")
    .split(/[\s:：]+/u).map(word => word.replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, ""))
    .filter(Boolean);
}

function validateTemplate(data) {
  if (!data || data.version !== 1 || typeof data.name !== "string" ||
      !data.name.trim() || data.name.length > 100 ||
      !Array.isArray(data.fields) || data.fields.length === 0 || data.fields.length > 20) {
    throw new Error("Enter a template name and one to twenty fields.");
  }
  const marker = data.marker ?? "";
  if (typeof marker !== "string" || marker.length > 160 || (marker.trim() && !normalizeWords(marker).length)) {
    throw new Error("Use up to 160 characters of printed supplier text.");
  }
  const names = new Set();
  const fields = data.fields.map(field => {
    if (!field || typeof field.name !== "string" || !field.name.trim() || field.name.length > 100 ||
        typeof field.label !== "string" || field.label.length > 120 || !normalizeWords(field.label).length ||
        !Number.isInteger(field.words) || field.words < 1 || field.words > 12) {
      throw new Error("Each field needs a name, a printed label, and a value length from 1 to 12 words.");
    }
    const name = field.name.trim();
    const key = name.toLowerCase();
    if (names.has(key)) throw new Error("Field names must be unique.");
    names.add(key);
    return {name, label: field.label.trim(), words: field.words};
  });
  return {version: 1, name: data.name.trim(), marker: marker.trim(), fields};
}

function populateTemplate(template) {
  templateName.value = template.name;
  templateMarker.value = template.marker;
  templateFields.replaceChildren();
  template.fields.forEach(addTemplateField);
}

function pageEvidence(page) {
  return JSON.parse(page.querySelector(".word-evidence").textContent || "null") || [];
}

function findField(evidence, field) {
  const label = normalizeWords(field.label);
  const matches = [];
  for (const [scan, rows] of evidence.entries()) {
    for (const row of rows ?? []) {
      const tokens = row.flatMap((word, position) =>
        normalizeWords(word.text).map(value => ({value, position})));
      for (let index = 0; index + label.length <= tokens.length; index++) {
        if (!label.every((word, offset) => word === tokens[index + offset].value)) continue;
        const last = tokens[index + label.length - 1].position;
        const previous = row[last];
        const embedded = previous.text.match(/[:：]\s*(\S.*)$/u);
        let value;
        if (embedded) {
          value = [{text: embedded[1], box: previous.box}, ...row.slice(last + 1)];
        } else {
          value = row.slice(last + 1).filter(word => !/^[\s:：]+$/u.test(word.text));
        }
        value = value.slice(0, field.words);
        if (value.length === field.words) {
          matches.push({value: value.map(word => word.text).join(" "), scan, boxes: value.map(word => word.box)});
        }
      }
    }
  }
  if (matches.length === 1) return matches[0];
  return {value: "", issue: matches.length ? "Printed label matched more than once" : "Field not found"};
}

function parseAmount(value) {
  const text = value.trim().replace(/^[$€£₹]\s*/u, "");
  if (!/^-?(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d{1,2})?$/u.test(text)) return null;
  const [whole, fraction = ""] = text.replaceAll(",", "").split(".");
  const cents = Number(whole) * 100 + (whole.startsWith("-") ? -1 : 1) * Number(fraction.padEnd(2, "0"));
  return Number.isSafeInteger(cents) ? cents : null;
}

function amountIssue(values) {
  const fields = new Map(appliedTemplate.fields.map((field, index) => [field.name.toLowerCase(), index]));
  if (!["subtotal", "tax", "total"].every(name => fields.has(name))) return "";
  const amounts = ["subtotal", "tax", "total"].map(name => parseAmount(values[fields.get(name)].value));
  if (amounts.some(value => value === null)) return "Could not verify subtotal plus tax against total.";
  return amounts[0] + amounts[1] === amounts[2] ? "" : "Subtotal plus tax differs from total.";
}

function updateFieldStatus(page, values, warning) {
  const issue = amountIssue(values);
  warning.textContent = issue;
  warning.hidden = !issue;
  page.dataset.templateFlagged = String(Boolean(issue || values.some(value => !value.value.trim() || value.issue)));
}

function highlightEvidence(page, match) {
  page.querySelectorAll(".evidence-box").forEach(box => box.remove());
  const frame = page.querySelectorAll(".scan-frame")[match.scan];
  for (const [left, top, right, bottom] of match.boxes) {
    const box = element("div");
    box.className = "evidence-box";
    box.style.left = (left * 100) + "%";
    box.style.top = (top * 100) + "%";
    box.style.width = ((right - left) * 100) + "%";
    box.style.height = ((bottom - top) * 100) + "%";
    box.setAttribute("aria-hidden", "true");
    frame.append(box);
  }
  frame.querySelector(".evidence-box").scrollIntoView({block: "nearest", inline: "nearest"});
}

function renderFields(page, values) {
  const panel = page.querySelector(".extracted-fields");
  panel.replaceChildren(element("strong", "Extracted fields"));
  values.forEach((match, index) => {
    const row = element("div");
    row.className = "field-row";
    const field = fieldInput(appliedTemplate.fields[index].name, match.value, {maxLength: 4000});
    const verify = element("button", "Show on scan");
    verify.type = "button";
    verify.disabled = !match.boxes?.length;
    verify.addEventListener("click", () => highlightEvidence(page, match));
    const issue = element("span", match.issue || "");
    field.input.addEventListener("input", () => {
      match.value = field.input.value;
      match.issue = "";
      issue.textContent = match.value.trim() ? "" : "Field is empty";
      reviewedFor(page).checked = false;
      dirty = true;
      updateFieldStatus(page, values, warning);
      showPage(current);
    });
    row.append(field.container, verify, issue);
    panel.append(row);
  });
  const warning = element("p");
  panel.append(warning);
  panel.hidden = false;
  updateFieldStatus(page, values, warning);
}

function applyTemplate(template, saved = null) {
  appliedTemplate = template;
  const evidence = pages.map(pageEvidence);
  const matchingSources = new Set();
  const marker = normalizeWords(template.marker).join(" ");
  const recordedMarker = normalizeWords(automatedTemplate?.dataset.marker ?? "").join(" ");
  if (marker) {
    evidence.forEach((scans, index) => {
      const found = scans.some(rows => (rows ?? []).some(row => {
        const normalized = normalizeWords(row.map(word => word.text).join(" ")).join(" ");
        return (" " + normalized + " ").includes(" " + marker + " ");
      }));
      if (found) matchingSources.add(pages[index].dataset.source);
    });
  }
  results = pages.map((page, index) => {
    const matchesSource = !marker || matchingSources.has(page.dataset.source) ||
      (marker === recordedMarker && page.dataset.templateMatched === "true");
    const values = template.fields.map((field, fieldIndex) => {
      const match = matchesSource ? findField(evidence[index], field) : {value: "", issue: "Document marker not found"};
      if (saved) Object.assign(match, saved[index][fieldIndex]);
      return match;
    });
    page.querySelectorAll(".evidence-box").forEach(box => box.remove());
    renderFields(page, values);
    return values;
  });
  exportFields.disabled = false;
  showPage(current);
}

function saveFieldSession() {
  if (!appliedTemplate) return null;
  return {
    template: appliedTemplate,
    values: results.map(row => row.map(({value, issue = ""}) => ({value, issue}))),
  };
}

function restoreFieldSession(saved) {
  if (!saved) {
    appliedTemplate = null;
    results = [];
    exportFields.disabled = true;
    for (const page of pages) {
      page.querySelector(".extracted-fields").hidden = true;
      page.querySelectorAll(".evidence-box").forEach(box => box.remove());
      delete page.dataset.templateFlagged;
    }
    return;
  }
  const template = validateTemplate(saved.template);
  const values = saved.values;
  if (!Array.isArray(values) || values.length !== pages.length ||
      !values.every(row => Array.isArray(row) && row.length === template.fields.length &&
        row.every(item => item && typeof item.value === "string" && item.value.length <= 4000 &&
          typeof item.issue === "string" && item.issue.length <= 150))) {
    throw new Error("Invalid saved template field values.");
  }
  populateTemplate(template);
  applyTemplate(template, values);
}

document.querySelector("#add-field").addEventListener("click", () => addTemplateField());
document.querySelector("#apply-template").addEventListener("click", () => {
  try {
    const template = readTemplate();
    if (appliedTemplate && dirty && !window.confirm("Replace the template field results?")) return;
    applyTemplate(template);
    dirty = true;
    const first = flagged()[0];
    if (first) showPage(pages.indexOf(first));
    status.textContent = "Applied " + template.name + ".";
  } catch (error) {
    status.textContent = error.message;
  }
});
document.querySelector("#save-template").addEventListener("click", () => {
  try {
    saveFile("clip-template.json", JSON.stringify(readTemplate(), null, 2), "application/json");
  } catch (error) {
    status.textContent = error.message;
  }
});
document.querySelector("#load-template").addEventListener("click", () => templateInput.click());
templateInput.addEventListener("change", async () => {
  const file = templateInput.files[0];
  templateInput.value = "";
  if (!file) return;
  try {
    if (file.size > 65536) throw new Error("Template file is too large.");
    populateTemplate(validateTemplate(JSON.parse(await file.text())));
    status.textContent = "Template loaded. Apply it to extract the fields.";
  } catch (error) {
    status.textContent = error.message;
  }
});

exportFields.addEventListener("click", () => {
  const rows = [["source", "page", ...appliedTemplate.fields.map(field => field.name), "review"]];
  for (const [index, page] of pages.entries()) {
    const values = results[index];
    const issues = values.flatMap((match, column) =>
      match.issue || !match.value.trim() ? [appliedTemplate.fields[column].name + ": " + (match.issue || "Field is empty")] : []);
    const totals = amountIssue(values);
    if (totals) issues.push(totals);
    rows.push([page.dataset.source, page.dataset.page, ...values.map(match => match.value), issues.join(". ")]);
  }
  saveFile("clip-template-fields.csv", rows.map(row => row.map(csvCell).join(",")).join("\r\n") + "\r\n", "text/csv");
});

const automatedTemplate = document.querySelector("#automation-template");
if (automatedTemplate) {
  const template = validateTemplate(JSON.parse(automatedTemplate.textContent));
  populateTemplate(template);
  applyTemplate(template);
} else {
  addTemplateField();
}
