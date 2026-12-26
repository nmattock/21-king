(() => {
  const RULES_KEY = "21king.rules";
  const nativeFetch = window.fetch.bind(window);

  function jsonResponse(status, body) {
    return new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    });
  }

  function readStore() {
    try {
      return JSON.parse(localStorage.getItem(RULES_KEY) || "{}");
    } catch {
      return {};
    }
  }

  function writeStore(store) {
    localStorage.setItem(RULES_KEY, JSON.stringify(store));
  }

  const builtin = {
    default: {
      name: "default",
      decks: 6,
      hit_soft_17: true,
      double_after_split: true,
      surrender_allowed: false,
      split_aces_one_card: true,
      max_splits: 4,
      blackjack_pays_3_to_2: true,
    },
    "4d-s17-das": {
      name: "4d-s17-das",
      decks: 4,
      hit_soft_17: false,
      double_after_split: true,
      surrender_allowed: false,
      split_aces_one_card: true,
      max_splits: 4,
      blackjack_pays_3_to_2: true,
    },
  };

  function allRules() {
    return { ...builtin, ...readStore() };
  }

  async function loadChart(name) {
    const res = await nativeFetch(`/charts/${encodeURIComponent(name)}.json`);
    if (!res.ok) return null;
    return res.json();
  }

  async function hostedAPI(url, opts = {}) {
    const u = new URL(url, window.location.origin);
    const method = (opts.method || "GET").toUpperCase();
    const path = u.pathname;
    const bodyText = typeof opts.body === "string" ? opts.body : "";

    if (path === "/api/health") return jsonResponse(200, { status: "ok" });

    if (path === "/api/rules" && method === "GET") {
      const name = u.searchParams.get("name") || "default";
      const rules = allRules()[name];
      if (!rules) return jsonResponse(404, { error: "rules not found" });
      return jsonResponse(200, rules);
    }
    if (path === "/api/rules/list") {
      return jsonResponse(200, { rules: Object.values(allRules()) });
    }
    if (path === "/api/rules" && method === "PUT") {
      const body = JSON.parse(bodyText || "{}");
      if (!body.name) body.name = "default";
      const store = readStore();
      store[body.name] = body;
      writeStore(store);
      return jsonResponse(200, body);
    }

    if (path === "/api/strategy") {
      const name = u.searchParams.get("name") || "4d-s17-das";
      const chart = await loadChart(name);
      if (!chart) return jsonResponse(404, { error: "strategy chart not found" });
      return jsonResponse(200, chart);
    }
    if (path === "/api/strategy/list") {
      return jsonResponse(200, { charts: ["4d-s17-das", "default"] });
    }
    if (path === "/api/strategy/catalog") {
      const rulesets = [];
      for (const [name, rules] of Object.entries(allRules())) {
        const chart = await loadChart(name);
        rulesets.push({ name, rules, has_chart: !!chart });
      }
      rulesets.sort((a, b) => a.name.localeCompare(b.name));
      return jsonResponse(200, { rulesets });
    }
    if (path === "/api/strategy/jobs" && method === "GET") {
      return jsonResponse(404, { error: "job not found" });
    }
    if (path === "/api/strategy/jobs" && method === "POST") {
      return jsonResponse(400, {
        error: "Chart builds run on the local server. This hosted app includes the published charts.",
      });
    }

    if (!window.kingEngine) {
      return jsonResponse(503, { error: "calculator engine is still loading" });
    }
    const raw = window.kingEngine(path, method, bodyText);
    const parsed = JSON.parse(raw);
    return jsonResponse(parsed.status, parsed.body);
  }

  async function bootWasm() {
    if (window.kingEngine) return;
    await new Promise((resolve, reject) => {
      const s = document.createElement("script");
      s.src = "/wasm_exec.js";
      s.onload = resolve;
      s.onerror = () => reject(new Error("failed to load wasm runtime"));
      document.head.appendChild(s);
    });
    const go = new Go();
    const wasmRes = await nativeFetch("/king.wasm");
    let result;
    try {
      result = await WebAssembly.instantiateStreaming(wasmRes.clone(), go.importObject);
    } catch {
      const bytes = await wasmRes.arrayBuffer();
      result = await WebAssembly.instantiate(bytes, go.importObject);
    }
    go.run(result.instance);
    const start = Date.now();
    while (!window.kingEngine) {
      if (Date.now() - start > 8000) throw new Error("calculator engine failed to start");
      await new Promise((r) => setTimeout(r, 20));
    }
  }

  function applyHostedCopy() {
    document.body.classList.add("hosted");
    const hint = document.getElementById("strategy-save-hint");
    if (hint) {
      hint.textContent = "This hosted app includes the published charts. Rules you save stay in this browser.";
    }
    const summary = document.querySelector(".strategy-settings summary strong");
    if (summary) summary.textContent = "Published charts";
  }

  window.kingHostReady = (async () => {
    try {
      const wasm = await nativeFetch("/king.wasm", { method: "HEAD", cache: "no-store" });
      if (!wasm.ok) return;
    } catch {
      return;
    }
    window.fetch = (input, init) => {
      const url = typeof input === "string" ? input : input.url;
      if (url.startsWith("/api/") || url.includes("/api/")) {
        return hostedAPI(url, init || {});
      }
      return nativeFetch(input, init);
    };
    applyHostedCopy();
    await bootWasm();
  })();
})();
