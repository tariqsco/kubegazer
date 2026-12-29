"use strict";

// KubeGazer frontend. Vanilla JS, no build step: the Go binary embeds
// these files and serves them next to the API, so there is no CORS and
// nothing to deploy separately.

const state = {
  nodes: [],
  pods: [],
  events: [],
  logsPod: null,
  timer: null,
};

const $ = (id) => document.getElementById(id);

function statusClass(status) {
  switch (status) {
    case "Running":
      return "green";
    case "Succeeded":
      return "blue";
    case "Pending":
    case "ContainerCreating":
    case "PodInitializing":
      return "yellow";
    case "Terminating":
      return "orange";
    case "Unknown":
      return "grey";
    default:
      // CrashLoopBackOff, ImagePullBackOff, ErrImagePull, Error, and
      // every other waiting reason is a problem worth surfacing red.
      return "red";
  }
}

// Lower sorts first when "unhealthy first" is on.
function severity(status) {
  const order = { red: 0, orange: 1, yellow: 2, grey: 3, blue: 4, green: 5 };
  return order[statusClass(status)];
}

function formatAge(ns) {
  const seconds = Math.floor(ns / 1e9);
  if (seconds < 60) return seconds + "s";
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return minutes + "m";
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return hours + "h" + (minutes % 60 ? " " + (minutes % 60) + "m" : "");
  const days = Math.floor(hours / 24);
  return days + "d" + (hours % 24 ? " " + (hours % 24) + "h" : "");
}

function formatCPU(milli) {
  const cores = milli / 1000;
  return (Number.isInteger(cores) ? cores : cores.toFixed(1)) + " cores";
}

function formatMem(bytes) {
  return (bytes / 1024 ** 3).toFixed(1) + " GiB";
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function badge(status) {
  return el("span", "badge " + statusClass(status), status);
}

function renderNodes() {
  const wrap = $("nodes");
  wrap.replaceChildren();
  $("nodes-count").textContent = state.nodes.length ? "(" + state.nodes.length + ")" : "";
  $("nodes-empty").hidden = state.nodes.length > 0;

  for (const node of state.nodes) {
    const card = el("div", "node-card");
    const title = el("div", "node-name");
    title.append(el("span", "", node.name), badge(node.isReady ? "Running" : "NotReady"));
    // The badge label should read Ready/NotReady, not the status name.
    title.lastChild.textContent = node.isReady ? "Ready" : "NotReady";
    title.lastChild.className = "badge " + (node.isReady ? "green" : "red");
    card.append(title);

    const dl = el("dl");
    const rows = [
      ["Kubelet", node.kubeletVersion],
      ["OS", node.osImage],
      ["CPU", formatCPU(node.cpuCapacityMilli)],
      ["Memory", formatMem(node.memCapacityBytes)],
    ];
    for (const [key, value] of rows) {
      dl.append(el("dt", "", key), el("dd", "", value));
    }
    card.append(dl);
    wrap.append(card);
  }
}

function visiblePods() {
  const query = $("pod-search").value.trim().toLowerCase();
  const namespace = $("namespace-filter").value;
  let pods = state.pods.filter((pod) => {
    if (namespace && pod.namespace !== namespace) return false;
    if (!query) return true;
    const haystack = [pod.name, pod.namespace, pod.status, pod.node, ...(pod.images || [])]
      .join(" ")
      .toLowerCase();
    return haystack.includes(query);
  });
  if ($("unhealthy-first").checked) {
    pods = [...pods].sort(
      (a, b) =>
        severity(a.status) - severity(b.status) ||
        b.restarts - a.restarts ||
        (a.namespace + "/" + a.name).localeCompare(b.namespace + "/" + b.name)
    );
  }
  return pods;
}

function renderPods() {
  const pods = visiblePods();
  const body = $("pods-body");
  body.replaceChildren();
  $("pods-count").textContent =
    "(" + pods.length + (pods.length !== state.pods.length ? " of " + state.pods.length : "") + ")";
  $("pods-empty").hidden = pods.length > 0;

  for (const pod of pods) {
    const row = el("tr");

    const statusCell = el("td");
    statusCell.append(badge(pod.status));
    row.append(statusCell);

    row.append(el("td", "mono", pod.name));
    row.append(el("td", "mono", pod.namespace));

    const restarts = el("td", "mono", String(pod.restarts));
    if (pod.restarts >= 5) restarts.classList.add("restarts-high");
    else if (pod.restarts > 0) restarts.classList.add("restarts-some");
    row.append(restarts);

    const images = el("td");
    for (const image of pod.images || []) images.append(el("span", "image", image));
    row.append(images);

    row.append(el("td", "mono", pod.node || "-"));
    row.append(el("td", "mono", formatAge(pod.age)));

    const actions = el("td");
    const logsButton = el("button", "", "Logs");
    logsButton.type = "button";
    logsButton.addEventListener("click", () => openLogs(pod));
    actions.append(logsButton);
    row.append(actions);

    body.append(row);
  }
}

function renderEvents() {
  const body = $("events-body");
  body.replaceChildren();
  $("events-count").textContent = state.events.length ? "(" + state.events.length + ")" : "";
  $("events-empty").hidden = state.events.length > 0;

  for (const event of state.events) {
    const row = el("tr");
    const typeCell = el("td");
    const badgeEl = el("span", "badge " + (event.type === "Warning" ? "red" : "grey"), event.type);
    typeCell.append(badgeEl);
    row.append(typeCell);
    row.append(el("td", "mono", event.reason));
    row.append(el("td", "mono", event.involvedKind + "/" + event.involvedName));
    row.append(el("td", "mono", event.namespace));
    row.append(el("td", "", event.message));
    row.append(el("td", "mono", String(event.count || 1)));
    const ageMs = Date.now() - new Date(event.lastSeen).getTime();
    row.append(el("td", "mono", formatAge(ageMs * 1e6) + " ago"));
    body.append(row);
  }
}

function renderNamespaceFilter() {
  const select = $("namespace-filter");
  const current = select.value;
  const namespaces = [...new Set(state.pods.map((pod) => pod.namespace))].sort();
  select.replaceChildren(el("option", "", "All namespaces"));
  select.firstChild.value = "";
  for (const ns of namespaces) {
    const option = el("option", "", ns);
    option.value = ns;
    select.append(option);
  }
  if (namespaces.includes(current)) select.value = current;
}

function showError(message) {
  const banner = $("error-banner");
  banner.hidden = !message;
  banner.textContent = message || "";
  const status = $("cluster-status");
  status.textContent = message ? "cluster unreachable" : "connected";
  status.className = "cluster-status " + (message ? "bad" : "ok");
}

async function fetchJSON(path) {
  const response = await fetch(path);
  if (!response.ok) {
    let detail = response.statusText;
    try {
      const body = await response.json();
      if (body.error) detail = body.error;
    } catch {
      // Non-JSON error body; statusText is all we have.
    }
    throw new Error(path + " failed: " + detail);
  }
  return response.json();
}

async function refresh() {
  try {
    const [nodes, pods, events] = await Promise.all([
      fetchJSON("/api/v1/nodes"),
      fetchJSON("/api/v1/pods"),
      fetchJSON("/api/v1/events?limit=50"),
    ]);
    state.nodes = nodes || [];
    state.pods = pods || [];
    state.events = events || [];
    showError("");
    renderNodes();
    renderNamespaceFilter();
    renderPods();
    renderEvents();
    $("last-updated").textContent = "updated " + new Date().toLocaleTimeString();
  } catch (err) {
    showError(String(err.message || err));
  }
}

function scheduleAutoRefresh() {
  clearInterval(state.timer);
  if ($("auto-refresh").checked) {
    state.timer = setInterval(refresh, 10000);
  }
}

// --- Logs viewer ---

function openLogs(pod) {
  state.logsPod = pod;
  $("logs-title").textContent = pod.namespace + "/" + pod.name;
  const select = $("logs-container");
  select.replaceChildren();
  const containers = pod.containers && pod.containers.length ? pod.containers : [""];
  for (const name of containers) {
    const option = el("option", "", name || "(default container)");
    option.value = name;
    select.append(option);
  }
  // For a crashing pod the previous instance is usually the useful one.
  $("logs-previous").checked = statusClass(pod.status) === "red";
  $("logs-overlay").hidden = false;
  loadLogs();
}

function closeLogs() {
  $("logs-overlay").hidden = true;
  state.logsPod = null;
}

async function loadLogs() {
  const pod = state.logsPod;
  if (!pod) return;
  const params = new URLSearchParams({
    tailLines: $("logs-tail").value,
    previous: $("logs-previous").checked,
    timestamps: $("logs-timestamps").checked,
  });
  const container = $("logs-container").value;
  if (container) params.set("container", container);

  const body = $("logs-body");
  body.textContent = "Loading...";
  try {
    const response = await fetch(
      "/api/v1/pods/" +
        encodeURIComponent(pod.namespace) +
        "/" +
        encodeURIComponent(pod.name) +
        "/logs?" +
        params
    );
    const text = await response.text();
    if (!response.ok) {
      let detail = text;
      try {
        detail = JSON.parse(text).error || text;
      } catch {
        // Plain-text error; show as-is.
      }
      body.textContent = "Failed to load logs: " + detail;
      return;
    }
    body.textContent = text || "(no log output)";
    body.scrollTop = body.scrollHeight;
  } catch (err) {
    body.textContent = "Failed to load logs: " + err.message;
  }
}

$("refresh").addEventListener("click", refresh);
$("auto-refresh").addEventListener("change", scheduleAutoRefresh);
$("pod-search").addEventListener("input", renderPods);
$("namespace-filter").addEventListener("change", renderPods);
$("unhealthy-first").addEventListener("change", renderPods);
$("logs-close").addEventListener("click", closeLogs);
$("logs-refresh").addEventListener("click", loadLogs);
for (const id of ["logs-container", "logs-tail", "logs-previous", "logs-timestamps"]) {
  $(id).addEventListener("change", loadLogs);
}
$("logs-overlay").addEventListener("click", (event) => {
  if (event.target === event.currentTarget) closeLogs();
});
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape") closeLogs();
});

refresh();
scheduleAutoRefresh();
