"use strict";

const lifecycleButtons = [
  ["start", "Start"], ["stop", "Stop"], ["restart", "Restart"], ["kill", "Kill"],
  ["pause", "Pause"], ["resume", "Resume"], ["remove", "Remove"]
];
let containerActionBusy = false;

function allowedContainerAction(action, status) {
  if (action === "start") return ["created", "exited"].includes(status);
  if (["stop", "restart", "kill", "pause"].includes(action)) return status === "running";
  if (action === "resume") return status === "paused";
  if (action === "remove") return ["created", "exited", "dead"].includes(status);
  return false;
}

function renderContainerActions(panel, container, detail, inspectError = "") {
  if (state.kubernetes || !/^[a-f0-9]{64}$/.test(container.id)) return;
  const section = document.createElement("section");
  section.className = "container-actions";
  const heading = document.createElement("strong");
  heading.textContent = "Container actions";
  const bar = document.createElement("div");
  bar.className = "container-action-bar";
  const message = document.createElement("p");
  message.className = "hint container-action-message";
  const confirm = document.createElement("div");
  confirm.className = "container-action-confirm hidden";
  const status = detail?.state || "";
  const enabled = detail?.id === container.id && detail?.canContainerActions === true && !containerActionBusy;
  if (inspectError) {
    message.textContent = "Could not load container state: " + inspectError;
    message.classList.add("stack-tls-warning");
  } else if (!detail) message.textContent = "Loading current container state…";
  else if (!detail.canContainerActions) message.textContent = "Actions disabled. Enable Allow container actions in connection settings; HTTPS is required.";
  else if (detail.tlsVerified === false) message.textContent = "Warning: TLS verification is disabled. Test environments only.";
  if (detail?.tlsVerified === false) message.classList.add("stack-tls-warning");
  const scope = { connectionId: state.connectionId, endpointId: state.endpointId, id: container.id };
  const current = () => state.connectionId === scope.connectionId && state.endpointId === scope.endpointId &&
    state.selectedId === scope.id && state.detail === detail && panel.contains(section);
  const allButtons = [];
  const setDisabled = (disabled) => allButtons.forEach(({button, action}) => {
    button.disabled = disabled || !enabled || !allowedContainerAction(action, status);
  });
  for (const [action, label] of lifecycleButtons) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = label;
    if (["stop","kill","remove"].includes(action)) button.classList.add("danger-action");
    if (action === "start" || action === "resume") button.classList.add("container-action-positive");
    allButtons.push({button,action});
    bar.appendChild(button);
    button.addEventListener("click", () => {
      if (!current() || containerActionBusy || !enabled || !allowedContainerAction(action,status)) return;
      confirm.replaceChildren();
      confirm.classList.remove("hidden");
      const prompt = document.createElement("p");
      prompt.className = "hint";
      prompt.textContent = label + " " + detail.name + "? " +
        (action === "remove" ? "The container will be removed; its volumes are not removed. " :
          action === "kill" ? "This immediately terminates the container. " : "") +
        (container.taskId ? "Swarm may replace this task automatically. " : "") +
        "This can interrupt workloads.";
      const footer = document.createElement("div");
      footer.className = "container-action-bar";
      const accept = document.createElement("button");
      accept.type = "button";
      accept.textContent = "Confirm " + label;
      if (["stop","kill","remove"].includes(action)) accept.className = "danger-action";
      const cancel = document.createElement("button");
      cancel.type = "button";
      cancel.textContent = "Cancel";
      cancel.addEventListener("click", () => { confirm.classList.add("hidden"); confirm.replaceChildren(); });
      confirm.appendChild(prompt);
      let typed = null;
      if (action === "kill" || action === "remove") {
        const labelEl = document.createElement("label");
        labelEl.className = "field";
        labelEl.textContent = "Type the container name to confirm";
        typed = document.createElement("input");
        typed.autocomplete = "off";
        typed.setAttribute("aria-label", "Container name confirmation");
        labelEl.appendChild(typed);
        confirm.appendChild(labelEl);
        accept.disabled = true;
        typed.addEventListener("input", () => { accept.disabled = typed.value !== detail.name; });
      }
      footer.append(accept,cancel);
      confirm.appendChild(footer);
      accept.addEventListener("click", async () => {
        if (!current() || containerActionBusy || (typed && typed.value !== detail.name)) return;
        containerActionBusy = true;
        setDisabled(true);
        confirm.classList.add("hidden");
        message.textContent = "Sending " + label + " request. Do not repeat until Portainer responds.";
        try {
          const result = await invoke("portainer/containerAction", {
            endpointId:scope.endpointId, containerId:scope.id, action, expectedState:status,
            expectedStartedAt: detail.startedAt || "", confirmName:detail.name, confirmed:true
          });
          if (!current()) return;
          message.textContent = result.message;
          state.detail = null;
          if (state.view === "stacks") await loadStacks();
          else await loadContainers();
          if (state.endpointId !== scope.endpointId || state.connectionId !== scope.connectionId || (state.selectedId && state.selectedId !== scope.id)) return;
          containerActionBusy = false;
          if (state.containers.some(item => item.id === scope.id) && action !== "remove") await selectContainer(scope.id);
          else {
            state.selectedId = "";
            panel.textContent = result.message;
            renderSidebar();
          }
        } catch (error) {
          if (current()) {
            state.detail = null;
            message.textContent = errorMessage(error) + " Reload and check the actual container state before retrying.";
          }
        } finally {
          containerActionBusy = false;
        }
      });
    });
  }
  setDisabled(false);
  section.append(heading,bar,message,confirm);
  if (inspectError) {
    const retry = document.createElement("button");
    retry.type = "button";
    retry.textContent = "Retry Inspect";
    retry.style.marginTop = "8px";
    retry.addEventListener("click", () => { if (current()) selectContainer(scope.id); });
    section.appendChild(retry);
  }
  panel.appendChild(section);
}
