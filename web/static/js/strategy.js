const UPCARDS = [2, 3, 4, 5, 6, 7, 8, 9, 10, 1];
const UP_LABEL = { 1: "A", 2: "2", 3: "3", 4: "4", 5: "5", 6: "6", 7: "7", 8: "8", 9: "9", 10: "T" };

const els = {
  tabs: document.querySelectorAll(".app-tab"),
  viewCalc: document.getElementById("view-calc"),
  viewStrategy: document.getElementById("view-strategy"),
  rulesSelect: document.getElementById("strategy-rules"),
  rulesForm: document.getElementById("strategy-rules-form"),
  rulesStatus: document.getElementById("strategy-rules-status"),
  overlay: document.getElementById("strategy-overlay"),
  houseEdge: document.getElementById("strategy-house-edge"),
  blurb: document.getElementById("strategy-rules-blurb"),
  charts: document.getElementById("strategy-charts"),
  job: document.getElementById("strategy-job"),
  buildBtn: document.getElementById("strategy-build"),
  saveRulesBtn: document.getElementById("strategy-save-rules"),
  bet: document.getElementById("strategy-bet"),
};

const ACTION_LABEL = {
  stand: "Stand",
  hit: "Hit",
  double: "Double",
  split: "Split",
  surrender: "Surrender",
};

let currentChart = null;
let catalog = [];
let loaded = false;
let pollTimer = null;

function stake() {
  const n = Number(els.bet?.value);
  return Number.isFinite(n) && n > 0 ? n : 10;
}

function formatPounds(ev, bet) {
  const pounds = ev * bet;
  const sign = pounds >= 0 ? "+" : "−";
  return `${sign}£${Math.abs(pounds).toFixed(2)}`;
}

function cellTooltip(row, up, cell, bet) {
  const ev = cell.ev ?? 0;
  const pct = (ev * 100).toFixed(1);
  const pctSign = ev >= 0 ? "+" : "";
  const action = ACTION_LABEL[cell.best_action] || cell.best_action;
  const pounds = formatPounds(ev, bet);
  return `${row} vs ${UP_LABEL[up]} · ${action} · ${pctSign}${pct}% of stake · £${bet.toFixed(0)} bet → expected ${pounds}`;
}

function switchView(view) {
  const isStrat = view === "strategy";
  els.viewCalc.hidden = isStrat;
  els.viewStrategy.hidden = !isStrat;
  for (const tab of els.tabs) {
    const on = tab.dataset.view === view;
    tab.classList.toggle("active", on);
    tab.setAttribute("aria-selected", String(on));
  }
  if (isStrat && !loaded) {
    loaded = true;
    initStrategy().catch((err) => {
      els.charts.innerHTML = `<p class="hint">${err.message}</p>`;
    });
  }
}

for (const tab of els.tabs) {
  tab.addEventListener("click", () => switchView(tab.dataset.view));
}

function evColor(ev) {
  const t = Math.max(-1, Math.min(1, ev / 0.55));
  if (t < 0) {
    const a = -t;
    return `color-mix(in srgb, #8b2e2e ${40 + a * 55}%, #124c3a)`;
  }
  if (t === 0) return "#1a5c45";
  return `color-mix(in srgb, #c4a035 ${30 + t * 50}%, #1a6b50)`;
}

function textTone(ev) {
  return Math.abs(ev) > 0.25 ? "#f7f4ee" : "#f2f5f0";
}

function formatRules(r) {
  if (!r) return "";
  return [
    `${r.decks}D`,
    r.hit_soft_17 ? "H17" : "S17",
    r.double_after_split ? "DAS" : "no DAS",
    r.surrender_allowed ? "surrender" : "no surrender",
    `max ${r.max_splits} hands`,
    r.split_aces_one_card ? "1 card on split aces" : "resplit aces ok",
    r.blackjack_pays_3_to_2 ? "BJ 3:2" : "BJ 6:5",
  ].join(" · ");
}

function catalogLabel(entry) {
  const bits = [entry.name, formatRules(entry.rules)];
  if (entry.has_chart) bits.push("chart ready");
  else if (entry.job?.meta?.status === "running") {
    bits.push(`building ${entry.job.percent?.toFixed?.(0) ?? 0}%`);
  } else if (entry.job?.meta?.status === "failed") bits.push("build failed");
  return bits.join(" · ");
}

function readRulesForm() {
  const f = els.rulesForm;
  return {
    name: f.name.value.trim(),
    decks: Number(f.decks.value) || 4,
    hit_soft_17: f.hit_soft_17.checked,
    double_after_split: f.double_after_split.checked,
    surrender_allowed: f.surrender_allowed.checked,
    split_aces_one_card: f.split_aces_one_card.checked,
    blackjack_pays_3_to_2: f.blackjack_pays_3_to_2.checked,
    max_splits: Number(f.max_splits.value) || 4,
  };
}

function fillRulesForm(r) {
  if (!r) return;
  const f = els.rulesForm;
  f.name.value = r.name || "";
  f.decks.value = String(r.decks ?? 4);
  f.hit_soft_17.checked = !!r.hit_soft_17;
  f.double_after_split.checked = r.double_after_split !== false;
  f.surrender_allowed.checked = !!r.surrender_allowed;
  f.split_aces_one_card.checked = r.split_aces_one_card !== false;
  f.blackjack_pays_3_to_2.checked = r.blackjack_pays_3_to_2 !== false;
  f.max_splits.value = String(r.max_splits ?? 4);
}

function renderBlock(title, block, showOverlay, bet) {
  const wrap = document.createElement("div");
  wrap.className = "strat-block";
  wrap.innerHTML = `<h3>${title}</h3>`;
  const table = document.createElement("div");
  table.className = "strat-grid";

  const head = document.createElement("div");
  head.className = "strat-row head";
  head.innerHTML = `<span class="strat-corner"></span>` +
    UPCARDS.map((u) => `<span class="strat-colhead">${UP_LABEL[u]}</span>`).join("");
  table.appendChild(head);

  for (const row of block.rows || []) {
    const rowEl = document.createElement("div");
    rowEl.className = "strat-row";
    rowEl.innerHTML = `<span class="strat-rowhead">${row}</span>`;
    for (const up of UPCARDS) {
      const cell = block.cells?.[`${row}|${up}`];
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "strat-cell";
      if (!cell) {
        btn.classList.add("empty");
        btn.textContent = "·";
      } else {
        const ev = cell.ev ?? 0;
        btn.style.background = evColor(ev);
        btn.style.color = textTone(ev);
        btn.innerHTML = showOverlay
          ? `<span class="play">${cell.best}</span><span class="ev">${(ev * 100).toFixed(1)}</span>`
          : `<span class="ev-only">${(ev * 100).toFixed(1)}</span>`;
        btn.title = cellTooltip(row, up, cell, bet);
      }
      rowEl.appendChild(btn);
    }
    table.appendChild(rowEl);
  }
  wrap.appendChild(table);
  return wrap;
}

function renderChart(chart) {
  currentChart = chart;
  const showOverlay = els.overlay.checked;
  const bet = stake();
  els.houseEdge.textContent = `${(chart.house_edge * 100).toFixed(3)}%`;
  els.blurb.textContent = formatRules(chart.rules);
  els.charts.innerHTML = "";
  if (!chart.hard?.rows?.length) {
    els.charts.innerHTML = `<p class="hint">No chart yet — set table rules below and queue a build.</p>`;
    return;
  }
  els.charts.appendChild(renderBlock("Hard totals", chart.hard, showOverlay, bet));
  els.charts.appendChild(renderBlock("Soft totals", chart.soft, showOverlay, bet));
  els.charts.appendChild(renderBlock("Pairs", chart.pairs, showOverlay, bet));
}

function showJob(snap) {
  if (!snap?.meta) {
    els.job.hidden = true;
    return;
  }
  const m = snap.meta;
  els.job.hidden = false;
  const pct = snap.percent?.toFixed?.(1) ?? "0";
  els.job.textContent =
    `Job ${m.rules_name}: ${m.status} · ${m.phase} · ${m.done}/${m.total} (${pct}%)` +
    (m.error ? ` · ${m.error}` : "");
}

async function refreshCatalog(selectName) {
  const res = await fetch("/api/strategy/catalog");
  if (!res.ok) throw new Error("failed to load rulesets");
  const data = await res.json();
  catalog = data.rulesets || [];
  const prefer = selectName || els.rulesSelect.value;
  els.rulesSelect.innerHTML = "";
  for (const entry of catalog) {
    const opt = document.createElement("option");
    opt.value = entry.name;
    opt.textContent = catalogLabel(entry);
    els.rulesSelect.appendChild(opt);
  }
  if (prefer && catalog.some((e) => e.name === prefer)) {
    els.rulesSelect.value = prefer;
  }
  return catalog;
}

async function selectRuleset(name) {
  const entry = catalog.find((e) => e.name === name);
  if (entry) fillRulesForm(entry.rules);
  stopPoll();
  const ok = await loadChart(name);
  const snap = await refreshJob(name);
  if (!ok && snap && (snap.meta?.status === "running" || snap.meta?.status === "pending")) {
    startPoll(name);
  }
}

async function refreshJob(name) {
  try {
    const res = await fetch(`/api/strategy/jobs?name=${encodeURIComponent(name)}`);
    if (!res.ok) {
      els.job.hidden = true;
      return null;
    }
    const snap = await res.json();
    showJob(snap);
    return snap;
  } catch {
    return null;
  }
}

async function loadChart(name) {
  const res = await fetch(`/api/strategy?name=${encodeURIComponent(name)}`);
  if (res.ok) {
    renderChart(await res.json());
    return true;
  }
  const data = await res.json().catch(() => ({}));
  els.charts.innerHTML = `<p class="hint">${data.error || "Chart not available yet."}</p>`;
  els.houseEdge.textContent = "—";
  els.blurb.textContent = formatRules(readRulesForm());
  return false;
}

function stopPoll() {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
}

function startPoll(name) {
  stopPoll();
  pollTimer = setInterval(async () => {
    const snap = await refreshJob(name);
    await refreshCatalog(name);
    if (!snap) return;
    if (snap.meta?.status === "completed") {
      stopPoll();
      await loadChart(name);
      return;
    }
    if (snap.meta?.status === "failed") stopPoll();
  }, 4000);
}

async function saveRulesOnly() {
  const body = readRulesForm();
  if (!body.name) {
    els.rulesStatus.textContent = "Enter a ruleset name.";
    return;
  }
  const res = await fetch("/api/rules", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "save failed");
  els.rulesStatus.textContent = "Rules saved.";
  await refreshCatalog(body.name);
}

async function queueBuild(rulesBody) {
  // Persist first so the dropdown updates even if the build cannot start yet.
  const saveRes = await fetch("/api/rules", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(rulesBody),
  });
  const saved = await saveRes.json();
  if (!saveRes.ok) throw new Error(saved.error || "save failed");
  await refreshCatalog(rulesBody.name);

  const res = await fetch("/api/strategy/jobs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name: rulesBody.name, rules: rulesBody }),
  });
  const snap = await res.json();
  if (!res.ok) throw new Error(snap.error || "failed to start job");

  await refreshCatalog(rulesBody.name);
  showJob(snap);

  if (snap.queued === false && snap.error) {
    els.rulesStatus.textContent = `Rules saved. Build not started: ${snap.error}`;
    els.charts.innerHTML = `<p class="hint">Ruleset <strong>${rulesBody.name}</strong> is in the list. ${snap.error}</p>`;
    return;
  }

  if (snap.meta?.status === "completed" || snap.has_chart) {
    await loadChart(rulesBody.name);
  } else {
    els.charts.innerHTML = `<p class="hint">Building ${rulesBody.name} in the background — progress is saved after every cell.</p>`;
    startPoll(rulesBody.name);
  }
}

async function buildOrResume(name) {
  els.buildBtn.disabled = true;
  try {
    const res = await fetch("/api/strategy/jobs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name }),
    });
    const snap = await res.json();
    if (!res.ok) throw new Error(snap.error || "failed to start job");
    await refreshCatalog(name);
    showJob(snap);
    if (snap.queued === false && snap.error) {
      els.charts.innerHTML = `<p class="hint">${snap.error}</p>`;
      return;
    }
    if (snap.meta?.status === "completed" || snap.has_chart) {
      await loadChart(name);
    } else {
      els.charts.innerHTML = `<p class="hint">Resuming build…</p>`;
      startPoll(name);
    }
  } catch (err) {
    els.charts.innerHTML = `<p class="hint">${err.message}</p>`;
  } finally {
    els.buildBtn.disabled = false;
  }
}

async function initStrategy() {
  if (window.kingHostReady) await window.kingHostReady;
  await refreshCatalog();
  if (!catalog.length) {
    fillRulesForm({
      name: "4d-s17-das",
      decks: 4,
      hit_soft_17: false,
      double_after_split: true,
      surrender_allowed: false,
      split_aces_one_card: true,
      max_splits: 4,
      blackjack_pays_3_to_2: true,
    });
  }

  els.rulesSelect.addEventListener("change", () => selectRuleset(els.rulesSelect.value));
  els.overlay.addEventListener("change", () => {
    if (currentChart) renderChart(currentChart);
  });
  els.bet?.addEventListener("input", () => {
    if (currentChart) renderChart(currentChart);
  });
  els.buildBtn.addEventListener("click", () => buildOrResume(els.rulesSelect.value));
  els.saveRulesBtn.addEventListener("click", () => {
    saveRulesOnly().catch((err) => {
      els.rulesStatus.textContent = err.message;
    });
  });
  els.rulesForm.addEventListener("submit", (e) => {
    e.preventDefault();
    const body = readRulesForm();
    if (!body.name) {
      els.rulesStatus.textContent = "Enter a ruleset name.";
      return;
    }
    els.rulesStatus.textContent = "Saving and queuing build…";
    queueBuild(body)
      .then(() => {
        els.rulesStatus.textContent = "Build queued.";
      })
      .catch((err) => {
        els.rulesStatus.textContent = err.message;
      });
  });

  const first = els.rulesSelect.value || catalog[0]?.name || "4d-s17-das";
  if (first) await selectRuleset(first);
}
