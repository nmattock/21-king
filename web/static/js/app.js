const RANKS = [
  { value: 1, label: "A", red: true },
  { value: 2, label: "2" },
  { value: 3, label: "3" },
  { value: 4, label: "4" },
  { value: 5, label: "5" },
  { value: 6, label: "6" },
  { value: 7, label: "7" },
  { value: 8, label: "8" },
  { value: 9, label: "9" },
  { value: 10, label: "T", red: true },
];

const DEALER_OUTCOMES = [
  { key: "seventeen", label: "17", cls: "" },
  { key: "eighteen", label: "18", cls: "" },
  { key: "nineteen", label: "19", cls: "" },
  { key: "twenty", label: "20", cls: "" },
  { key: "twenty_one", label: "21", cls: "" },
  { key: "blackjack", label: "BJ", cls: "bj" },
  { key: "bust", label: "Bust", cls: "bust" },
];

const PLAYER_OUTCOMES = [
  { key: "below_17", label: "<17", cls: "" },
  { key: "seventeen", label: "17", cls: "" },
  { key: "eighteen", label: "18", cls: "" },
  { key: "nineteen", label: "19", cls: "" },
  { key: "twenty", label: "20", cls: "" },
  { key: "twenty_one", label: "21", cls: "" },
  { key: "blackjack", label: "BJ", cls: "bj" },
  { key: "bust", label: "Bust", cls: "bust" },
];

const ACTIONS = [
  { id: "stand", label: "Stand" },
  { id: "hit", label: "Hit" },
  { id: "double", label: "Double" },
  { id: "split", label: "Split" },
  { id: "surrender", label: "Surrender" },
];

const SUITS = [
  { id: "S", symbol: "♠", red: false },
  { id: "H", symbol: "♥", red: true },
  { id: "D", symbol: "♦", red: true },
  { id: "C", symbol: "♣", red: false },
];

function randomSuit() {
  return SUITS[Math.floor(Math.random() * SUITS.length)];
}

function makeCard(rank) {
  return { rank, suit: randomSuit() };
}

function cardRanks(cards) {
  return cards.map((c) => (typeof c === "number" ? c : c.rank));
}

function fullCounts(decks) {
  const c = {};
  for (let r = 1; r <= 9; r++) c[r] = 4 * decks;
  c[10] = 16 * decks;
  return c;
}

function maxFor(decks, rank) {
  return rank === 10 ? 16 * decks : 4 * decks;
}

function rankLabel(v) {
  return RANKS.find((r) => r.value === v)?.label ?? String(v);
}

function pct(n) {
  return `${(n * 100).toFixed(2)}%`;
}

function handValue(cards) {
  let total = 0;
  let soft = 0;
  for (const raw of cards) {
    const c = typeof raw === "number" ? raw : raw.rank;
    if (c === 1) {
      if (total + 11 <= 21) {
        total += 11;
        soft++;
      } else total += 1;
    } else {
      total += c;
      while (total > 21 && soft > 0) {
        total -= 10;
        soft--;
      }
    }
  }
  return { total, soft: soft > 0 };
}

function makeShoe(decks) {
  return { decks, counts: fullCounts(decks), custom: false };
}

function shoeCardTotal(shoe) {
  return Object.values(shoe.counts).reduce((a, b) => a + b, 0);
}

function countsPayload(shoe) {
  const out = {};
  for (let r = 1; r <= 10; r++) out[String(r)] = shoe.counts[r];
  return out;
}

const state = {
  shoeA: makeShoe(6),
  shoeB: makeShoe(6),
  playerCards: [makeCard(10), makeCard(6)],
  dealerA: makeCard(10),
  dealerB: makeCard(6),
  compare: false,
  selectedAction: "stand",
  lastActions: null,
  lastDealer: { a: null, b: null },
  bet: 10,
};

const els = {
  rulesForm: document.getElementById("rules-form"),
  rulesSummary: document.getElementById("rules-summary-text"),
  rulesStatus: document.getElementById("rules-status"),
  decks: document.getElementById("decks"),
  playerCards: document.getElementById("player-cards"),
  handTotal: document.getElementById("hand-total"),
  playerGrid: document.getElementById("player-rank-grid"),
  dealerACard: document.getElementById("dealer-a-card"),
  dealerAGrid: document.getElementById("dealer-a-grid"),
  dealerBBlock: document.getElementById("dealer-b-block"),
  dealerBCard: document.getElementById("dealer-b-card"),
  dealerBGrid: document.getElementById("dealer-b-grid"),
  compare: document.getElementById("compare-enabled"),
  decksA: document.getElementById("decks-a"),
  decksB: document.getElementById("decks-b"),
  customShoeA: document.getElementById("custom-shoe-a"),
  customShoeB: document.getElementById("custom-shoe-b"),
  shoeTotalA: document.getElementById("shoe-total-a"),
  shoeTotalB: document.getElementById("shoe-total-b"),
  shoeGridA: document.getElementById("shoe-grid-a"),
  shoeGridB: document.getElementById("shoe-grid-b"),
  resetShoeA: document.getElementById("reset-shoe-a"),
  resetShoeB: document.getElementById("reset-shoe-b"),
  actionBtns: document.getElementById("action-btns"),
  playerMeta: document.getElementById("player-meta"),
  playerBars: document.getElementById("player-bars"),
  dealerMeta: document.getElementById("dealer-meta"),
  dealerLegend: document.getElementById("dealer-legend"),
  dealerSummary: document.getElementById("dealer-summary"),
  dealerBars: document.getElementById("dealer-bars"),
  bet: document.getElementById("bet"),
  moneyAction: document.getElementById("money-action"),
  moneyEv: document.getElementById("money-ev"),
  moneyPounds: document.getElementById("money-pounds"),
  moneyRtp: document.getElementById("money-rtp"),
};

function getShoe(which) {
  return which === "b" ? state.shoeB : state.shoeA;
}

function shoeEls(which) {
  if (which === "b") {
    return {
      decks: els.decksB,
      custom: els.customShoeB,
      total: els.shoeTotalB,
      grid: els.shoeGridB,
      reset: els.resetShoeB,
    };
  }
  return {
    decks: els.decksA,
    custom: els.customShoeA,
    total: els.shoeTotalA,
    grid: els.shoeGridA,
    reset: els.resetShoeA,
  };
}

function rulesPayload() {
  const f = els.rulesForm;
  return {
    double_after_split: f.double_after_split.checked,
    surrender_allowed: f.surrender_allowed.checked,
    split_aces_one_card: f.split_aces_one_card.checked,
    blackjack_pays_3_to_2: f.blackjack_pays_3_to_2.checked,
    max_splits: Number(f.max_splits.value) || 4,
  };
}

function updateRulesSummary() {
  const f = els.rulesForm;
  const bits = [
    `${state.shoeA.decks}D`,
    f.hit_soft_17.checked ? "H17" : "S17",
    f.blackjack_pays_3_to_2.checked ? "3:2" : "6:5",
  ];
  if (f.surrender_allowed.checked) bits.push("surrender");
  if (f.double_after_split.checked) bits.push("DAS");
  els.rulesSummary.textContent = bits.join(" · ");
}

function renderFaceCards(container, cards, emptyCount = 2) {
  container.innerHTML = "";
  if (!cards.length) {
    for (let i = 0; i < emptyCount; i++) {
      const g = document.createElement("span");
      g.className = "card ghost";
      container.appendChild(g);
    }
    return;
  }
  for (const c of cards) {
    const card = typeof c === "number" ? makeCard(c) : c;
    const r = RANKS.find((x) => x.value === card.rank);
    const el = document.createElement("span");
    el.className = "card face" + (card.suit.red ? " red" : "");
    el.innerHTML = `
      <span class="card-rank">${r?.label ?? card.rank}</span>
      <span class="card-suit">${card.suit.symbol}</span>
    `;
    container.appendChild(el);
  }
}

function renderPlayerHand() {
  renderFaceCards(els.playerCards, state.playerCards, 2);
  if (!state.playerCards.length) {
    els.handTotal.textContent = "—";
    return;
  }
  const hv = handValue(state.playerCards);
  els.handTotal.textContent = `${hv.soft ? "Soft " : ""}${hv.total}`;
}

function renderDealerCard(which) {
  const up = which === "a" ? state.dealerA : state.dealerB;
  const el = which === "a" ? els.dealerACard : els.dealerBCard;
  renderFaceCards(el, up ? [up] : [], 1);
}

function buildAddGrid(container, onPick) {
  if (!container) return;
  container.innerHTML = "";
  for (const r of RANKS) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "rank" + (r.red ? " red" : "");
    btn.textContent = r.label;
    btn.addEventListener("click", () => onPick(r.value));
    container.appendChild(btn);
  }
}

function buildRadioGrid(container, selectedRank, onPick) {
  if (!container) return;
  container.innerHTML = "";
  for (const r of RANKS) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "rank" + (r.red ? " red" : "");
    btn.textContent = r.label;
    btn.setAttribute("role", "radio");
    btn.setAttribute("aria-checked", String(r.value === selectedRank));
    btn.addEventListener("click", () => {
      onPick(r.value);
      for (const child of container.children) child.setAttribute("aria-checked", "false");
      btn.setAttribute("aria-checked", "true");
    });
    container.appendChild(btn);
  }
}

function renderShoeGrid(which) {
  const shoe = getShoe(which);
  const ui = shoeEls(which);
  ui.decks.value = String(shoe.decks);
  ui.custom.checked = shoe.custom;
  ui.total.textContent = `${shoeCardTotal(shoe)} cards`;
  ui.grid.innerHTML = "";
  for (const r of RANKS) {
    const wrap = document.createElement("label");
    wrap.className = "shoe-rank";
    const max = maxFor(shoe.decks, r.value);
    wrap.innerHTML = `
      <span class="${r.red ? "red" : ""}">${r.label}</span>
      <input type="number" min="0" max="${max}" value="${shoe.counts[r.value]}" />
    `;
    const input = wrap.querySelector("input");
    input.addEventListener("change", () => {
      let n = Number(input.value);
      if (!Number.isFinite(n)) n = 0;
      n = Math.max(0, Math.min(max, Math.trunc(n)));
      input.value = String(n);
      shoe.counts[r.value] = n;
      shoe.custom = true;
      ui.custom.checked = true;
      ui.total.textContent = `${shoeCardTotal(shoe)} cards`;
      scheduleCalc();
    });
    ui.grid.appendChild(wrap);
  }
}

function renderAllShoes() {
  renderShoeGrid("a");
  renderShoeGrid("b");
}

function setShoeDecks(which, decks, { resetCounts = true } = {}) {
  const shoe = getShoe(which);
  shoe.decks = decks;
  if (resetCounts || !shoe.custom) {
    shoe.counts = fullCounts(decks);
    shoe.custom = false;
  }
  renderShoeGrid(which);
}

function renderActionButtons(entries) {
  els.actionBtns.innerHTML = "";
  const byId = Object.fromEntries((entries || []).map((e) => [e.action, e]));
  for (const a of ACTIONS) {
    const entry = byId[a.id];
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "action-btn";
    const available = !!entry?.available;
    btn.disabled = !available;
    if (state.selectedAction === a.id && available) btn.classList.add("active");
    if (available && entry.result) {
      const ev = entry.result.ev.decimal;
      const sign = ev > 0 ? "+" : "";
      btn.innerHTML = `<span>${a.label}</span><span class="ev-chip">${sign}${ev.toFixed(3)}</span>`;
    } else {
      btn.textContent = a.label;
    }
    btn.title = entry?.error || "";
    btn.addEventListener("click", () => {
      if (!available) return;
      state.selectedAction = a.id;
      renderActionButtons(state.lastActions);
      renderPlayerOutcomes();
      renderMoney();
    });
    els.actionBtns.appendChild(btn);
  }
}

function renderBars(container, outcomes, order, comparing, otherOutcomes) {
  container.innerHTML = "";
  container.classList.toggle("compare", !!comparing);
  for (const o of order) {
    const pa = outcomes[o.key].decimal;
    const row = document.createElement("div");
    row.className = "bar-row " + o.cls;
    if (comparing && otherOutcomes) {
      const pb = otherOutcomes[o.key].decimal;
      row.innerHTML = `
        <span>${o.label}</span>
        <div class="dual">
          <div class="bar-track"><div class="bar-fill a" style="width:0%"></div></div>
          <div class="bar-track"><div class="bar-fill b" style="width:0%"></div></div>
        </div>
        <span class="vals"><span class="va">${pct(pa)}</span><span class="vb">${pct(pb)}</span></span>
      `;
      container.appendChild(row);
      requestAnimationFrame(() => {
        row.querySelector(".bar-fill.a").style.width = `${Math.min(pa * 100, 100)}%`;
        row.querySelector(".bar-fill.b").style.width = `${Math.min(pb * 100, 100)}%`;
      });
    } else {
      row.innerHTML = `
        <span>${o.label}</span>
        <div class="bar-track"><div class="bar-fill a" style="width:0%"></div></div>
        <span>${pct(pa)}</span>
      `;
      container.appendChild(row);
      requestAnimationFrame(() => {
        row.querySelector(".bar-fill.a").style.width = `${Math.min(pa * 100, 100)}%`;
      });
    }
  }
}

function renderPlayerOutcomes() {
  const entry = (state.lastActions || []).find((e) => e.action === state.selectedAction);
  els.playerBars.innerHTML = "";
  if (!entry?.available || !entry.result) {
    els.playerMeta.textContent = entry?.error || "Add at least two player cards.";
    return;
  }
  const r = entry.result;
  els.playerMeta.textContent = `${r.action} vs dealer ${rankLabel(state.dealerA.rank)} · finish distribution`;
  if (r.action === "surrender") {
    els.playerBars.innerHTML = `<p class="hint">Surrender ends the hand at −0.5 units.</p>`;
    return;
  }
  renderBars(els.playerBars, r.outcomes, PLAYER_OUTCOMES, false);
}

function renderDealerOutcomes() {
  const a = state.lastDealer.a;
  const b = state.compare ? state.lastDealer.b : null;
  els.dealerSummary.innerHTML = "";
  els.dealerBars.innerHTML = "";
  els.dealerLegend.hidden = !b;

  if (!a) {
    els.dealerMeta.textContent = "Set an upcard to see odds.";
    return;
  }

  els.dealerMeta.textContent = b
    ? `Up ${rankLabel(a.upcard)} (${state.shoeA.decks}D) vs up ${rankLabel(b.upcard)} (${state.shoeB.decks}D)`
    : `Up ${rankLabel(a.upcard)} · ${state.shoeA.decks}D · avg non-bust ${a.outcomes.avg_non_bust.decimal.toFixed(3)}`;

  const list = b ? [a, b] : [a];
  for (const [i, data] of list.entries()) {
    const tag = b ? (i === 0 ? "A" : "B") : "A";
    const shoe = tag === "B" ? state.shoeB : state.shoeA;
    const el = document.createElement("div");
    el.className = `stat ${tag.toLowerCase()}`;
    el.innerHTML = `
      <span class="stat-label">${tag} · up ${rankLabel(data.upcard)} · ${shoe.decks}D</span>
      <span class="stat-value">${data.outcomes.avg_non_bust.decimal.toFixed(3)}</span>
      <span class="stat-hint">avg non-bust · bust ${pct(data.outcomes.bust.decimal)}</span>
    `;
    els.dealerSummary.appendChild(el);
  }

  renderBars(els.dealerBars, a.outcomes, DEALER_OUTCOMES, !!b, b?.outcomes);
}

function renderMoney() {
  const entry = (state.lastActions || []).find((e) => e.action === state.selectedAction);
  const bet = Number(els.bet.value) || 0;
  state.bet = bet;

  if (!entry?.available || !entry.result) {
    els.moneyAction.textContent = "—";
    els.moneyEv.textContent = "—";
    els.moneyPounds.textContent = "—";
    els.moneyRtp.textContent = "—";
    els.moneyEv.className = "money-value";
    els.moneyPounds.className = "money-value";
    return;
  }

  const ev = entry.result.ev.decimal;
  const pounds = ev * bet;
  const rtp = (1 + ev) * 100;
  const sign = ev > 0 ? "+" : "";
  const poundSign = pounds > 0 ? "+" : "";

  els.moneyAction.textContent = entry.action;
  els.moneyEv.textContent = `${sign}${ev.toFixed(4)} u`;
  els.moneyPounds.textContent = `${poundSign}\u00A3${pounds.toFixed(2)}`;
  els.moneyRtp.textContent = `${rtp.toFixed(2)}%`;
  els.moneyEv.className = "money-value " + (ev >= 0 ? "pos" : "neg");
  els.moneyPounds.className = "money-value " + (pounds >= 0 ? "pos" : "neg");
}

async function fetchDealer(upcard, shoe) {
  const body = {
    upcard,
    decks: shoe.decks,
    hit_soft_17: els.rulesForm.hit_soft_17.checked,
    counts: countsPayload(shoe),
  };
  const res = await fetch("/api/dealer/probs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "dealer calc failed");
  return data;
}

async function fetchPlayerActions() {
  if (state.playerCards.length < 2) {
    state.lastActions = null;
    return;
  }
  const body = {
    player_cards: cardRanks(state.playerCards),
    upcard: state.dealerA.rank,
    decks: state.shoeA.decks,
    hit_soft_17: els.rulesForm.hit_soft_17.checked,
    counts: countsPayload(state.shoeA),
    rules: rulesPayload(),
  };
  const res = await fetch("/api/player/actions", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "player calc failed");
  state.lastActions = data.actions;
  const selected = data.actions.find((e) => e.action === state.selectedAction);
  if (!selected?.available) {
    state.selectedAction = data.actions.find((e) => e.available)?.action || "stand";
  }
}

let calcTimer = null;
function scheduleCalc() {
  clearTimeout(calcTimer);
  calcTimer = setTimeout(() => {
    calculateAll().catch((err) => {
      els.playerMeta.textContent = err.message;
      els.dealerMeta.textContent = err.message;
    });
  }, 120);
}

async function calculateAll() {
  updateRulesSummary();
  const dealerPromise = (async () => {
    state.lastDealer.a = await fetchDealer(state.dealerA.rank, state.shoeA);
    state.lastDealer.b = state.compare ? await fetchDealer(state.dealerB.rank, state.shoeB) : null;
  })();

  const playerPromise = fetchPlayerActions();
  await Promise.all([dealerPromise, playerPromise]);

  renderActionButtons(state.lastActions);
  renderPlayerOutcomes();
  renderDealerOutcomes();
  renderMoney();
}

function applyRulesFromServer(rules) {
  const f = els.rulesForm;
  f.hit_soft_17.checked = !!rules.hit_soft_17;
  f.double_after_split.checked = !!rules.double_after_split;
  f.surrender_allowed.checked = !!rules.surrender_allowed;
  f.split_aces_one_card.checked = !!rules.split_aces_one_card;
  f.blackjack_pays_3_to_2.checked = !!rules.blackjack_pays_3_to_2;
  f.max_splits.value = rules.max_splits ?? 4;
  state.shoeA = makeShoe(rules.decks ?? 6);
  state.shoeB = makeShoe(rules.decks ?? 6);
  els.decks.value = state.shoeA.decks;
  renderAllShoes();
}

async function loadRules() {
  try {
    const res = await fetch("/api/rules?name=default");
    if (!res.ok) throw new Error("load failed");
    applyRulesFromServer(await res.json());
  } catch {
    applyRulesFromServer({
      decks: 6,
      hit_soft_17: true,
      double_after_split: true,
      surrender_allowed: false,
      split_aces_one_card: true,
      blackjack_pays_3_to_2: true,
      max_splits: 4,
    });
  }
}

async function saveRules() {
  const body = {
    name: "default",
    decks: Number(els.decks.value) || state.shoeA.decks,
    hit_soft_17: els.rulesForm.hit_soft_17.checked,
    ...rulesPayload(),
  };
  try {
    const res = await fetch("/api/rules", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || "save failed");
    els.rulesStatus.textContent = "Saved.";
  } catch (err) {
    els.rulesStatus.textContent = err.message;
  }
}

function onDefaultDecksChange() {
  let d = Number(els.decks.value) || 1;
  d = Math.max(1, Math.min(20, Math.trunc(d)));
  els.decks.value = String(d);
  setShoeDecks("a", d);
  setShoeDecks("b", d);
  updateRulesSummary();
  scheduleCalc();
}

function onDealerDecksChange(which) {
  const ui = shoeEls(which);
  let d = Number(ui.decks.value) || 1;
  d = Math.max(1, Math.min(20, Math.trunc(d)));
  setShoeDecks(which, d);
  if (which === "a") updateRulesSummary();
  scheduleCalc();
}

function onCustomShoeToggle(which) {
  const shoe = getShoe(which);
  const ui = shoeEls(which);
  shoe.custom = ui.custom.checked;
  if (!shoe.custom) {
    shoe.counts = fullCounts(shoe.decks);
    renderShoeGrid(which);
  }
  scheduleCalc();
}

function onResetShoe(which) {
  const shoe = getShoe(which);
  shoe.counts = fullCounts(shoe.decks);
  shoe.custom = false;
  renderShoeGrid(which);
  scheduleCalc();
}

// Wire UI
els.rulesForm.addEventListener("submit", (e) => {
  e.preventDefault();
  saveRules();
});

buildAddGrid(els.playerGrid, (v) => {
  state.playerCards.push(makeCard(v));
  renderPlayerHand();
  scheduleCalc();
});
buildRadioGrid(els.dealerAGrid, state.dealerA.rank, (v) => {
  state.dealerA = makeCard(v);
  renderDealerCard("a");
  scheduleCalc();
});
buildRadioGrid(els.dealerBGrid, state.dealerB.rank, (v) => {
  state.dealerB = makeCard(v);
  renderDealerCard("b");
  scheduleCalc();
});

document.getElementById("undo-player").addEventListener("click", () => {
  state.playerCards.pop();
  renderPlayerHand();
  scheduleCalc();
});
document.getElementById("clear-player").addEventListener("click", () => {
  state.playerCards = [];
  renderPlayerHand();
  scheduleCalc();
});

els.compare.addEventListener("change", () => {
  state.compare = els.compare.checked;
  els.dealerBBlock.hidden = !state.compare;
  scheduleCalc();
});

els.decksA.addEventListener("change", () => onDealerDecksChange("a"));
els.decksB.addEventListener("change", () => onDealerDecksChange("b"));
els.customShoeA.addEventListener("change", () => onCustomShoeToggle("a"));
els.customShoeB.addEventListener("change", () => onCustomShoeToggle("b"));
els.resetShoeA.addEventListener("click", () => onResetShoe("a"));
els.resetShoeB.addEventListener("click", () => onResetShoe("b"));

els.decks.addEventListener("change", onDefaultDecksChange);

for (const input of els.rulesForm.querySelectorAll("input")) {
  if (input === els.decks) continue;
  input.addEventListener("change", () => {
    updateRulesSummary();
    scheduleCalc();
  });
}

els.bet.addEventListener("input", () => renderMoney());

await loadRules();
renderPlayerHand();
renderDealerCard("a");
renderDealerCard("b");
renderAllShoes();
updateRulesSummary();
await calculateAll();
