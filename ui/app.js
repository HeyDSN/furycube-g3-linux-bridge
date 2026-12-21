"use strict";

// Slot order MUST match gui.go buttonSlots = [0, 1, 2, 3, 4, 9, 17, 16]:
// [Left, Right, Middle, Back, Forward, DPI, Scroll down, Scroll up]
const BUTTON_DEFS = [
  { index: 0, name: "Left Click" },
  { index: 1, name: "Right Click" },
  { index: 2, name: "Middle Click" },
  { index: 3, name: "Back" },
  { index: 4, name: "Forward" },
  { index: 5, name: "DPI Button" },
  { index: 6, name: "Scroll Down" },
  { index: 7, name: "Scroll Up" },
];

const ACTION_GROUPS = [
  {
    title: "Mouse",
    items: [
      [2, "Left click"],
      [3, "Right click"],
      [4, "Middle click"],
      [5, "Back"],
      [6, "Forward"],
      [7, "Double click"],
      [9, "Scroll up"],
      [10, "Scroll down"],
    ],
  },
  {
    title: "DPI",
    items: [
      [13, "DPI cycle"],
      [14, "DPI up"],
      [15, "DPI down"],
    ],
  },
  {
    title: "Media",
    items: [
      [24, "Play / pause"],
      [22, "Previous track"],
      [23, "Next track"],
      [27, "Volume up"],
      [28, "Volume down"],
      [26, "Mute"],
    ],
  },
  {
    title: "Browser",
    items: [
      [33, "Browser back"],
      [32, "Browser forward"],
    ],
  },
  {
    title: "Disable",
    items: [[1, "Off"]],
  },
];

const ACTION_LABEL = new Map();
for (const g of ACTION_GROUPS) {
  for (const [code, label] of g.items) ACTION_LABEL.set(code, label);
}

const DEFAULT_DPI = {
  stages: [
    { value: 800, enabled: true, color: "#ffff00" },
    { value: 1600, enabled: true, color: "#00ffff" },
    { value: 3200, enabled: true, color: "#00ff00" },
    { value: 4800, enabled: true, color: "#ff00ff" },
    { value: 8000, enabled: true, color: "#0000ff" },
    { value: 22000, enabled: true, color: "#ff0000" },
  ],
  active: 2,
  angleSnapping: false,
  rippleControl: true,
  motionSync: false,
};

const DEFAULT_BUTTONS = { actions: [2, 3, 4, 5, 6, 13, 10, 9] };
const DEFAULT_POLLING = { hz: 1000 };
const DEFAULT_DEBOUNCE = { debounceMs: 8, sleepMin: 3 };
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const BUILTIN_PROFILES = [
  {
    id: "builtin-default",
    name: "Factory Default",
    builtin: true,
    dpi: DEFAULT_DPI,
    buttons: DEFAULT_BUTTONS,
    polling: { hz: 1000 },
    debounce: { debounceMs: 8, sleepMin: 3 },
  },
  {
    id: "builtin-fps",
    name: "FPS Competitive",
    builtin: true,
    dpi: {
      stages: [
        { value: 400, enabled: true, color: "#00d4ff" },
        { value: 800, enabled: true, color: "#5be0a4" },
        { value: 1600, enabled: true, color: "#f5c06b" },
        { value: 3200, enabled: false, color: "#ff7a96" },
        { value: 6400, enabled: false, color: "#9b7cff" },
        { value: 16000, enabled: false, color: "#ff3b5c" },
      ],
      active: 2,
      angleSnapping: false,
      rippleControl: false,
      motionSync: true,
    },
    buttons: { actions: [2, 3, 4, 5, 6, 13, 10, 9] },
    polling: { hz: 1000 },
    debounce: { debounceMs: 4, sleepMin: 5 },
  },
  {
    id: "builtin-media",
    name: "Productivity & Media",
    builtin: true,
    dpi: {
      stages: [
        { value: 800, enabled: true, color: "#7c9cff" },
        { value: 1200, enabled: true, color: "#5be0a4" },
        { value: 2400, enabled: true, color: "#ffd166" },
        { value: 3600, enabled: true, color: "#ff7a96" },
        { value: 4800, enabled: false, color: "#a78bfa" },
        { value: 8000, enabled: false, color: "#f87171" },
      ],
      active: 2,
      angleSnapping: true,
      rippleControl: true,
      motionSync: false,
    },
    buttons: { actions: [2, 3, 24, 28, 27, 13, 10, 9] },
    polling: { hz: 500 },
    debounce: { debounceMs: 8, sleepMin: 3 },
  },
];

function clone(obj) {
  return JSON.parse(JSON.stringify(obj));
}

function loadJSON(key, fallback) {
  try {
    const raw = localStorage.getItem(key);
    return raw ? JSON.parse(raw) : clone(fallback);
  } catch {
    return clone(fallback);
  }
}

function saveJSON(key, value) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
    return true;
  } catch {
    return false;
  }
}

function sanitizeDPI(raw) {
  const base = clone(DEFAULT_DPI);
  if (!raw || typeof raw !== "object") return base;
  if (Array.isArray(raw.stages) && raw.stages.length === 6) {
    base.stages = raw.stages.map((s, i) => {
      const fb = DEFAULT_DPI.stages[i];
      const v = Number(s?.value);
      const color = typeof s?.color === "string" && /^#[0-9a-fA-F]{6}$/.test(s.color) ? s.color.toLowerCase() : fb.color;
      return {
        value: Number.isFinite(v) ? Math.min(22000, Math.max(50, Math.round(v))) : fb.value,
        enabled: typeof s?.enabled === "boolean" ? s.enabled : fb.enabled,
        color,
      };
    });
  }
  const active = Number(raw.active);
  if (active >= 1 && active <= 6 && base.stages[active - 1].enabled) {
    base.active = active;
  } else {
    const firstEnabled = base.stages.findIndex((s) => s.enabled);
    base.active = firstEnabled >= 0 ? firstEnabled + 1 : 1;
    base.stages[base.active - 1].enabled = true;
  }
  base.angleSnapping = Boolean(raw.angleSnapping);
  base.rippleControl = typeof raw.rippleControl === "boolean" ? raw.rippleControl : DEFAULT_DPI.rippleControl;
  base.motionSync = Boolean(raw.motionSync);
  return base;
}

function sanitizeButtons(raw) {
  if (raw && Array.isArray(raw.actions) && raw.actions.length === 8) {
    const actions = raw.actions.map((code, i) => {
      const n = Number(code);
      return ACTION_LABEL.has(n) ? n : DEFAULT_BUTTONS.actions[i];
    });
    if (actions.includes(2)) return { actions };
  }
  return clone(DEFAULT_BUTTONS);
}

function sanitizePolling(raw) {
  const hz = Number(raw?.hz);
  return { hz: [125, 250, 500, 1000].includes(hz) ? hz : DEFAULT_POLLING.hz };
}

function sanitizeDebounce(raw) {
  const ms = Number(raw?.debounceMs);
  const min = Number(raw?.sleepMin);
  return {
    debounceMs: [4, 8, 12, 16, 20].includes(ms) ? ms : DEFAULT_DEBOUNCE.debounceMs,
    sleepMin: [1, 3, 5, 10, 15, 30].includes(min) ? min : DEFAULT_DEBOUNCE.sleepMin,
  };
}

// Perceptual bar scale so 400-3200 DPI are clearly distinguishable alongside 22000 DPI.
function dpiToPercent(value) {
  const clamped = Math.min(22000, Math.max(50, value));
  const minLog = Math.log(50);
  const maxLog = Math.log(22000);
  const pct = ((Math.log(clamped) - minLog) / (maxLog - minLog)) * 90 + 10;
  return Math.round(pct);
}

const state = {
  connected: false,
  selectedBtn: 0,
  dpi: sanitizeDPI(loadJSON("furycube-g3-dpi", DEFAULT_DPI)),
  buttons: sanitizeButtons(loadJSON("furycube-g3-buttons", DEFAULT_BUTTONS)),
  polling: sanitizePolling(loadJSON("furycube-g3-polling", DEFAULT_POLLING)),
  debounce: sanitizeDebounce(loadJSON("furycube-g3-debounce", DEFAULT_DEBOUNCE)),
  customProfiles: loadJSON("furycube-g3-profiles", []),
  sending: { buttons: false, dpi: false, polling: false, debounce: false },
};
if (!Array.isArray(state.customProfiles)) state.customProfiles = [];

const toastHost = document.querySelector("#toast-host");
function showToast(message, kind = "info") {
  const el = document.createElement("div");
  el.className = "toast";
  el.dataset.kind = kind;
  el.textContent = message;
  toastHost.append(el);
  setTimeout(() => { el.remove(); }, 2800);
}

function setFeedback(id, text, kind = "") {
  const el = document.querySelector(id);
  if (!el) return;
  el.textContent = text;
  el.dataset.error = kind === "error" ? "true" : "false";
  el.dataset.ok = kind === "ok" ? "true" : "false";
}

function updateThemeAccent() {
  const activeStage = state.dpi.stages[state.dpi.active - 1] ?? state.dpi.stages[0];
  document.documentElement.style.setProperty("--dpi-color", activeStage.color);
  document.querySelector("#sidebar-dpi-value").textContent = String(activeStage.value);
  const ms = 1000 / state.polling.hz;
  document.querySelector("#sidebar-polling-value").textContent = `${state.polling.hz} Hz · ${ms}ms`;
  document.querySelector("#sidebar-debounce-value").textContent = `${state.debounce.debounceMs} ms`;
}

function updateApplyButtons() {
  document.querySelector("#apply-buttons-btn").disabled =
    !state.connected || state.sending.buttons || !state.buttons.actions.includes(2);
  document.querySelector("#apply-dpi-btn").disabled = !state.connected || state.sending.dpi;
  document.querySelector("#apply-polling-btn").disabled = !state.connected || state.sending.polling;
  document.querySelector("#apply-debounce-btn").disabled = !state.connected || state.sending.debounce;
}

// Tabs
const navButtons = [...document.querySelectorAll(".nav-btn")];
const views = [...document.querySelectorAll(".view")];
for (const btn of navButtons) {
  btn.addEventListener("click", () => {
    const tab = btn.dataset.tab;
    for (const b of navButtons) {
      const active = b === btn;
      b.classList.toggle("is-active", active);
      b.setAttribute("aria-selected", String(active));
    }
    for (const v of views) {
      v.classList.toggle("is-active", v.id === `view-${tab}`);
    }
  });
}

// Build Action Inspector Grid
const actionGroupsEl = document.querySelector("#action-groups");
const actionButtons = new Map();
for (const group of ACTION_GROUPS) {
  const section = document.createElement("div");
  const title = document.createElement("div");
  title.className = "action-group-title";
  title.textContent = group.title;
  const grid = document.createElement("div");
  grid.className = "action-grid";
  for (const [code, label] of group.items) {
    const opt = document.createElement("button");
    opt.type = "button";
    opt.className = "action-option";
    opt.textContent = label;
    opt.addEventListener("click", () => assignButtonAction(state.selectedBtn, code));
    grid.append(opt);
    actionButtons.set(code, opt);
  }
  section.append(title, grid);
  actionGroupsEl.append(section);
}

function renderButtons() {
  const def = BUTTON_DEFS[state.selectedBtn];
  const currentCode = state.buttons.actions[state.selectedBtn];
  document.querySelector("#inspector-btn-name").textContent = def.name;
  document.querySelector("#inspector-current-action").textContent = ACTION_LABEL.get(currentCode) ?? "Unknown";

  for (const b of BUTTON_DEFS) {
    const actionEl = document.querySelector(`#callout-action-${b.index}`);
    if (actionEl) actionEl.textContent = ACTION_LABEL.get(state.buttons.actions[b.index]) ?? "Off";
  }
  for (const el of document.querySelectorAll("[data-btn-index]")) {
    el.classList.toggle("is-selected", Number(el.dataset.btnIndex) === state.selectedBtn);
  }
  for (const [code, el] of actionButtons) {
    el.classList.toggle("is-selected", code === currentCode);
  }
  document.querySelector("#left-click-warning").hidden = state.buttons.actions.includes(2);
  updateApplyButtons();
}

function assignButtonAction(index, code) {
  const next = state.buttons.actions.slice();
  next[index] = code;
  if (!next.includes(2)) {
    document.querySelector("#left-click-warning").hidden = false;
    showToast("Keep at least one button mapped to Left click.", "error");
    return;
  }
  state.buttons.actions[index] = code;
  setFeedback("#buttons-feedback", "Changes pending");
  renderButtons();
}

for (const el of document.querySelectorAll("[data-btn-index]")) {
  el.addEventListener("click", () => {
    state.selectedBtn = Number(el.dataset.btnIndex);
    renderButtons();
  });
}

document.querySelector("#btn-reset-buttons").addEventListener("click", () => {
  state.buttons = clone(DEFAULT_BUTTONS);
  setFeedback("#buttons-feedback", "Defaults loaded (click Apply)");
  renderButtons();
});

// Build DPI Equalizer Chart & Stage Controls
const dpiChartEl = document.querySelector("#dpi-chart");
const stageListEl = document.querySelector("#stage-list");
const barRefs = [];
const rowRefs = [];

function selectActiveStage(stageNumber) {
  state.dpi.stages[stageNumber - 1].enabled = true;
  state.dpi.active = stageNumber;
  setFeedback("#dpi-feedback", "Changes pending");
  renderDPI();
}

for (let i = 0; i < 6; i++) {
  const stageNum = i + 1;
  // Equalizer bar
  const col = document.createElement("button");
  col.type = "button";
  col.className = "dpi-bar-col";
  const val = document.createElement("span");
  val.className = "dpi-bar-val";
  const track = document.createElement("div");
  track.className = "dpi-bar-track";
  const fill = document.createElement("div");
  fill.className = "dpi-bar-fill";
  track.append(fill);
  const name = document.createElement("span");
  name.className = "dpi-bar-name";
  name.textContent = `S${stageNum}`;
  col.append(val, track, name);
  col.addEventListener("click", () => selectActiveStage(stageNum));
  dpiChartEl.append(col);
  barRefs.push({ col, val, fill });

  // Stage control row
  const row = document.createElement("div");
  row.className = "stage-item";

  const label = document.createElement("span");
  label.className = "stage-name";
  label.textContent = `Stage ${stageNum}`;

  const toggle = document.createElement("input");
  toggle.type = "checkbox";
  toggle.className = "switch";
  toggle.setAttribute("aria-label", `Enable Stage ${stageNum}`);
  toggle.addEventListener("change", () => {
    if (!toggle.checked && state.dpi.active === stageNum) {
      const next = state.dpi.stages.findIndex((s, idx) => idx !== i && s.enabled);
      if (next < 0) {
        toggle.checked = true;
        return;
      }
      state.dpi.active = next + 1;
    }
    state.dpi.stages[i].enabled = toggle.checked;
    setFeedback("#dpi-feedback", "Changes pending");
    renderDPI();
  });

  const slider = document.createElement("input");
  slider.type = "range";
  slider.className = "stage-slider";
  slider.min = "50";
  slider.max = "22000";
  slider.step = "50";
  slider.setAttribute("aria-label", `Stage ${stageNum} DPI slider`);

  const num = document.createElement("input");
  num.type = "number";
  num.className = "stage-num";
  num.min = "50";
  num.max = "22000";
  num.step = "50";
  num.setAttribute("aria-label", `Stage ${stageNum} DPI value`);

  const syncValue = (rawVal) => {
    const n = Number(rawVal);
    if (!Number.isFinite(n)) return;
    const clamped = Math.min(22000, Math.max(50, Math.round(n)));
    state.dpi.stages[i].value = clamped;
    slider.value = String(clamped);
    num.value = String(clamped);
    barRefs[i].val.textContent = String(clamped);
    barRefs[i].fill.style.setProperty("--bar-pct", `${dpiToPercent(clamped)}%`);
    updateThemeAccent();
    setFeedback("#dpi-feedback", "Changes pending");
  };
  slider.addEventListener("input", () => syncValue(slider.value));
  num.addEventListener("input", () => syncValue(num.value));

  const color = document.createElement("input");
  color.type = "color";
  color.className = "stage-color";
  color.setAttribute("aria-label", `Stage ${stageNum} indicator color`);
  color.addEventListener("input", () => {
    state.dpi.stages[i].color = color.value.toLowerCase();
    setFeedback("#dpi-feedback", "Changes pending");
    renderDPI();
  });

  const activeBtn = document.createElement("button");
  activeBtn.type = "button";
  activeBtn.className = "stage-active-btn";
  activeBtn.addEventListener("click", () => selectActiveStage(stageNum));

  row.append(label, toggle, slider, num, color, activeBtn);
  stageListEl.append(row);
  rowRefs.push({ row, toggle, slider, num, color, activeBtn });
}

for (const chip of document.querySelectorAll("#dpi-quick-presets .chip")) {
  chip.addEventListener("click", () => {
    const idx = state.dpi.active - 1;
    state.dpi.stages[idx].value = Number(chip.dataset.dpi);
    setFeedback("#dpi-feedback", "Changes pending");
    renderDPI();
  });
}

const optMotionSync = document.querySelector("#opt-motionSync");
const optRippleControl = document.querySelector("#opt-rippleControl");
const optAngleSnapping = document.querySelector("#opt-angleSnapping");
for (const [el, key] of [
  [optMotionSync, "motionSync"],
  [optRippleControl, "rippleControl"],
  [optAngleSnapping, "angleSnapping"],
]) {
  el.addEventListener("change", () => {
    state.dpi[key] = el.checked;
    setFeedback("#dpi-feedback", "Changes pending");
  });
}

function renderDPI() {
  for (let i = 0; i < 6; i++) {
    const stage = state.dpi.stages[i];
    const isActive = state.dpi.active === i + 1;
    const bar = barRefs[i];
    bar.col.classList.toggle("is-active", isActive);
    bar.col.classList.toggle("is-disabled", !stage.enabled);
    bar.col.style.setProperty("--stage-color", stage.color);
    bar.val.textContent = String(stage.value);
    bar.fill.style.setProperty("--bar-pct", `${dpiToPercent(stage.value)}%`);

    const row = rowRefs[i];
    row.row.classList.toggle("is-active", isActive);
    row.row.classList.toggle("is-disabled", !stage.enabled);
    row.row.style.setProperty("--stage-color", stage.color);
    row.toggle.checked = stage.enabled;
    row.slider.value = String(stage.value);
    row.num.value = String(stage.value);
    row.color.value = stage.color;
    row.activeBtn.textContent = isActive ? "Active" : "Set";
  }
  optMotionSync.checked = state.dpi.motionSync;
  optRippleControl.checked = state.dpi.rippleControl;
  optAngleSnapping.checked = state.dpi.angleSnapping;
  updateThemeAccent();
}

// Polling Rate
const rateTiles = [...document.querySelectorAll("#polling-grid .rate-tile")];
function renderPolling() {
  for (const tile of rateTiles) {
    const selected = Number(tile.dataset.hz) === state.polling.hz;
    tile.classList.toggle("is-selected", selected);
    tile.setAttribute("aria-checked", String(selected));
  }
  updateThemeAccent();
}
for (const tile of rateTiles) {
  tile.addEventListener("click", () => {
    state.polling.hz = Number(tile.dataset.hz);
    setFeedback("#polling-feedback", "Changes pending");
    renderPolling();
  });
}

// Debounce & Sleep
const debounceTiles = [...document.querySelectorAll("#debounce-grid .rate-tile")];
const sleepChips = [...document.querySelectorAll("#sleep-grid .chip")];
function renderDebounce() {
  for (const tile of debounceTiles) {
    const selected = Number(tile.dataset.ms) === state.debounce.debounceMs;
    tile.classList.toggle("is-selected", selected);
    tile.setAttribute("aria-checked", String(selected));
  }
  for (const chip of sleepChips) {
    const selected = Number(chip.dataset.min) === state.debounce.sleepMin;
    chip.classList.toggle("is-selected", selected);
    chip.setAttribute("aria-checked", String(selected));
  }
  updateThemeAccent();
}
for (const tile of debounceTiles) {
  tile.addEventListener("click", () => {
    state.debounce.debounceMs = Number(tile.dataset.ms);
    setFeedback("#debounce-feedback", "Changes pending");
    renderDebounce();
  });
}
for (const chip of sleepChips) {
  chip.addEventListener("click", () => {
    state.debounce.sleepMin = Number(chip.dataset.min);
    setFeedback("#debounce-feedback", "Changes pending");
    renderDebounce();
  });
}

// API Apply Helper
async function postSetting(endpoint, payload, feedbackId, label) {
  if (!state.connected || state.sending[endpoint]) return false;
  state.sending[endpoint] = true;
  updateApplyButtons();
  setFeedback(feedbackId, "Sending…");
  try {
    const resp = await fetch(`/api/${endpoint}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (!resp.ok) throw new Error((await resp.text()).trim());
    saveJSON(`furycube-g3-${endpoint}`, payload);
    setFeedback(feedbackId, "Sent to mouse", "ok");
    showToast(`${label} applied`, "ok");
    return true;
  } catch (err) {
    const msg = err?.message || "Could not reach the bridge.";
    setFeedback(feedbackId, msg, "error");
    showToast(msg, "error");
    return false;
  } finally {
    state.sending[endpoint] = false;
    updateApplyButtons();
  }
}

document.querySelector("#apply-buttons-btn").addEventListener("click", () => {
  postSetting("buttons", clone(state.buttons), "#buttons-feedback", "Buttons");
});
document.querySelector("#apply-dpi-btn").addEventListener("click", () => {
  postSetting("dpi", clone(state.dpi), "#dpi-feedback", "Sensitivity");
});
document.querySelector("#apply-polling-btn").addEventListener("click", () => {
  postSetting("polling", clone(state.polling), "#polling-feedback", "Polling rate");
});
document.querySelector("#apply-debounce-btn").addEventListener("click", () => {
  postSetting("debounce", clone(state.debounce), "#debounce-feedback", "Click response");
});

// Profiles
const builtinEl = document.querySelector("#builtin-profiles");
const customEl = document.querySelector("#custom-profiles");

function loadProfile(profile) {
  state.dpi = sanitizeDPI(profile.dpi);
  state.buttons = sanitizeButtons(profile.buttons);
  state.polling = sanitizePolling(profile.polling);
  state.debounce = sanitizeDebounce(profile.debounce);
  saveJSON("furycube-g3-dpi", state.dpi);
  saveJSON("furycube-g3-buttons", state.buttons);
  saveJSON("furycube-g3-polling", state.polling);
  saveJSON("furycube-g3-debounce", state.debounce);
  renderButtons();
  renderDPI();
  renderPolling();
  renderDebounce();
  setFeedback("#buttons-feedback", "Profile loaded");
  setFeedback("#dpi-feedback", "Profile loaded");
  setFeedback("#polling-feedback", "Profile loaded");
  setFeedback("#debounce-feedback", "Profile loaded");
}

function createProfileCard(profile) {
  const card = document.createElement("article");
  card.className = "profile-card";

  const head = document.createElement("div");
  head.className = "profile-card-head";
  const h3 = document.createElement("h3");
  h3.textContent = profile.name;
  const badge = document.createElement("span");
  badge.className = "profile-badge";
  badge.textContent = profile.builtin ? "Built-in" : "Saved";
  head.append(h3, badge);

  const dpiVal = profile.dpi.stages[(profile.dpi.active || 1) - 1]?.value ?? 1600;
  const deb = sanitizeDebounce(profile.debounce);
  const meta = document.createElement("p");
  meta.className = "profile-meta";
  meta.textContent = `Active ${dpiVal} DPI · ${profile.polling.hz} Hz · ${deb.debounceMs} ms`;

  const actions = document.createElement("div");
  actions.className = "profile-actions";

  const loadBtn = document.createElement("button");
  loadBtn.type = "button";
  loadBtn.className = "btn btn-ghost";
  loadBtn.textContent = "Load";
  loadBtn.addEventListener("click", () => {
    loadProfile(profile);
    showToast(`Loaded "${profile.name}"`);
  });

  const applyAllBtn = document.createElement("button");
  applyAllBtn.type = "button";
  applyAllBtn.className = "btn btn-primary";
  applyAllBtn.textContent = "Load & Apply";
  applyAllBtn.disabled = !state.connected;
  applyAllBtn.addEventListener("click", async () => {
    loadProfile(profile);
    applyAllBtn.disabled = true;
    const steps = [
      ["dpi", clone(state.dpi), "#dpi-feedback", "Sensitivity"],
      ["buttons", clone(state.buttons), "#buttons-feedback", "Buttons"],
      ["polling", clone(state.polling), "#polling-feedback", "Polling rate"],
      ["debounce", clone(state.debounce), "#debounce-feedback", "Click response"],
    ];
    try {
      for (let i = 0; i < steps.length; i++) {
        applyAllBtn.textContent = `Applying ${i + 1}/${steps.length}…`;
        const [endpoint, payload, feedbackId, label] = steps[i];
        const ok = await postSetting(endpoint, payload, feedbackId, label);
        if (!ok) break;
        if (i < steps.length - 1) await sleep(400);
      }
    } finally {
      applyAllBtn.textContent = "Load & Apply";
      applyAllBtn.disabled = !state.connected;
    }
  });

  actions.append(loadBtn, applyAllBtn);

  if (!profile.builtin) {
    const delBtn = document.createElement("button");
    delBtn.type = "button";
    delBtn.className = "btn btn-danger";
    delBtn.textContent = "Delete";
    delBtn.addEventListener("click", () => {
      state.customProfiles = state.customProfiles.filter((p) => p.id !== profile.id);
      saveJSON("furycube-g3-profiles", state.customProfiles);
      renderProfiles();
      showToast(`Deleted "${profile.name}"`);
    });
    actions.append(delBtn);
  }

  card.append(head, meta, actions);
  return card;
}

function renderProfiles() {
  builtinEl.replaceChildren(...BUILTIN_PROFILES.map(createProfileCard));
  if (state.customProfiles.length === 0) {
    const empty = document.createElement("p");
    empty.className = "profile-meta";
    empty.textContent = "No saved profiles yet. Configure your mouse and save a profile above.";
    customEl.replaceChildren(empty);
  } else {
    customEl.replaceChildren(...state.customProfiles.map(createProfileCard));
  }
}

document.querySelector("#btn-save-profile").addEventListener("click", () => {
  const input = document.querySelector("#new-profile-name");
  const name = input.value.trim();
  if (!name) {
    showToast("Enter a profile name first.", "error");
    return;
  }
  const profile = {
    id: `custom-${Date.now()}`,
    name,
    builtin: false,
    dpi: clone(state.dpi),
    buttons: clone(state.buttons),
    polling: clone(state.polling),
    debounce: clone(state.debounce),
  };
  state.customProfiles.push(profile);
  saveJSON("furycube-g3-profiles", state.customProfiles);
  input.value = "";
  renderProfiles();
  showToast(`Saved "${name}"`, "ok");
});

document.querySelector("#btn-export-profile").addEventListener("click", () => {
  const data = JSON.stringify({
    name: "Furycube G3 Export",
    dpi: state.dpi,
    buttons: state.buttons,
    polling: state.polling,
    debounce: state.debounce,
  }, null, 2);
  const blob = new Blob([data], { type: "application/json" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "furycube-g3-profile.json";
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
});

const importInput = document.querySelector("#import-file-input");
document.querySelector("#btn-import-profile").addEventListener("click", () => {
  importInput.value = "";
  importInput.click();
});
importInput.addEventListener("change", async () => {
  const file = importInput.files?.[0];
  if (!file) return;
  try {
    const parsed = JSON.parse(await file.text());
    loadProfile({
      dpi: sanitizeDPI(parsed.dpi),
      buttons: sanitizeButtons(parsed.buttons),
      polling: sanitizePolling(parsed.polling),
      debounce: sanitizeDebounce(parsed.debounce),
    });
    showToast("Profile imported", "ok");
  } catch {
    showToast("Invalid profile JSON file.", "error");
  }
});

// Status & Auth Polling
const connEl = document.querySelector("#connection");
const modeEl = document.querySelector("#conn-mode");
const batteryRow = document.querySelector("#battery-row");
const batteryFill = document.querySelector("#battery-fill");
const batteryText = document.querySelector("#battery-text");
const authBanner = document.querySelector("#auth-banner");
const authTitle = document.querySelector("#auth-title");
const authDesc = document.querySelector("#auth-desc");
const authBtn = document.querySelector("#auth-btn");

authBtn.addEventListener("click", async () => {
  authBtn.disabled = true;
  try {
    const resp = await fetch("/api/auth", { method: "POST" });
    if (!resp.ok) throw new Error((await resp.text()).trim());
    authTitle.textContent = "Waiting for password confirmation…";
    authDesc.textContent = "Complete the system authentication dialog to unlock the mouse.";
  } catch (err) {
    showToast(err?.message || "Could not request permission.", "error");
    authBtn.disabled = false;
  }
});

async function refreshStatus() {
  let prevConnected = state.connected;
  try {
    const resp = await fetch("/api/status", { signal: AbortSignal.timeout(3000) });
    if (!resp.ok) throw new Error();
    const st = await resp.json();
    state.connected = Boolean(st.connected);

    if (st.connected) {
      connEl.textContent = "Connected";
      connEl.dataset.state = "connected";
      modeEl.textContent = st.connection || "—";
    } else if (st.elevating) {
      connEl.textContent = "Unlocking…";
      connEl.dataset.state = "locked";
      modeEl.textContent = "Auth";
    } else if (st.needsAuth) {
      connEl.textContent = "Locked";
      connEl.dataset.state = "locked";
      modeEl.textContent = st.connection || "Permission";
    } else if (st.connection) {
      connEl.textContent = "Wake mouse";
      connEl.dataset.state = "sleeping";
      modeEl.textContent = st.connection;
    } else {
      connEl.textContent = "Disconnected";
      connEl.dataset.state = "disconnected";
      modeEl.textContent = "—";
    }

    if (st.battery !== null && st.battery !== undefined) {
      batteryRow.hidden = false;
      const pct = Math.min(100, Math.max(0, Number(st.battery)));
      batteryText.textContent = `${pct}%`;
      batteryFill.style.setProperty("width", `${pct}%`);
      const color = pct <= 20 ? "var(--danger)" : pct <= 45 ? "var(--warn)" : "var(--ok)";
      batteryFill.style.setProperty("background", color);
    } else {
      batteryRow.hidden = true;
    }

    if (st.elevating) {
      authBanner.hidden = false;
      authTitle.textContent = "Waiting for password confirmation…";
      authDesc.textContent = "Enter your password in the system dialog to grant temporary mouse access.";
      authBtn.hidden = false;
      authBtn.disabled = true;
    } else if (st.needsAuth) {
      authBanner.hidden = false;
      authTitle.textContent = "Device permission required";
      if (st.authError) {
        authDesc.textContent = st.authError;
      } else if (st.canElevate) {
        authDesc.textContent = "Click Unlock Device to authorize temporary access via Polkit.";
      } else {
        authDesc.textContent = "pkexec not found. Run with sudo or add a udev rule for 1d57:fa60 / 1d57:2266.";
      }
      authBtn.hidden = !st.canElevate;
      authBtn.disabled = false;
    } else {
      authBanner.hidden = true;
    }
  } catch {
    state.connected = false;
    connEl.textContent = "Bridge offline";
    connEl.dataset.state = "disconnected";
    modeEl.textContent = "—";
    batteryRow.hidden = true;
  }

  updateApplyButtons();
  if (prevConnected !== state.connected) {
    renderProfiles();
  }
  setTimeout(refreshStatus, 1400);
}

renderButtons();
renderDPI();
renderPolling();
renderDebounce();
renderProfiles();
refreshStatus();
