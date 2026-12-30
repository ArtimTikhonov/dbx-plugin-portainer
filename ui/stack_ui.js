"use strict";

const stackView = { services: [], expanded: new Set(), request: 0, warning: "" };
let stackDraft = null;
let editorRequest = 0;
let editorBusy = false;

function currentManagedStack() {
  return !state.kubernetes && state.view === "stacks"
    ? state.stacks.find((item) => item.name === state.currentStack && item.managed && item.id > 0)
    : null;
}

function resetStackUI() {
  stackView.request++;
  stackView.services = [];
  stackView.expanded = new Set();
  stackView.warning = "";
  editorRequest++;
  stackDraft = null;
  editorBusy = false;
  $("stack-message").textContent = "";
  $("stack-tls-warning").classList.add("hidden");
  $("stack-yaml").value = "";
  $("stack-highlight").textContent = "";
  $("stack-diff").textContent = "";
  $("stack-confirm-name").value = "";
  $("stack-backup-confirm").checked = false;
  $("stack-editor-controls").classList.add("hidden");
  $("stack-editor-tab").classList.add("hidden");
  if (state.tab === "stack-editor") setTab("overview");
}

function syncStackUI() {
  const managed = currentManagedStack();
  $("stack-editor-tab").classList.toggle("hidden", !managed);
  if (!managed && state.tab === "stack-editor") setTab("overview");
}

async function refreshStackServices() {
  const endpointId = state.endpointId;
  const stack = state.currentStack;
  const info = state.stacks.find((item) => item.name === stack);
  const request = ++stackView.request;
  stackView.warning = "";
  if (!stack || stack === "(no stack)" || state.kubernetes || (info && info.typeLabel === "compose")) {
    stackView.services = [];
    renderSidebar();
    return;
  }
  try {
    const result = await invoke("portainer/stackServices", { endpointId, stack });
    if (request !== stackView.request || endpointId !== state.endpointId || stack !== state.currentStack) return;
    stackView.services = result.items || [];
  } catch (_) {
    if (request !== stackView.request || endpointId !== state.endpointId || stack !== state.currentStack) return;
    stackView.services = [];
    if (info && info.typeLabel === "swarm") stackView.warning = "Task history unavailable; showing known containers.";
  }
  renderSidebar();
}

function groupStackRows(list, items) {
  const services = new Map();
  const used = new Set();
  for (const service of stackView.services) {
    const rows = [];
    for (const task of service.tasks || []) {
      const container = items.find((i) => (task.containerId && i.id === task.containerId) || (i.taskId && i.taskId === task.id));
      if (container) used.add(container.id);
      const matches = !state.filter || [service.name, task.id, task.node, task.state].some((s) => String(s || "").toLowerCase().includes(state.filter.toLowerCase()));
      if (container || (!state.onlyDb && matches)) rows.push({ task, container });
    }
    if (rows.length || (!state.filter && !state.onlyDb)) services.set(service.name, rows);
  }
  for (const item of items) {
    if (used.has(item.id)) continue;
    const key = item.service || "Ungrouped";
    if (!services.has(key)) services.set(key, []);
    services.get(key).push({ container: item });
  }
  if (stackView.warning) {
    const warning = document.createElement("li");
    warning.className = "hint";
    warning.textContent = stackView.warning;
    list.appendChild(warning);
  }
  if (!services.size) {
    renderContainerList(list, []);
    return;
  }
  for (const [service, rows] of Array.from(services).sort((a,b) => a[0].localeCompare(b[0]))) {
    const li = document.createElement("li");
    li.className = "service-group";
    const details = document.createElement("details");
    details.open = stackView.expanded.has(service) || Boolean(state.filter);
    details.addEventListener("toggle", () => {
      if (!details.isConnected || state.filter) return;
      if (details.open) stackView.expanded.add(service);
      else stackView.expanded.delete(service);
    });
    const title = document.createElement("summary");
    const name = document.createElement("strong");
    name.textContent = service;
    const count = document.createElement("span");
    count.className = "service-count";
    const running = rows.filter((r) => (r.task ? r.task.state : r.container.state) === "running").length;
    count.textContent = running + " running / " + rows.length;
    title.append(name, count);
    details.appendChild(title);
    const children = document.createElement("ul");
    children.className = "service-tasks";
    for (const row of rows) {
      if (!row.task) {
        renderContainerList(children, [row.container]);
        continue;
      }
      const item = document.createElement("li");
      item.className = "task-row card";
      if (row.container && state.selectedId === row.container.id) item.classList.add("selected");
      const head = document.createElement("div");
      head.className = "card-head";
      const taskName = document.createElement("strong");
      taskName.className = "card-title";
      taskName.textContent = row.task.id;
      const badge = document.createElement("span");
      badge.className = "badge " + (row.task.state === "running" ? "running" : "exited");
      badge.textContent = row.task.state || "unknown";
      head.append(taskName, badge);
      const meta = document.createElement("div");
      meta.className = "card-meta";
      meta.textContent = [row.task.slot ? "Slot " + row.task.slot : "", row.task.node, row.task.updatedAt ? row.task.updatedAt.replace("T", " ").slice(0,19) : ""].filter(Boolean).join(" · ");
      item.append(head, meta);
      if (row.container) {
        item.tabIndex = 0;
        item.addEventListener("click", () => selectContainer(row.container.id));
        item.addEventListener("keydown", (event) => { if (event.key === "Enter") selectContainer(row.container.id); });
      } else {
        const missing = document.createElement("div");
        missing.className = "card-meta";
        missing.textContent = "Container no longer available";
        item.appendChild(missing);
        item.classList.add("task-unavailable");
      }
      children.appendChild(item);
    }
    details.appendChild(children);
    li.appendChild(details);
    list.appendChild(li);
  }
}

function highlightYAML() {
  const value = $("stack-yaml").value;
  const highlight = $("stack-highlight");
  const fragment = document.createDocumentFragment();
  for (const line of value.split("\n")) {
    const match = /^(\s*)([^#:\s][^:]*:)(.*)$/.exec(line);
    if (/^\s*#/.test(line)) {
      const span = document.createElement("span"); span.className = "yaml-comment"; span.textContent = line; fragment.appendChild(span);
    } else if (match) {
      fragment.append(document.createTextNode(match[1]));
      const span = document.createElement("span"); span.className = "yaml-key"; span.textContent = match[2]; fragment.appendChild(span);
      fragment.append(document.createTextNode(match[3]));
    } else fragment.append(document.createTextNode(line));
    fragment.append(document.createTextNode("\n"));
  }
  highlight.replaceChildren(fragment);
  highlight.scrollTop = $("stack-yaml").scrollTop;
  highlight.scrollLeft = $("stack-yaml").scrollLeft;
}

function validateStackDraft() {
  const value = $("stack-yaml").value;
  if (!value.trim() || new TextEncoder().encode(value).length > 1048576 || value.includes("\0")) throw new Error("YAML must contain 1 byte to 1 MiB of text.");
  const doc = jsyaml.load(value, { schema: jsyaml.CORE_SCHEMA });
  if (!doc || typeof doc !== "object" || !doc.services || typeof doc.services !== "object" || Array.isArray(doc.services)) {
    throw new Error("Expected a Compose/Swarm document with a services mapping.");
  }
  return value;
}

function updateStackButtons() {
  const dirty = stackDraft && $("stack-yaml").value !== stackDraft.original;
  $("stack-apply").disabled = editorBusy || !stackDraft || !stackDraft.canUpdate || !dirty ||
    !$("stack-backup-confirm").checked || $("stack-confirm-name").value !== stackDraft.name || stackDraft.validated !== $("stack-yaml").value;
  $("stack-validate").disabled = editorBusy || !stackDraft;
  $("stack-backup").disabled = editorBusy || !stackDraft;
  $("stack-copy-original").disabled = editorBusy || !stackDraft;
  $("stack-save-draft").disabled = editorBusy || !stackDraft;
}

function renderStackDiff() {
  const original = stackDraft.original.split("\n");
  const changed = $("stack-yaml").value.split("\n");
  let prefix = 0, suffix = 0;
  while (prefix < original.length && prefix < changed.length && original[prefix] === changed[prefix]) prefix++;
  while (suffix < original.length-prefix && suffix < changed.length-prefix && original[original.length-1-suffix] === changed[changed.length-1-suffix]) suffix++;
  const el = $("stack-diff");
  el.textContent = "";
  const add = (line, kind) => { const span = document.createElement("div"); span.className = kind; span.textContent = line; el.appendChild(span); };
  if (prefix === original.length && prefix === changed.length) { add("No changes.", ""); return; }
  if (prefix) add("… " + prefix + " unchanged lines", "");
  original.slice(prefix, original.length-suffix).forEach((line) => add("- " + line, "diff-remove"));
  changed.slice(prefix, changed.length-suffix).forEach((line) => add("+ " + line, "diff-add"));
  if (suffix) add("… " + suffix + " unchanged lines", "");
}

async function openStackEditor(force = false) {
  const managed = currentManagedStack();
  if (!managed) return;
  if (!force && stackDraft && stackDraft.id === managed.id && stackDraft.endpointId === state.endpointId) return;
  if (editorBusy) return;
  const endpointId = state.endpointId;
  const request = ++editorRequest;
  stackDraft = null;
  $("stack-editor-controls").classList.add("hidden");
  $("stack-tls-warning").classList.add("hidden");
  $("stack-message").textContent = "Loading stack YAML…";
  $("stack-yaml").value = "";
  $("stack-highlight").textContent = "";
  $("stack-diff").textContent = "";
  try {
    const result = await invoke("portainer/stackFile", { endpointId, stackId: managed.id });
    if (request !== editorRequest || state.endpointId !== endpointId || currentManagedStack()?.id !== managed.id) return;
    stackDraft = { id: managed.id, endpointId, name: result.name, original: result.yaml, revision: result.revision, canUpdate: result.canUpdate, validated: null };
    $("stack-editor-title").textContent = result.name;
    $("stack-tls-warning").classList.toggle("hidden", result.tlsVerified !== false);
    $("stack-yaml").value = result.yaml;
    $("stack-yaml").readOnly = !result.canUpdate;
    $("stack-confirm-name").value = "";
    $("stack-backup-confirm").checked = false;
    $("stack-message").textContent = result.canUpdate ? "Manual update can restart services. Download the original YAML, review the diff, then confirm." : "Read-only: enable stack updates in the connection settings and reconnect. Git-managed stacks cannot be updated here.";
    $("stack-editor-controls").classList.remove("hidden");
    highlightYAML();
    renderStackDiff();
    updateStackButtons();
  } catch (error) {
    if (request === editorRequest) $("stack-message").textContent = errorMessage(error);
  }
}

function downloadStackYAML(content, suffix) {
  const blob = new Blob([content], {type:"text/yaml;charset=utf-8"});
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = stackDraft.name.replace(/[^a-zA-Z0-9_.-]/g, "_") + suffix + ".yaml";
  document.body.appendChild(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

async function applyStackDraft() {
  if ($("stack-apply").disabled) return;
  const draft = stackDraft;
  const request = editorRequest;
  if (!draft || currentManagedStack()?.id !== draft.id || state.endpointId !== draft.endpointId) return;
  let yaml;
  try { yaml = validateStackDraft(); } catch (error) { $("stack-message").textContent = error.message; return; }
  editorBusy = true;
  $("stack-yaml").readOnly = true;
  $("stack-message").textContent = "Deploying stack. Do not repeat this action until Portainer responds.";
  updateStackButtons();
  try {
    const result = await invoke("portainer/stackUpdate", { endpointId: draft.endpointId, stackId: draft.id, yaml,
      revision: draft.revision, confirmName: $("stack-confirm-name").value, backupConfirmed: $("stack-backup-confirm").checked });
    if (request !== editorRequest) return;
    stackDraft.canUpdate = false;
    $("stack-message").textContent = result.message + " Reload YAML before another update.";
    loadStacks();
  } catch (error) {
    if (request !== editorRequest) return;
    stackDraft.canUpdate = false;
    $("stack-message").textContent = errorMessage(error) + " Check Portainer and reload YAML before retrying.";
  } finally {
    if (request === editorRequest) { editorBusy = false; updateStackButtons(); }
  }
}

function bindStackEditor() {
  $("stack-yaml").addEventListener("input", () => {
    if (!stackDraft) return;
    stackDraft.validated = null;
    highlightYAML();
    renderStackDiff();
    updateStackButtons();
  });
  $("stack-yaml").addEventListener("scroll", () => {
    $("stack-highlight").scrollTop = $("stack-yaml").scrollTop;
    $("stack-highlight").scrollLeft = $("stack-yaml").scrollLeft;
  });
  $("stack-validate").addEventListener("click", () => {
    try {
      stackDraft.validated = validateStackDraft();
      $("stack-message").textContent = "YAML syntax valid. Portainer will validate and deploy the Compose configuration.";
    } catch (error) {
      stackDraft.validated = null;
      $("stack-message").textContent = error.message;
    }
    updateStackButtons();
  });
  $("stack-reload").addEventListener("click", () => openStackEditor(true));
  $("stack-backup").addEventListener("click", () => downloadStackYAML(stackDraft.original, "-original"));
  $("stack-copy-original").addEventListener("click", () => copyText(stackDraft.original));
  $("stack-save-draft").addEventListener("click", () => downloadStackYAML($("stack-yaml").value, "-draft"));
  $("stack-confirm-name").addEventListener("input", updateStackButtons);
  $("stack-backup-confirm").addEventListener("change", updateStackButtons);
  $("stack-apply").addEventListener("click", applyStackDraft);
}
