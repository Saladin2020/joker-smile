async function softJSON(url, opts) {
  try {
    const r = await fetch(url, opts);
    const j = await r.json();
    return j;
  } catch (e) {
    return { ok: false, error: String(e) };
  }
}

function $(id) { return document.getElementById(id); }

/* —— i18n / theme / skeleton —— */
const I18N = {
  th: {
    act_title: "สถานะงานของ brain",
    metrics_aria: "สรุป",
    m_equity: "Equity", m_heat: "Heat", m_open: "Open", m_lab: "Lab", m_ea: "EA", m_hit: "Hit",
    tab_overview: "Overview", tab_mt4: "MT4 Feed", tab_positions: "Positions", tab_risk: "Risk",
    tab_lab: "Smile Lab",
    tab_charts: "Charts", tab_news: "News", tab_mcp: "MCP", tab_console: "Console",
    tab_journal: "Journal", tab_settings: "Settings",
    h_last_signal: "Last signal", h_smile_stats: "Smile stats", h_market: "Market",
    h_risk_portfolio: "พอร์ต (EA)", h_risk_entry: "เข้าไม้ / ขนาด", h_risk_gates: "Hard gates",
    h_risk_manage: "Manage + MLP",
    hint_click_pair: "คลิกคู่เงินเพื่อดูรายละเอียด",
    hint_mt4: "ค่าที่ EA ส่งกลับมาล่าสุด (market.json / status.json)",
    hint_positions: "แยกไม้จริงจาก MT4 กับไม้ Lab (เสมือน) — ปิดไม้จริงได้จากตาราง",
    h_pos_mt4: "MT4 · ไม้จริง",
    h_pos_lab: "Lab · ไม้ทดลอง (เสมือน)",
    btn_close: "Close",
    btn_close_all: "Close All",
    confirm_close: "ปิดไม้นี้?",
    confirm_close_all: "ปิดไม้จริงทั้งหมดของ Smile?",
    hint_risk: "พอร์ต · ขนาดไม้ · เกตเข้า · จัดการหลังเข้า · MLP adapt",
    hint_lab: "สุ่ม explore แยกต่อคู่เงิน → เก็บ factor → promote เฉพาะคู่+สภาพที่ผ่านเกต",
    hint_backtest: "ย้อนหลังจาก history.json (M5) → จำลอง buy/sell → episodes → เทรน MLP",
    hint_console: "ระบบกำลังทำอะไร — แถวล่าสุดอยู่ล่าง · อัปเดตอัตโนมัติ",
    btn_ping: "Ping EA", btn_test: "Test Buy (paper if on)",
    btn_backtest: "Backtest + Train MLP", btn_refresh: "Refresh", btn_live: "Live",
    filter_all: "ทั้งหมด",
    empty_data: "ไม่มีข้อมูล", empty_journal: "ยังไม่มี journal",
    theme_to_light: "โหมดสว่าง", theme_to_dark: "โหมดมืด",
  },
  en: {
    act_title: "Brain activity",
    metrics_aria: "Summary",
    m_equity: "Equity", m_heat: "Heat", m_open: "Open", m_lab: "Lab", m_ea: "EA", m_hit: "Hit",
    tab_overview: "Overview", tab_mt4: "MT4 Feed", tab_positions: "Positions", tab_risk: "Risk",
    tab_lab: "Smile Lab",
    tab_charts: "Charts", tab_news: "News", tab_mcp: "MCP", tab_console: "Console",
    tab_journal: "Journal", tab_settings: "Settings",
    h_last_signal: "Last signal", h_smile_stats: "Smile stats", h_market: "Market",
    h_risk_portfolio: "Portfolio (EA)", h_risk_entry: "Entry / sizing", h_risk_gates: "Hard gates",
    h_risk_manage: "Manage + MLP",
    hint_click_pair: "Click a pair for details",
    hint_mt4: "Latest values from the EA (market.json / status.json)",
    hint_positions: "Separate live MT4 orders from Lab (virtual) — close live from the table",
    h_pos_mt4: "MT4 · live",
    h_pos_lab: "Lab · virtual explore",
    btn_close: "Close",
    btn_close_all: "Close All",
    confirm_close: "Close this trade?",
    confirm_close_all: "Close all Smile live trades?",
    hint_risk: "Portfolio · size · entry gates · manage · MLP adapt",
    hint_lab: "Explore per pair → store factors → promote only pairs/regimes that pass gates",
    hint_backtest: "Replay history.json (M5) → simulate buy/sell → episodes → train MLP",
    hint_console: "What the system is doing — newest at bottom · live updates",
    btn_ping: "Ping EA", btn_test: "Test Buy (paper if on)",
    btn_backtest: "Backtest + Train MLP", btn_refresh: "Refresh", btn_live: "Live",
    filter_all: "All",
    empty_data: "No data", empty_journal: "No journal yet",
    theme_to_light: "Light mode", theme_to_dark: "Dark mode",
  },
};

let uiLang = localStorage.getItem("smile_lang") || "th";
let uiTheme = localStorage.getItem("smile_theme") || "dark";
const skelReady = new Set();
const skelShownAt = Object.create(null);

function t(key) {
  return (I18N[uiLang] && I18N[uiLang][key]) || (I18N.en[key]) || key;
}

function applyI18n() {
  document.documentElement.lang = uiLang;
  document.querySelectorAll("[data-i18n]").forEach((el) => {
    const key = el.getAttribute("data-i18n");
    if (key) el.textContent = t(key);
  });
  document.querySelectorAll("[data-i18n-title]").forEach((el) => {
    const key = el.getAttribute("data-i18n-title");
    if (key) el.title = t(key);
  });
  document.querySelectorAll("[data-i18n-aria]").forEach((el) => {
    const key = el.getAttribute("data-i18n-aria");
    if (key) el.setAttribute("aria-label", t(key));
  });
  const langBtn = $("btn-lang");
  if (langBtn) langBtn.textContent = uiLang.toUpperCase();
  const themeBtn = $("btn-theme");
  if (themeBtn) {
    themeBtn.innerHTML = uiTheme === "light"
      ? '<i class="fa-solid fa-sun"></i>'
      : '<i class="fa-solid fa-moon"></i>';
    themeBtn.title = uiTheme === "light" ? t("theme_to_dark") : t("theme_to_light");
  }
}

function applyTheme(theme) {
  uiTheme = theme === "light" ? "light" : "dark";
  document.documentElement.setAttribute("data-theme", uiTheme);
  document.documentElement.style.colorScheme = uiTheme;
  localStorage.setItem("smile_theme", uiTheme);
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) meta.content = uiTheme === "light" ? "#eef2f6" : "#0c1117";
  applyI18n();
}

function setLang(lang) {
  uiLang = lang === "en" ? "en" : "th";
  localStorage.setItem("smile_lang", uiLang);
  applyI18n();
}

const SKEL_HTML = `
  <div class="skel-grid skel-2">
    <div class="skel-card"><div class="skel-line w40"></div><div class="skel-line"></div><div class="skel-line w70"></div><div class="skel-line w55"></div></div>
    <div class="skel-card"><div class="skel-line w40"></div><div class="skel-line"></div><div class="skel-line w70"></div><div class="skel-line w55"></div></div>
  </div>
  <div class="skel-card mt"><div class="skel-line w30"></div><div class="skel-table"><div class="skel-line"></div><div class="skel-line"></div><div class="skel-line"></div><div class="skel-line"></div><div class="skel-line"></div></div></div>
  <div class="skel-card mt"><div class="skel-line w25"></div><div class="skel-block"></div></div>
`;

function mountSkeletons() {
  document.querySelectorAll(".tab-panel").forEach((panel) => {
    if (panel.querySelector(".skel-layer")) return;
    const body = document.createElement("div");
    body.className = "tab-body";
    while (panel.firstChild) body.appendChild(panel.firstChild);
    const skel = document.createElement("div");
    skel.className = "skel-layer";
    skel.setAttribute("aria-hidden", "true");
    skel.innerHTML = SKEL_HTML;
    panel.appendChild(skel);
    panel.appendChild(body);
    const tab = panel.getAttribute("data-panel");
    if (!skelReady.has(tab)) showSkel(tab);
  });
}

function showSkel(tab) {
  if (!tab) return;
  const panel = document.querySelector(`.tab-panel[data-panel="${tab}"]`);
  if (!panel) return;
  panel.classList.add("is-loading");
  skelShownAt[tab] = Date.now();
}

function clearSkel(tab, minMs = 480) {
  if (!tab) return;
  const panel = document.querySelector(`.tab-panel[data-panel="${tab}"]`);
  if (!panel) return;
  const started = skelShownAt[tab] || Date.now();
  const wait = Math.max(0, minMs - (Date.now() - started));
  const finish = () => {
    panel.classList.remove("is-loading");
    skelReady.add(tab);
  };
  if (wait > 0) setTimeout(finish, wait);
  else finish();
}

function fmt(n, d = 2) {
  if (n == null || Number.isNaN(Number(n))) return "—";
  return Number(n).toFixed(d);
}

function escapeHtml(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
  }[c]));
}

function sideBadge(side) {
  const s = String(side || "").toLowerCase();
  const cls = s === "buy" ? "pill-dec buy" : s === "sell" ? "pill-dec sell" : "pill-dec skip";
  return `<span class="${cls}">${escapeHtml(s || "—")}</span>`;
}

function emptyRow(cols, text) {
  return `<tr><td colspan="${cols}" class="dec-empty">${escapeHtml(text || t("empty_data"))}</td></tr>`;
}

function setRows(tbody, html) {
  if (tbody) tbody.innerHTML = html;
}

function renderKvRows(rows) {
  return rows
    .map(([k, v]) => `<tr><th>${escapeHtml(k)}</th><td>${v}</td></tr>`)
    .join("");
}

function midOf(tick) {
  if (!tick) return 0;
  const m = (Number(tick.bid) + Number(tick.ask)) / 2;
  return m > 0 ? m : Number(tick.bid) || 0;
}

function moveBps(side, entry, now) {
  if (!entry || !now) return 0;
  if (String(side).toLowerCase() === "buy") return ((now - entry) / entry) * 10000;
  return ((entry - now) / entry) * 10000;
}

function priceMap(market) {
  const map = {};
  (market?.symbols || []).forEach((s) => { map[s.symbol] = midOf(s); });
  return map;
}

function bindSymbolClicks(root) {
  root?.querySelectorAll("[data-symbol]").forEach((el) => {
    el.addEventListener("click", (ev) => {
      if (ev.target.closest("button")) return;
      openSymbolPopup(el.getAttribute("data-symbol"));
    });
  });
}

function activateTab(tab) {
  if (!tab) return;
  document.querySelectorAll("#main-tabs .tab").forEach((b) => {
    const on = b.getAttribute("data-tab") === tab;
    b.classList.toggle("active", on);
    b.setAttribute("aria-selected", on ? "true" : "false");
  });
  document.querySelectorAll("[data-panel]").forEach((p) => {
    const on = p.getAttribute("data-panel") === tab;
    p.classList.toggle("active", on);
    p.hidden = !on;
  });
  if (location.hash.replace(/^#/, "") !== tab) {
    history.replaceState(null, "", `#${tab}`);
  }
  if (tab === "charts") {
    if (!skelReady.has("charts")) showSkel("charts");
    Promise.resolve()
      .then(() => loadProfitCalendar(true))
      .then(() => loadCharts(true))
      .finally(() => clearSkel("charts"));
  }
  if (tab === "console") {
    if (!skelReady.has("console")) showSkel("console");
    Promise.resolve(refreshConsole(true)).finally(() => clearSkel("console"));
  }
}

document.querySelectorAll("#main-tabs .tab").forEach((btn) => {
  btn.addEventListener("click", () => activateTab(btn.getAttribute("data-tab")));
});

window.addEventListener("hashchange", () => {
  const tab = location.hash.replace(/^#/, "");
  if (tab) activateTab(tab);
});

function renderLastSignal(sig) {
  const s = sig || {};
  const explain = Array.isArray(s.explain) ? s.explain.filter(Boolean).join(" · ") : "";
  const rows = [
    ["Time", escapeHtml(s.ts || "—")],
    ["Action", sideBadge(s.action)],
    ["Symbol", s.symbol ? `<button type="button" class="linkish" data-symbol="${escapeHtml(s.symbol)}">${escapeHtml(s.symbol)}</button>` : "—"],
    ["Strategy", escapeHtml(s.strategy || "—")],
    ["Confidence", escapeHtml(s.confidence == null ? "—" : fmt(s.confidence, 2))],
    ["SL / TP", `${s.sl_points || 0} / ${s.tp_points || 0}`],
    ["Reasons", escapeHtml(s.reasons || "—")],
    ["Explain", escapeHtml(explain || "—")],
    ["Seq", escapeHtml(s.seq ?? "—")],
  ];
  setRows($("last-signal-body"), renderKvRows(rows));
  bindSymbolClicks($("last-signal-body"));
}

function renderSmileStats(smile, mlp) {
  const s = smile || {};
  const m = mlp || {};
  const rows = [
    ["Patterns", s.patterns ?? 0],
    ["Episodes", s.episodes ?? 0],
    ["Wins", s.wins ?? 0],
    ["Hit", s.hit == null ? "—" : `${(Number(s.hit) * 100).toFixed(0)}%`],
    ["Expect (bps)", fmt(s.expect_bps, 1)],
    ["Candidate", s.candidate ?? 0],
    ["Live", s.live ?? 0],
    ["MLP ready", m.ready ? "yes" : "no"],
    ["MLP arch", m.arch || "—"],
    ["MLP samples", m.samples ?? 0],
    ["MLP acc", m.acc == null ? "—" : `${(Number(m.acc) * 100).toFixed(0)}%`],
    ["MLP loss", m.loss == null ? "—" : fmt(m.loss, 3)],
  ];
  setRows(
    $("smile-stats-body"),
    rows.map(([k, v]) => `<tr><td>${escapeHtml(k)}</td><td class="mono">${escapeHtml(v)}</td></tr>`).join("")
  );
}

function renderMarket(market) {
  const body = $("market-body");
  const syms = market?.symbols || [];
  if (!syms.length) {
    setRows(body, emptyRow(10));
    return;
  }
  setRows(
    body,
    syms
      .map((m) => {
        const ret = Number(m.ret_m5);
        const retH1 = Number(m.ret_h1);
        const retCls = ret > 0 ? "profit-pos" : ret < 0 ? "profit-neg" : "";
        const h1Cls = retH1 > 0 ? "profit-pos" : retH1 < 0 ? "profit-neg" : "";
        return `<tr class="row-click" data-symbol="${escapeHtml(m.symbol)}" title="คลิกดูรายละเอียด">
          <td class="mono">${escapeHtml(m.symbol)}</td>
          <td class="mono">${fmt(m.bid, 5)}</td>
          <td class="mono">${escapeHtml(m.spread ?? "—")}</td>
          <td class="mono">${m.rsi ? fmt(m.rsi, 1) : "—"}</td>
          <td class="mono">${m.sto ? fmt(m.sto, 1) : "—"}</td>
          <td class="mono">${m.atr_bps ? fmt(m.atr_bps, 1) : "—"}</td>
          <td class="mono">${m.range_pos != null ? fmt(m.range_pos, 2) : "—"}</td>
          <td class="mono">${m.momentum ? fmt(m.momentum, 2) : "—"}</td>
          <td class="mono ${retCls}">${fmt(ret * 100, 3)}%</td>
          <td class="mono ${h1Cls}">${fmt(retH1 * 100, 3)}%</td>
        </tr>`;
      })
      .join("")
  );
  bindSymbolClicks(body);
}

function renderMt4Feed(st) {
  const m = st?.market || {};
  const eaState = st?.ea_state || m?.halted_daily;
  setRows($("mt4-status-body"), renderKvRows([
    ["State", escapeHtml(st?.ea_state || "—")],
    ["Message", escapeHtml(st?.ea_message || "—")],
    ["Market TS", escapeHtml(m.ts || "—")],
    ["Server time", escapeHtml(m.server_time ?? "—")],
    ["Halted daily", m.halted_daily ? "yes" : "no"],
    ["Paper mode", st?.paper_mode ? "yes" : "no"],
    ["IPC", escapeHtml(st?.ipc || "—")],
  ]));
  setRows($("mt4-account-body"), renderKvRows([
    ["Equity", fmt(m.equity ?? st?.equity, 2)],
    ["Balance", fmt(m.balance ?? st?.balance, 2)],
    ["Heat %", fmt(m.heat_pct ?? st?.heat_pct, 2) + "%"],
    ["Open trades (EA)", escapeHtml(m.open_trades ?? st?.open_trades ?? "—")],
    ["Lab open", escapeHtml(st?.lab_open ?? "—")],
    ["Symbols", escapeHtml((m.symbols || []).length)],
  ]));

  const body = $("mt4-symbols-body");
  const syms = m.symbols || [];
  if (!syms.length) {
    setRows(body, emptyRow(16, "ยังไม่ได้รับ market จาก MT4"));
    return;
  }
  setRows(
    body,
    syms.map((s) => {
      const ret = Number(s.ret_m5);
      const retCls = ret > 0 ? "profit-pos" : ret < 0 ? "profit-neg" : "";
      return `<tr class="row-click" data-symbol="${escapeHtml(s.symbol)}">
        <td class="mono">${escapeHtml(s.symbol)}</td>
        <td class="mono">${fmt(s.bid, 5)}</td>
        <td class="mono">${fmt(s.ask, 5)}</td>
        <td class="mono">${fmt(s.spread, 1)}</td>
        <td class="mono">${fmt(s.rsi, 1)}</td>
        <td class="mono">${fmt(s.sto, 1)}</td>
        <td class="mono">${fmt(s.macd_h, 6)}</td>
        <td class="mono">${fmt(s.atr, 6)}</td>
        <td class="mono">${fmt(s.atr_bps, 2)}</td>
        <td class="mono">${fmt(s.range_pos, 2)}</td>
        <td class="mono">${fmt(s.momentum, 2)}</td>
        <td class="mono ${retCls}">${fmt(ret * 100, 3)}%</td>
        <td class="mono">${fmt(Number(s.ret_h1) * 100, 3)}%</td>
        <td class="mono">${fmt(s.swap_long, 2)}</td>
        <td class="mono">${fmt(s.swap_short, 2)}</td>
        <td class="mono">${escapeHtml(s.trades ?? 0)}</td>
      </tr>`;
    }).join("")
  );
  bindSymbolClicks(body);
  void eaState;
}

function posStatus(move, tp, sl, age, maxHold, source) {
  if (source === "lab" || source === "explore") {
    if (tp > 0 && move >= tp * 0.85) return { label: "ใกล้เป้ากำไร", cls: "pill-dec buy" };
    if (sl > 0 && move <= -sl * 0.85) return { label: "ใกล้ตัดขาดทุน", cls: "pill-dec sell" };
    if (maxHold > 0 && age >= maxHold * 0.85) return { label: "ใกล้หมดเวลา", cls: "pill-dec skip" };
    return { label: source === "explore" ? "กำลังทดลอง" : "ถืออยู่ (lab)", cls: "pill-dec skip" };
  }
  if (move > 0) return { label: "กำไรค้าง", cls: "pill-dec buy" };
  if (move < 0) return { label: "ขาดทุนค้าง", cls: "pill-dec sell" };
  return { label: "ถืออยู่", cls: "pill-dec skip" };
}

function ageFromOpen(openTime) {
  const n = Number(openTime);
  if (!n) return "—";
  // EA may send unix seconds
  const ms = n > 1e12 ? n : n * 1000;
  const min = (Date.now() - ms) / 60000;
  if (!Number.isFinite(min) || min < 0) return "—";
  return `${fmt(min, 1)} น.`;
}

function renderPositions(st, lab) {
  const market = st?.market || {};
  const prices = priceMap(market);
  const mt4 = market.positions || [];
  const labOpen = lab?.open || [];

  const mt4Rows = mt4.map((p) => {
    const now = prices[p.symbol] || 0;
    const bps = moveBps(p.side, p.open_price, now);
    const pnlCls = Number(p.profit) >= 0 ? "profit-pos" : "profit-neg";
    const ticket = Number(p.ticket) || 0;
    const mfe = Number(p.mfe_bps) || 0;
    const mae = Number(p.mae_bps) || 0;
    return `<tr class="row-click" data-symbol="${escapeHtml(p.symbol)}">
      <td class="mono">${escapeHtml(p.symbol)}</td>
      <td>${sideBadge(p.side)}</td>
      <td class="mono">${fmt(p.lots, 2)}</td>
      <td class="mono">${fmt(p.open_price, 5)}</td>
      <td class="mono">${now ? fmt(now, 5) : "—"}</td>
      <td class="mono ${pnlCls}">${fmt(p.profit, 2)}</td>
      <td class="mono ${bps >= 0 ? "profit-pos" : "profit-neg"}">${fmt(bps, 1)}</td>
      <td class="mono profit-pos" title="t_mfe ${fmt(p.t_mfe_min, 1)}m">${mfe ? fmt(mfe, 1) : "—"}</td>
      <td class="mono profit-neg" title="t_mae ${fmt(p.t_mae_min, 1)}m">${mae ? fmt(mae, 1) : "—"}</td>
      <td class="mono">${ageFromOpen(p.open_time)}</td>
      <td class="mono">#${escapeHtml(ticket)}</td>
      <td>${escapeHtml(p.strategy || p.comment || "—")}</td>
      <td class="pos-actions">
        <button type="button" class="btn btn-sm btn-close" data-close-ticket="${ticket}" data-close-symbol="${escapeHtml(p.symbol)}">${escapeHtml(t("btn_close"))}</button>
      </td>
    </tr>`;
  });

  const labRows = labOpen.map((o) => {
    const now = prices[o.symbol] || 0;
    const bps = o.move_bps != null ? Number(o.move_bps) : moveBps(o.side, o.entry, now);
    const stt = posStatus(bps, o.tp_bps || 18, o.sl_bps || 14, o.age_min, o.max_hold || 90, o.explore ? "explore" : "lab");
    const mfe = Number(o.mfe_bps) || 0;
    const mae = Number(o.mae_bps) || 0;
    return `<tr class="row-click" data-symbol="${escapeHtml(o.symbol)}">
      <td class="mono">${escapeHtml(o.symbol)}</td>
      <td>${sideBadge(o.side)}</td>
      <td class="mono">${fmt(o.entry, 5)}</td>
      <td class="mono">${now ? fmt(now, 5) : "—"}</td>
      <td class="mono ${bps >= 0 ? "profit-pos" : "profit-neg"}">${fmt(bps, 1)}</td>
      <td class="mono profit-pos" title="t_mfe ${fmt(o.t_mfe_min, 1)}m">${mfe ? fmt(mfe, 1) : "—"}</td>
      <td class="mono profit-neg" title="t_mae ${fmt(o.t_mae_min, 1)}m">${mae ? fmt(mae, 1) : "—"}</td>
      <td class="mono">${fmt(o.age_min, 1)} น.</td>
      <td><span class="${stt.cls}">${stt.label}</span></td>
      <td class="mono">${escapeHtml(o.bucket || "—")}</td>
    </tr>`;
  });

  const sum = $("pos-summary");
  if (sum) {
    const livePnl = mt4.reduce((a, p) => a + (Number(p.profit) || 0), 0);
    sum.innerHTML = `
      <span class="lab-gate">MT4 ${mt4.length} ไม้</span>
      <span class="lab-gate">Lab ${labOpen.length} ไม้</span>
      <span class="lab-gate ${livePnl >= 0 ? "profit-pos" : "profit-neg"}">กำไรค้าง MT4 ${fmt(livePnl, 2)}</span>`;
  }

  const mt4Body = $("positions-mt4-body");
  const labBody = $("positions-lab-body");
  setRows(mt4Body, mt4Rows.length ? mt4Rows.join("") : emptyRow(13, "ไม่มีไม้จริงบน MT4"));
  setRows(labBody, labRows.length ? labRows.join("") : emptyRow(10, "ไม่มีไม้ Lab"));
  bindSymbolClicks(mt4Body);
  bindSymbolClicks(labBody);
  bindCloseButtons(mt4Body);

  const closeAll = $("btn-close-all");
  if (closeAll) closeAll.disabled = mt4.length === 0;
}

function bindCloseButtons(root) {
  root?.querySelectorAll("[data-close-ticket]").forEach((btn) => {
    btn.addEventListener("click", async (ev) => {
      ev.stopPropagation();
      const ticket = Number(btn.getAttribute("data-close-ticket"));
      const symbol = btn.getAttribute("data-close-symbol") || "";
      if (!ticket) return;
      const ok = await Swal.fire({
        title: t("confirm_close"),
        text: `${symbol} #${ticket}`,
        showCancelButton: true,
        confirmButtonText: t("btn_close"),
      });
      if (!ok.isConfirmed) return;
      const r = await softJSON(`/api/close-trade?confirm=1&ticket=${ticket}&symbol=${encodeURIComponent(symbol)}`);
      if (r?.error) Swal.fire("Close", r.error, "error");
      else {
        Swal.fire({ toast: true, position: "top-end", timer: 1200, showConfirmButton: false, icon: "success", title: `close #${ticket}` });
        refresh();
      }
    });
  });
}

async function closeAllLive() {
  const ok = await Swal.fire({
    title: t("confirm_close_all"),
    showCancelButton: true,
    confirmButtonText: t("btn_close_all"),
  });
  if (!ok.isConfirmed) return;
  const r = await softJSON("/api/close-all?confirm=1");
  if (r?.error) Swal.fire("Close All", r.error, "error");
  else {
    Swal.fire({ toast: true, position: "top-end", timer: 1400, showConfirmButton: false, icon: "success", title: "flatten sent" });
    refresh();
  }
}

function plainExplain(tick, feat, bucket, labOpen) {
  if (!tick) {
    return ["ยังไม่ได้รับราคาคู่นี้จาก MT4 — ตรวจว่า EA เปิดอยู่และสัญลักษณ์อยู่ในรายการ"];
  }
  const lines = [];
  const rsi = Number(tick.rsi);
  if (rsi >= 70) lines.push("RSI สูง (≥70) = ราคาวิ่งขึ้นแรงช่วงสั้น อาจเริ่มแพงชั่วคราว");
  else if (rsi <= 30) lines.push("RSI ต่ำ (≤30) = ราคาอ่อนแรงช่วงสั้น อาจเริ่มถูกชั่วคราว");
  else lines.push(`RSI อยู่กลางๆ (${fmt(rsi, 0)}) = ยังไม่สุดขั้ว`);

  const range = Number(tick.range_pos);
  if (range > 0.5) lines.push("ราคาอยู่ช่วงบนของวัน = ค่อนข้างแพงเมื่อเทียบกับวันนี้");
  else if (range < -0.5) lines.push("ราคาอยู่ช่วงล่างของวัน = ค่อนข้างถูกเมื่อเทียบกับวันนี้");
  else lines.push("ราคาอยู่กลางเรนจ์วันนี้ = ยังไม่สุดขอบวัน");

  const mom = Number(tick.momentum);
  if (mom > 0.6) lines.push("โมเมนตัมแรง = ตลาดขยับเร็วเมื่อเทียบกับ ATR");
  else if (mom < 0.25) lines.push("โมเมนตัมเบา = ตลาดค่อนข้างนิ่ง");
  else lines.push("โมเมนตัมปานกลาง");

  const spr = Number(tick.spread);
  if (spr > 20) lines.push("สเปรดกว้าง = ค่าผ่านทางแพง เข้าไม้ต้องระวัง");
  else lines.push(`สเปรด ${fmt(spr, 0)} จุด = ต้นทุนเข้าออกยังโอเค`);

  const ret = Number(tick.ret_m5) * 100;
  lines.push(`แท่ง M5 ล่าสุด ${ret >= 0 ? "บวก" : "ลบ"} ${fmt(Math.abs(ret), 3)}%`);

  if (bucket) lines.push(`รหัสสภาพตลาด (bucket) ของระบบ: ${bucket}`);
  if (labOpen?.length) {
    lines.push(`ตอนนี้ระบบมีไม้ทดลองบนคู่นี้ ${labOpen.length} ไม้ — ใช้เรียนว่าสภาพแบบนี้ควร buy หรือ sell`);
  } else {
    lines.push("ตอนนี้ยังไม่มีไม้ทดลองบนคู่นี้ — ถ้าระบบสุ่มเจอคู่นี้จะเปิดไม้ Lab เพื่อเก็บบทเรียน");
  }
  lines.push("สรุป: ตัวเลขเหล่านี้คือ “สภาพอากาศของตลาด” ที่ Brain ใช้จดจำเหตุการณ์ ไม่ใช่คำสั่งซื้อขายทันที");
  return lines;
}

let popupChart = null;

async function openSymbolPopup(symbol) {
  if (!symbol) return;
  const data = await softJSON("/api/symbol?symbol=" + encodeURIComponent(symbol));
  if (data?.error) {
    Swal.fire("คู่เงิน", data.error, "error");
    return;
  }
  const tick = data.tick || {};
  const lab = data.lab_open || [];
  const pos = data.positions || [];
  const closes = Array.isArray(data.closes) ? data.closes.slice(-120) : [];
  const rets = Array.isArray(data.returns) ? data.returns.slice(-120) : [];
  const series = closes.length
    ? closes
    : (() => {
        let px = midOf(tick) || 1;
        const out = [];
        for (let i = rets.length - 1; i >= 0; i--) {
          out.unshift(px);
          const r = rets[i];
          if (r > -0.99) px = px / (1 + r);
        }
        return out;
      })();

  const explain = plainExplain(tick, data.features, data.bucket, lab)
    .map((t) => `<li>${escapeHtml(t)}</li>`)
    .join("");

  const labHtml = lab.length
    ? `<table class="data"><thead><tr><th>Side</th><th>Entry</th><th>P/L bps</th><th>MFE</th><th>MAE</th><th>Age</th><th>Bucket</th></tr></thead><tbody>${
        lab.map((o) => `<tr>
          <td>${sideBadge(o.side)}</td>
          <td class="mono">${fmt(o.entry, 5)}</td>
          <td class="mono ${Number(o.move_bps) >= 0 ? "profit-pos" : "profit-neg"}">${fmt(o.move_bps, 1)}</td>
          <td class="mono profit-pos">${Number(o.mfe_bps) ? fmt(o.mfe_bps, 1) : "—"}</td>
          <td class="mono profit-neg">${Number(o.mae_bps) ? fmt(o.mae_bps, 1) : "—"}</td>
          <td class="mono">${fmt(o.age_min, 1)} น.</td>
          <td class="mono">${escapeHtml(o.bucket)}</td>
        </tr>`).join("")
      }</tbody></table>`
    : `<p class="hint">ไม่มีไม้ Lab บนคู่นี้</p>`;

  const posHtml = pos.length
    ? `<table class="data"><thead><tr><th>Ticket</th><th>Side</th><th>Lots</th><th>Entry</th><th>Profit</th><th>MFE</th><th>MAE</th></tr></thead><tbody>${
        pos.map((p) => `<tr>
          <td class="mono">${escapeHtml(p.ticket)}</td>
          <td>${sideBadge(p.side)}</td>
          <td class="mono">${fmt(p.lots, 2)}</td>
          <td class="mono">${fmt(p.open_price, 5)}</td>
          <td class="mono ${Number(p.profit) >= 0 ? "profit-pos" : "profit-neg"}">${fmt(p.profit, 2)}</td>
          <td class="mono profit-pos">${Number(p.mfe_bps) ? fmt(p.mfe_bps, 1) : "—"}</td>
          <td class="mono profit-neg">${Number(p.mae_bps) ? fmt(p.mae_bps, 1) : "—"}</td>
        </tr>`).join("")
      }</tbody></table>`
    : `<p class="hint">ไม่มีออเดอร์จริงจาก MT4 บนคู่นี้</p>`;

  const html = `
    <div class="sym-popup">
      <div class="sym-kpis">
        <div><span>Bid</span><strong>${fmt(tick.bid, 5)}</strong></div>
        <div><span>Ask</span><strong>${fmt(tick.ask, 5)}</strong></div>
        <div><span>Spread</span><strong>${fmt(tick.spread, 1)}</strong></div>
        <div><span>RSI</span><strong>${fmt(tick.rsi, 1)}</strong></div>
        <div><span>Sto</span><strong>${fmt(tick.sto, 1)}</strong></div>
        <div><span>ATR bps</span><strong>${fmt(tick.atr_bps, 1)}</strong></div>
      </div>
      <div class="chart-box chart-box-lg"><canvas id="sym-chart"></canvas></div>
      <h4>อธิบายแบบเข้าใจง่าย</h4>
      <ul class="sym-explain">${explain}</ul>
      <h4>การทำงานของระบบบนคู่นี้</h4>
      <ol class="sym-explain">
        <li>MT4 ส่งราคาและอินดิเคเตอร์มาให้ Brain ทุกไม่กี่วินาที</li>
        <li>Brain แปลงเป็นรหัสสภาพตลาด (bucket) แล้วเทียบกับแพทเทิร์นที่เคยเรียน</li>
        <li>โหมด Lab = ทดลองสุ่มเข้าไม้เสมือน เพื่อเก็บบทเรียน (ไม่จำเป็นต้องเป็นออเดอร์จริง)</li>
        <li>ถ้าแพทเทิร์นผ่านเกณฑ์ promote ถึงจะใช้เป็นสัญญาณ live</li>
      </ol>
      <h4>ไม้ Lab</h4>${labHtml}
      <h4>ไม้ MT4</h4>${posHtml}
      <p class="hint">อัปเดตล่าสุดจากตลาด: ${escapeHtml(data.market_ts || "—")} · EA: ${escapeHtml(data.ea?.state || "—")} ${escapeHtml(data.ea?.message || "")}</p>
    </div>`;

  await Swal.fire({
    title: symbol,
    html,
    width: Math.min(920, window.innerWidth - 24),
    confirmButtonText: "ปิด",
    customClass: { popup: "joker-swal joker-swal-lab" },
    didOpen: () => {
      const canvas = document.getElementById("sym-chart");
      if (!canvas || typeof Chart === "undefined") return;
      if (popupChart) {
        popupChart.destroy();
        popupChart = null;
      }
      const labels = series.map((_, i) => i + 1);
      popupChart = new Chart(canvas, {
        type: "line",
        data: {
          labels,
          datasets: [{
            label: "ราคา (M5)",
            data: series,
            borderColor: "#5ec8ff",
            backgroundColor: "rgba(94,200,255,0.12)",
            fill: true,
            tension: 0.25,
            pointRadius: 0,
            borderWidth: 2,
          }],
        },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          plugins: { legend: { display: false } },
          scales: {
            x: { ticks: { color: "#8b9aab", maxTicksLimit: 8 }, grid: { color: "#1c2630" } },
            y: { ticks: { color: "#8b9aab" }, grid: { color: "#1c2630" } },
          },
        },
      });
    },
    willClose: () => {
      if (popupChart) {
        popupChart.destroy();
        popupChart = null;
      }
    },
  });
}

async function refresh() {
  const h = await softJSON("/api/health");
  const strip = $("metrics-strip");
  if (strip?.classList.contains("is-loading")) {
    const shown = Number(strip.dataset.skelAt || Date.now());
    const wait = Math.max(0, 420 - (Date.now() - shown));
    const clearStrip = () => strip.classList.remove("is-loading");
    if (wait > 0) setTimeout(clearStrip, wait);
    else clearStrip();
  }

  const pill = $("health");
  if (h?.ok) {
    pill.innerHTML = `<i class="fa-solid fa-heart-pulse"></i> ${h.paper_mode ? "paper" : "live"}`;
    pill.className = "pill ok";
  } else {
    pill.innerHTML = `<i class="fa-solid fa-triangle-exclamation"></i> down`;
    pill.className = "pill bad";
  }

  $("equity").textContent = fmt(h?.equity, 2);
  $("heat").textContent = fmt(h?.heat_pct, 2) + "%";
  $("open").textContent = h?.open_trades ?? "—";
  $("lab-open").textContent = h?.lab_open ?? "—";
  $("ea-state").textContent = h?.ea_state || "—";
  const hit = h?.smile?.hit;
  $("smile-hit").textContent = hit == null ? "—" : (hit * 100).toFixed(0) + "%";

  const act = h?.activity || {};
  $("act-label").textContent = act.label || "—";
  $("act-detail").textContent = act.detail || "";
  $("act-light").className = "act-light " + (act.light || "");
  $("note").textContent = h?.note || "";

  renderSmileStats(h?.smile, h?.mlp);

  const st = await softJSON("/api/status");
  renderLastSignal(st?.last_signal);
  renderMarket(st?.market);
  renderMt4Feed(st);

  const lab = await refreshLab(st);
  renderPositions(st, lab);
  renderMcpBoard(st, lab, h?.mlp);
  renderRiskBoard(h, st);
  await refreshNews(h?.news);
  await refreshJournal();
  const active = document.querySelector("#main-tabs .tab.active")?.getAttribute("data-tab");
  if (active === "console") await refreshConsole(false);
  if (active === "charts") {
    await loadProfitCalendar(false);
    await loadCharts(false);
  }
  ["overview", "mt4", "positions", "risk", "lab", "news", "mcp", "journal", "settings"].forEach(clearSkel);
  if (active === "console") clearSkel("console");
  if (active === "charts") clearSkel("charts");
}

let calYear = new Date().getFullYear();
let calMonth = new Date().getMonth() + 1;
let calLoading = false;
let chartsLoading = false;
const chartObjs = {};

function signedMoney(n) {
  const v = Number(n) || 0;
  const s = v.toFixed(2);
  return v > 0 ? `+${s}` : s;
}

function pnlBarColors(vals) {
  return (vals || []).map((v) =>
    Number(v) >= 0 ? "rgba(91,214,123,0.75)" : "rgba(255,107,107,0.75)"
  );
}

function upsertChart(id, cfg) {
  const el = document.getElementById(id);
  if (!el || typeof Chart === "undefined") return;
  if (chartObjs[id]) {
    chartObjs[id].data = cfg.data;
    chartObjs[id].options = { ...chartObjs[id].options, ...cfg.options };
    chartObjs[id].update("none");
    return;
  }
  chartObjs[id] = new Chart(el, cfg);
}

async function loadProfitCalendar(force) {
  if (calLoading && !force) return;
  calLoading = true;
  const r = await softJSON(`/api/calendar?year=${calYear}&month=${calMonth}`);
  calLoading = false;
  if (!r?.ok) {
    if ($("cal-month-label")) $("cal-month-label").textContent = "ปฏิทินไม่พร้อม";
    return;
  }
  renderProfitCalendar(r);
}

function renderProfitCalendar(data) {
  if (!data || !data.ok) return;
  calYear = data.year || calYear;
  calMonth = data.month || calMonth;
  if ($("cal-month-label")) $("cal-month-label").textContent = data.label || `${calMonth}/${calYear}`;
  if ($("cal-month-caption")) $("cal-month-caption").textContent = (data.label_en || data.label || "เดือนนี้").toUpperCase();

  const mp = Number(data.month_profit) || 0;
  const mpEl = $("cal-month-profit");
  if (mpEl) {
    mpEl.textContent = signedMoney(mp);
    mpEl.className = "cal-stat-big " + (mp > 0 ? "profit-pos" : mp < 0 ? "profit-neg" : "");
  }
  if ($("cal-month-meta")) {
    $("cal-month-meta").textContent =
      `${data.profit_days || 0} จาก ${data.active_days || 0} วันที่เทรดกำไร · ${data.month_trades || 0} ไม้`;
  }

  const tp = Number(data.today_profit) || 0;
  const todayEl = $("cal-today");
  if (todayEl) {
    todayEl.textContent = signedMoney(tp);
    todayEl.className = tp > 0 ? "profit-pos" : tp < 0 ? "profit-neg" : "";
  }
  if ($("cal-today-meta")) $("cal-today-meta").textContent = `${data.today_trades || 0} trades`;

  const op = Number(data.open_result) || 0;
  const openEl = $("cal-open");
  if (openEl) {
    openEl.textContent = signedMoney(op);
    openEl.className = op > 0 ? "profit-pos" : op < 0 ? "profit-neg" : "";
  }
  if ($("cal-open-meta")) $("cal-open-meta").textContent = `${data.open_trades || 0} open`;

  const best = Number(data.best_day) || 0;
  const worst = Number(data.worst_day) || 0;
  if ($("cal-best")) $("cal-best").textContent = signedMoney(best);
  if ($("cal-worst")) $("cal-worst").textContent = signedMoney(worst);
  if ($("cal-summary")) {
    $("cal-summary").textContent =
      `${signedMoney(mp)} · ${data.profit_days || 0}/${data.active_days || 0} วันกำไร · best ${signedMoney(best)} · worst ${signedMoney(worst)}` +
      (data.scope_th ? ` · ${data.scope_th}` : "");
  }

  const grid = $("cal-grid");
  if (!grid) return;
  const headers = data.weekday_headers || ["จ", "อ", "พ", "พฤ", "ศ", "ส", "อา"];
  let html = headers.map((h) => `<div class="cal-head">${escapeHtml(h)}</div>`).join("");
  html += `<div class="cal-head week">สัปดาห์</div>`;
  const cells = data.cells || [];
  const weeks = data.weeks || [];
  let weekIdx = 0;
  let col = 0;
  cells.forEach((c) => {
    if (c.empty) {
      html += `<div class="cal-cell empty"></div>`;
    } else {
      const profit = Number(c.profit) || 0;
      const trades = Number(c.trades) || 0;
      let cls = "cal-cell";
      if (trades > 0) cls += profit >= 0 ? " profit" : " loss";
      if (c.today) cls += " today";
      const amt = trades > 0 ? signedMoney(profit) : "";
      const tr = trades > 0 ? `${trades} trades` : c.today ? "today" : "";
      html += `<div class="${cls}" title="${escapeHtml(c.date || "")}">
        <span class="dow">${c.day}${c.today ? " · วันนี้" : ""}</span>
        <span class="amt">${amt}</span>
        <span class="tr">${tr}</span>
      </div>`;
    }
    col++;
    if (col === 7) {
      const w = weeks[weekIdx] || {};
      const wp = Number(w.profit) || 0;
      const wt = Number(w.trades) || 0;
      const wcls = wt > 0 ? (wp >= 0 ? "profit-pos" : "profit-neg") : "";
      html += `<div class="cal-week">
        <span class="amt ${wcls}">${wt ? signedMoney(wp) : "—"}</span>
        <span class="tr">${wt ? wt + " trades" : "ว่าง"}</span>
      </div>`;
      weekIdx++;
      col = 0;
    }
  });
  grid.innerHTML = html;
}

function shiftCalendar(deltaMonths) {
  calMonth += deltaMonths;
  while (calMonth < 1) { calMonth += 12; calYear -= 1; }
  while (calMonth > 12) { calMonth -= 12; calYear += 1; }
  loadProfitCalendar(true);
}

async function loadCharts(force) {
  if (chartsLoading && !force) return;
  chartsLoading = true;
  const data = await softJSON("/api/charts");
  chartsLoading = false;
  renderCharts(data);
}

function fmtMin(m) {
  const v = Number(m) || 0;
  if (v <= 0) return "—";
  if (v < 60) return `${v.toFixed(1)}m`;
  return `${(v / 60).toFixed(1)}h`;
}

function renderHoldStats(hs, ex) {
  const grid = $("hold-stats-grid");
  if (!grid) return;
  const h = hs || {};
  const e = ex || {};
  const cards = [
    ["ถือเฉลี่ย", fmtMin(h.avg_hold_min), `${h.n || 0} ไม้`],
    ["ถือมัธยฐาน", fmtMin(h.median_hold_min), `ถี่สุด ${h.most_common_bucket || "—"} (${h.most_common_count || 0})`],
    ["นานสุด / สั้นสุด", `${fmtMin(h.longest_hold_min)} / ${fmtMin(h.shortest_hold_min)}`, "ทุกไม้"],
    ["กำไรสูงสุดถือ", fmtMin(h.best_win_hold_min), signedMoney(h.best_win_profit || 0)],
    ["ขาดทุนสุดถือ", fmtMin(h.worst_loss_hold_min), signedMoney(h.worst_loss_profit || 0)],
    ["ถือเฉลี่ยตอนชนะ", fmtMin(h.avg_win_hold_min), "win holds"],
    ["ถือเฉลี่ยตอนแพ้", fmtMin(h.avg_loss_hold_min), "loss holds"],
    ["ออกเร็ว <5ม", String(h.fast_exit_count || 0), signedMoney(h.fast_exit_pnl || 0)],
    ["MFE เฉลี่ย", e.with_excursion ? `${fmt(e.avg_mfe_bps, 1)} bps` : "—", `n=${e.with_excursion || 0}`],
    ["MAE เฉลี่ย", e.with_excursion ? `${fmt(e.avg_mae_bps, 1)} bps` : "—", `max ${fmt(e.max_mae_bps, 1)}`],
    ["Giveback", e.with_excursion ? `${(Number(e.avg_giveback || 0) * 100).toFixed(0)}%` : "—", "MFE แล้วคืน"],
    ["MFE สูงสุด", e.max_mfe_bps ? `${fmt(e.max_mfe_bps, 1)} bps` : "—", "peak favor"],
  ];
  grid.innerHTML = cards
    .map(([label, strong, meta]) => `<div class="cal-mini"><span>${escapeHtml(label)}</span><strong>${escapeHtml(strong)}</strong><em>${escapeHtml(meta)}</em></div>`)
    .join("");
}

function renderSymbolRank(rank) {
  const body = $("symbol-rank-body");
  if (!body) return;
  const rows = rank || [];
  if (!rows.length) {
    setRows(body, emptyRow(8, "ยังไม่มีไม้ปิด — รอผลเทรด"));
    return;
  }
  setRows(
    body,
    rows
      .map((r, i) => {
        const p = Number(r.profit) || 0;
        const cls = p > 0 ? "profit-pos" : p < 0 ? "profit-neg" : "";
        return `<tr>
          <td class="mono">${i + 1}</td>
          <td class="mono">${escapeHtml(r.symbol)}</td>
          <td class="mono ${cls}">${signedMoney(p)}</td>
          <td class="mono">${r.trades ?? 0}</td>
          <td class="mono">${r.hit == null ? "—" : `${(Number(r.hit) * 100).toFixed(0)}%`}</td>
          <td class="mono">${fmtMin(r.avg_hold_min)}</td>
          <td class="mono profit-pos">${signedMoney(r.best_trade)}</td>
          <td class="mono profit-neg">${signedMoney(r.worst_trade)}</td>
        </tr>`;
      })
      .join("")
  );
}

function renderCharts(data) {
  const hint = $("charts-hint");
  if (!data) return;
  if (!data.ok && data.note && hint) hint.textContent = data.note;
  else if (hint) {
    const nSym = (data.symbol_rank || []).length;
    const exN = data.excursion_stats?.with_excursion || 0;
    hint.textContent = `เทรดจริง smile_live เท่านั้น · pairs ${nSym} · hold n=${data.hold_stats?.n || 0} · excursion n=${exN}`;
  }

  renderHoldStats(data.hold_stats, data.excursion_stats);
  renderSymbolRank(data.symbol_rank);

  const sym = data.symbol_pnl || {};
  upsertChart("chart-symbol", {
    type: "bar",
    data: {
      labels: sym.labels || [],
      datasets: [{ label: "Profit", data: sym.values || [], backgroundColor: pnlBarColors(sym.values) }],
    },
    options: {
      indexAxis: "y",
      responsive: true,
      maintainAspectRatio: false,
      plugins: { legend: { display: false } },
      scales: {
        x: { ticks: { color: "#6b7c76" } },
        y: { ticks: { color: "#9fb0a8", font: { size: 11 } } },
      },
    },
  });

  const live = data.live_equity || {};
  const liveLabs = live.labels || [];
  const curD = live.current_delta;
  const liveTitle = $("chart-live-eq-title");
  if (liveTitle) {
    liveTitle.textContent = curD == null
      ? "Equity vs Balance"
      : `Equity vs Balance · ลอยตัว ${Number(curD) >= 0 ? "+" : ""}${fmt(curD, 2)}`;
  }
  upsertChart("chart-live-equity", {
    type: "line",
    data: {
      labels: liveLabs,
      datasets: [
        { label: "Equity", data: live.equity || [], borderColor: "#5bd67b", tension: 0.2, pointRadius: 0, borderWidth: 2 },
        { label: "Balance", data: live.balance || [], borderColor: "#7aa2ff", tension: 0.2, pointRadius: 0, borderWidth: 2 },
      ],
    },
    options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { labels: { color: "#9fb0a8" } } }, scales: { x: { ticks: { color: "#6b7c76", maxTicksLimit: 8 } }, y: { ticks: { color: "#6b7c76" } } } },
  });

  const eq = data.equity_curve || [];
  const peak = data.equity_peak || [];
  upsertChart("chart-equity", {
    type: "line",
    data: {
      labels: eq.map((_, i) => String(i)),
      datasets: [
        { label: "Equity", data: eq, borderColor: "#5bd67b", pointRadius: 0, borderWidth: 2, tension: 0.15 },
        { label: "Peak", data: peak, borderColor: "#f0c14b", pointRadius: 0, borderWidth: 1, borderDash: [4, 4] },
      ],
    },
    options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { display: false } }, scales: { x: { display: false }, y: { ticks: { color: "#6b7c76" } } } },
  });

  upsertChart("chart-drawdown", {
    type: "line",
    data: {
      labels: (data.drawdown || []).map((_, i) => String(i)),
      datasets: [{ label: "DD%", data: data.drawdown || [], borderColor: "#ff6b6b", backgroundColor: "rgba(255,107,107,0.15)", fill: true, pointRadius: 0, borderWidth: 1.5 }],
    },
    options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { display: false } }, scales: { x: { display: false }, y: { ticks: { color: "#6b7c76" } } } },
  });

  const daily = data.daily_pnl || {};
  upsertChart("chart-daily", {
    type: "bar",
    data: {
      labels: daily.labels || [],
      datasets: [{ label: "PnL", data: daily.values || [], backgroundColor: pnlBarColors(daily.values) }],
    },
    options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { display: false } }, scales: { x: { ticks: { color: "#6b7c76", maxTicksLimit: 8 } }, y: { ticks: { color: "#6b7c76" } } } },
  });

  const strat = data.strategy_pnl || {};
  upsertChart("chart-strategy", {
    type: "bar",
    data: {
      labels: strat.labels || [],
      datasets: [{ label: "PnL", data: strat.values || [], backgroundColor: pnlBarColors(strat.values) }],
    },
    options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { display: false } }, scales: { x: { ticks: { color: "#6b7c76" } }, y: { ticks: { color: "#6b7c76" } } } },
  });

  const hb = data.hold_buckets || {};
  upsertChart("chart-hold-buckets", {
    type: "bar",
    data: {
      labels: hb.labels || [],
      datasets: [{ label: "count", data: hb.values || [], backgroundColor: "rgba(122,162,255,0.75)" }],
    },
    options: { responsive: true, maintainAspectRatio: false, plugins: { legend: { display: false } }, scales: { x: { ticks: { color: "#6b7c76" } }, y: { ticks: { color: "#6b7c76" }, beginAtZero: true } } },
  });

  const hold = data.hold_scatter || [];
  upsertChart("chart-hold", {
    type: "scatter",
    data: {
      datasets: [{
        label: "trades",
        data: hold.map((h) => ({ x: Number(h.hold_min) || 0, y: Number(h.profit) || 0 })),
        backgroundColor: hold.map((h) => (Number(h.profit) >= 0 ? "rgba(91,214,123,0.7)" : "rgba(255,107,107,0.7)")),
      }],
    },
    options: {
      responsive: true, maintainAspectRatio: false,
      plugins: { legend: { display: false } },
      scales: {
        x: { title: { display: true, text: "hold min", color: "#6b7c76" }, ticks: { color: "#6b7c76" } },
        y: { title: { display: true, text: "profit", color: "#6b7c76" }, ticks: { color: "#6b7c76" } },
      },
    },
  });

  const exc = data.excursion_scatter || [];
  const liveExc = hold.filter((h) => Number(h.mfe_bps) > 0 || Number(h.mae_bps) > 0);
  const mfePts = exc.length
    ? exc.map((p) => ({ x: Number(p.mfe_bps) || 0, y: Number(p.profit_bps) || 0, win: !!p.win }))
    : liveExc.map((p) => ({ x: Number(p.mfe_bps) || 0, y: Number(p.profit) || 0, win: Number(p.profit) >= 0 }));
  const maePts = exc.length
    ? exc.map((p) => ({ x: Number(p.mae_bps) || 0, y: Number(p.profit_bps) || 0, win: !!p.win }))
    : liveExc.map((p) => ({ x: Number(p.mae_bps) || 0, y: Number(p.profit) || 0, win: Number(p.profit) >= 0 }));
  const mfeMaePts = exc.length
    ? exc.map((p) => ({ x: Number(p.mae_bps) || 0, y: Number(p.mfe_bps) || 0, win: !!p.win }))
    : liveExc.map((p) => ({ x: Number(p.mae_bps) || 0, y: Number(p.mfe_bps) || 0, win: Number(p.profit) >= 0 }));

  const scatterOpts = (xTitle, yTitle) => ({
    responsive: true, maintainAspectRatio: false,
    plugins: { legend: { display: false } },
    scales: {
      x: { title: { display: true, text: xTitle, color: "#6b7c76" }, ticks: { color: "#6b7c76" } },
      y: { title: { display: true, text: yTitle, color: "#6b7c76" }, ticks: { color: "#6b7c76" } },
    },
  });
  const winColors = (pts) => pts.map((p) => (p.win ? "rgba(91,214,123,0.75)" : "rgba(255,107,107,0.75)"));

  upsertChart("chart-mfe", {
    type: "scatter",
    data: { datasets: [{ label: "mfe", data: mfePts, backgroundColor: winColors(mfePts) }] },
    options: scatterOpts("MFE bps", "profit bps"),
  });
  upsertChart("chart-mae", {
    type: "scatter",
    data: { datasets: [{ label: "mae", data: maePts, backgroundColor: winColors(maePts) }] },
    options: scatterOpts("MAE bps", "profit bps"),
  });
  upsertChart("chart-mfe-mae", {
    type: "scatter",
    data: { datasets: [{ label: "exc", data: mfeMaePts, backgroundColor: winColors(mfeMaePts) }] },
    options: scatterOpts("MAE bps", "MFE bps"),
  });
}

function impactPill(impact) {
  const s = String(impact || "").toLowerCase();
  const cls = s === "high" ? "pill-dec sell" : s === "medium" ? "pill-dec skip" : "pill-dec buy";
  return `<span class="${cls}">${escapeHtml(s || "—")}</span>`;
}

async function refreshNews(newsMeta) {
  const n = await softJSON("/api/news");
  const events = n?.events || [];
  $("news-total").textContent = n?.total ?? newsMeta?.events ?? "—";
  $("news-showing").textContent = n?.showing ?? events.length ?? "—";
  $("news-high").textContent = n?.high_near_1h ?? "—";
  $("news-veto").textContent = newsMeta?.hard_veto === false ? "off" : (newsMeta?.news_veto != null ? fmt(newsMeta.news_veto, 2) : "—");
  $("news-meta").textContent = n?.path
    ? `file: ${n.path} · feed: ${n.feed || "—"} · updated ${n.updated_at || "—"}`
    : (n?.error ? String(n.error) : "ยังไม่มีปฏิทิน — กดดึงข่าวใหม่");
  const body = $("news-body");
  if (!events.length) {
    setRows(body, emptyRow(8, "ไม่มีข่าวในช่วงนี้ / ยังไม่ได้ดึงปฏิทิน"));
    return;
  }
  setRows(
    body,
    events
      .map((e) => {
        const mins = Number(e.minutes);
        const near = Number(e.near || 0);
        const nearCls = near >= 0.5 ? "profit-neg" : near > 0 ? "profit-pos" : "";
        const delta = Number.isFinite(mins)
          ? (mins >= 0 ? `+${mins.toFixed(0)}` : mins.toFixed(0))
          : "—";
        return `<tr>
          <td class="mono">${escapeHtml(e.time || "—")}</td>
          <td class="mono">${escapeHtml(delta)}</td>
          <td class="mono">${escapeHtml(e.currency || "—")}</td>
          <td>${impactPill(e.impact)}</td>
          <td>${escapeHtml(e.title || "—")}</td>
          <td class="mono">${escapeHtml(e.forecast || "—")}</td>
          <td class="mono">${escapeHtml(e.previous || "—")}</td>
          <td class="mono ${nearCls}">${near > 0 ? fmt(near, 2) : "—"}</td>
        </tr>`;
      })
      .join("")
  );
}

function riskBar(pct, max) {
  const m = Number(max) > 0 ? Number(max) : 100;
  const p = Math.max(0, Math.min(100, (Number(pct) / m) * 100));
  let cls = "ok";
  if (p >= 85) cls = "bad";
  else if (p >= 60) cls = "warn";
  return `<div class="risk-bar"><span class="risk-bar-fill ${cls}" style="width:${p.toFixed(0)}%"></span></div>`;
}

function onOff(v) {
  return v
    ? `<span class="pill-dec buy">on</span>`
    : `<span class="pill-dec skip">off</span>`;
}

function renderRiskBoard(h, st) {
  const s = st?.settings || {};
  const market = st?.market || {};
  const mlp = h?.mlp || st?.mlp || {};
  const heat = Number(h?.heat_pct ?? market.heat_pct ?? 0);
  const heatMax = Number(s.ea_max_heat_pct ?? 5);
  const open = Number(h?.open_trades ?? market.open_trades ?? 0);
  const liveMax = Number(s.smile_live_max_open ?? 3);
  const paper = !!h?.paper_mode || !!s.paper_mode;
  const halted = !!market.halted_daily || String(h?.ea_state || "").includes("halt");

  const gauges = $("risk-gauges");
  if (gauges) {
    gauges.innerHTML = `
      <div class="risk-gauge">
        <span class="rg-label">Heat</span>
        <strong>${fmt(heat, 2)}% <span class="rg-max">/ ${fmt(heatMax, 1)}%</span></strong>
        ${riskBar(heat, heatMax)}
      </div>
      <div class="risk-gauge">
        <span class="rg-label">Open / live max</span>
        <strong>${open} <span class="rg-max">/ ${liveMax}</span></strong>
        ${riskBar(open, liveMax)}
      </div>
      <div class="risk-gauge">
        <span class="rg-label">Mode</span>
        <strong>${paper ? "paper" : "live"} · ${halted ? "HALT" : (h?.ea_state || "—")}</strong>
        <div class="risk-mode ${paper ? "paper" : "live"} ${halted ? "halt" : ""}"></div>
      </div>
      <div class="risk-gauge">
        <span class="rg-label">Risk / trade</span>
        <strong>${fmt(s.ea_risk_percent, 2)}% × ${fmt(s.smile_risk_scale, 2)}</strong>
        <span class="rg-sub">≈ ${fmt(Number(s.ea_risk_percent || 0) * Number(s.smile_risk_scale || 1), 2)}% equity effective</span>
      </div>`;
  }

  setRows($("risk-portfolio-body"), renderKvRows([
    ["Paper mode", onOff(paper)],
    ["Allow trading", onOff(s.allow_trading !== false)],
    ["Equity", escapeHtml(fmt(h?.equity ?? market.equity, 2))],
    ["Balance", escapeHtml(fmt(h?.balance ?? market.balance, 2))],
    ["Risk % / trade", escapeHtml(`${fmt(s.ea_risk_percent, 2)}%`)],
    ["Max daily loss", escapeHtml(`${fmt(s.ea_max_daily_loss_pct, 1)}%`)],
    ["Max heat", escapeHtml(`${fmt(s.ea_max_heat_pct, 1)}%`)],
    ["Heat now", escapeHtml(`${fmt(heat, 2)}%`)],
    ["EA max hold", escapeHtml(`${s.ea_max_hold_min ?? "—"} min`)],
    ["Max spread", escapeHtml(String(s.ea_max_spread_points ?? "—"))],
    ["Daily halt", halted ? `<span class="pill-dec sell">yes</span>` : onOff(false)],
  ]));

  setRows($("risk-entry-body"), renderKvRows([
    ["Live max open", escapeHtml(String(s.smile_live_max_open ?? "—"))],
    ["Risk scale (live)", escapeHtml(fmt(s.smile_risk_scale, 2))],
    ["Explore scale", escapeHtml(fmt(s.smile_explore_scale, 2))],
    ["SL / TP points", escapeHtml(`${s.smile_sl_points ?? "—"} / ${s.smile_tp_points ?? "—"}`)],
    ["Lab TP / SL bps", escapeHtml(`${s.smile_tp_bps ?? "—"} / ${s.smile_sl_bps ?? "—"}`)],
    ["Smile max hold", escapeHtml(`${s.smile_max_hold_min ?? "—"} min`)],
    ["Cost bps", escapeHtml(fmt(s.smile_cost_bps, 1))],
    ["Min ML conf", escapeHtml(fmt(s.min_ml_confidence, 2))],
    ["Per-pair baselines", onOff(!!s.smile_use_pair_base)],
  ]));

  setRows($("risk-gates-body"), renderKvRows([
    ["Hard veto", onOff(!!s.smile_hard_veto)],
    ["News veto ≥", escapeHtml(fmt(s.smile_news_veto, 2))],
    ["Spread veto ×", escapeHtml(fmt(s.smile_spread_veto_mul, 2))],
    ["Theme max", escapeHtml(String(s.smile_theme_max ?? "—"))],
    ["News auto-fetch", onOff(!!s.smile_news_auto_fetch)],
    ["News events", escapeHtml(String(h?.news?.events ?? "—"))],
  ]));

  setRows($("risk-manage-body"), renderKvRows([
    ["Manage BE/trail/partial", onOff(!!s.smile_manage_enabled)],
    ["Trailing / BE", onOff(!!s.smile_trail_enabled)],
    ["Partial close", onOff(!!s.smile_partial_enabled)],
    ["MLP enabled", onOff(!!s.smile_mlp_enabled)],
    ["MLP ready", onOff(!!mlp.ready)],
    ["MLP gate live", onOff(!!s.smile_mlp_gate_live)],
    ["MLP adapt params", onOff(!!s.smile_mlp_adapt_params)],
    ["MLP min conf", escapeHtml(fmt(s.smile_mlp_min_conf, 2))],
    ["MLP samples / acc", escapeHtml(`${mlp.samples ?? 0} / ${mlp.acc == null ? "—" : (Number(mlp.acc) * 100).toFixed(0) + "%"}`)],
  ]));

  renderRiskExcursion(st?.manage_adjust || []);

  const note = $("risk-note");
  if (note) {
    note.textContent = uiLang === "en"
      ? `Lot ≈ equity × ${fmt(s.ea_risk_percent, 2)}% × scale · stop day at ${fmt(s.ea_max_daily_loss_pct, 1)}% · block new if heat ≥ ${fmt(s.ea_max_heat_pct, 1)}% · veto news/spread/theme before entry.`
      : `Lot ≈ equity × ${fmt(s.ea_risk_percent, 2)}% × scale · หยุดวันเมื่อขาดทุน ${fmt(s.ea_max_daily_loss_pct, 1)}% · ไม่เปิดใหม่ถ้า heat ≥ ${fmt(s.ea_max_heat_pct, 1)}% · บล็อกข่าว/สเปรด/theme ก่อนเข้า.`;
  }
}

function fmtAdjPair(base, adj, digits) {
  const b = Number(base);
  const a = Number(adj);
  if (!Number.isFinite(b) || !Number.isFinite(a)) return "—";
  const d = digits == null ? 1 : digits;
  if (Math.abs(a - b) < 0.05) return fmt(a, d);
  const cls = a < b ? "profit-pos" : a > b ? "profit-neg" : "";
  return `<span class="mono">${fmt(b, d)}→<strong class="${cls}">${fmt(a, d)}</strong></span>`;
}

function renderRiskExcursion(rows) {
  const body = $("risk-exc-body");
  const hint = $("risk-exc-hint");
  if (!body) return;
  const list = Array.isArray(rows) ? rows : [];
  if (hint) {
    const mt4 = list.filter((r) => r.kind === "mt4").length;
    const lab = list.filter((r) => r.kind === "lab").length;
    const adjN = list.filter((r) => r.note).length;
    hint.textContent = list.length
      ? `เปิดอยู่ MT4 ${mt4} · Lab ${lab} · มี note ปรับ ${adjN} ไม้ (เขียว=ธนาคารเร็วขึ้น / แดง=ชะลอ)`
      : "ยังไม่มีไม้เปิด — เมื่อมี MT4/Lab จะโชว์ MFE/MAE และค่า BE/trail/partial หลังปรับ";
  }
  if (!list.length) {
    setRows(body, emptyRow(11, "ไม่มีไม้เปิดสำหรับดู excursion adjust"));
    return;
  }
  setRows(
    body,
    list
      .map((r) => {
        const kind = r.kind === "mt4"
          ? `<span class="pill-dec buy">MT4</span>`
          : `<span class="pill-dec skip">Lab</span>`;
        const gb = Number(r.giveback);
        const gbTxt = Number.isFinite(gb) ? `${(gb * 100).toFixed(0)}%` : "—";
        const float = Number(r.float_bps) || 0;
        const id = r.kind === "mt4" ? `#${r.ticket}` : (r.explore ? "explore" : "lab");
        return `<tr class="row-click" data-symbol="${escapeHtml(r.symbol || "")}">
          <td>${kind} <span class="hint">${escapeHtml(id)}</span></td>
          <td class="mono">${escapeHtml(r.symbol || "—")}</td>
          <td>${sideBadge(r.side)}</td>
          <td class="mono ${float >= 0 ? "profit-pos" : "profit-neg"}">${fmt(float, 1)}</td>
          <td class="mono profit-pos">${Number(r.mfe_bps) ? fmt(r.mfe_bps, 1) : "—"}</td>
          <td class="mono profit-neg">${Number(r.mae_bps) ? fmt(r.mae_bps, 1) : "—"}</td>
          <td class="mono">${escapeHtml(gbTxt)}</td>
          <td>${fmtAdjPair(r.be_base, r.be_adj, 1)}</td>
          <td>${fmtAdjPair(r.trail_base, r.trail_adj, 1)}</td>
          <td>${fmtAdjPair(r.partial_base, r.partial_adj, 1)}</td>
          <td class="col-reason">${escapeHtml(r.note || (r.mlp_ready ? "—" : "mlp off"))}</td>
        </tr>`;
      })
      .join("")
  );
  bindSymbolClicks(body);
}

function renderMcpBoard(st, lab, mlp) {
  const paper = !!st?.paper_mode;
  const smile = st?.smile || lab?.stats || {};
  const gates = lab?.gates || {};
  const allow = st?.allow_trade !== false;
  const liveN = Number(smile.live || 0);
  const labN = Number(st?.lab_open ?? lab?.open?.length ?? 0);
  const m = mlp || st?.mlp || {};

  let verdict = "wait";
  let verdictTh = "รอเรียนรู้";
  let why = st?.note || "ยังไม่มีแพทเทิร์น live — Lab กำลัง explore";
  if (!st?.ok && st?.ok !== true && st?.brain === false) {
    verdict = "blocked";
    verdictTh = "Brain ไม่พร้อม";
    why = "เชื่อมต่อ Brain ไม่ได้";
  } else if (paper) {
    verdict = "paper";
    verdictTh = "Paper mode";
    why = "ทดลอง/เรียนได้ แต่ไม่เปิดออเดอร์จริง";
  } else if (liveN > 0 && allow) {
    verdict = "armed";
    verdictTh = "พร้อม live";
    why = `มีแพทเทิร์น live ${liveN} · paper ปิดแล้ว`;
  } else if (!allow) {
    verdict = "blocked";
    verdictTh = "ห้ามเทรด";
    why = "allow_trade ปิดอยู่";
  }

  const vEl = $("mcp-verdict");
  if (vEl) {
    vEl.className = "agent-verdict " + verdict;
    vEl.textContent = verdict.toUpperCase();
  }
  if ($("mcp-verdict-th")) $("mcp-verdict-th").textContent = verdictTh;
  if ($("mcp-why")) $("mcp-why").textContent = why;
  if ($("mcp-ts")) $("mcp-ts").textContent = `อัปเดต ${new Date().toLocaleTimeString()} · activity: ${st?.activity?.label || "—"} · ${st?.activity?.detail || ""}`;

  if ($("mcp-paper")) $("mcp-paper").textContent = paper ? "on" : "off";
  if ($("mcp-ea")) $("mcp-ea").textContent = st?.ea_state || "—";
  if ($("mcp-lab")) $("mcp-lab").textContent = String(labN);
  if ($("mcp-patterns")) $("mcp-patterns").textContent = String(smile.patterns ?? 0);
  if ($("mcp-live")) $("mcp-live").textContent = String(liveN);
  if ($("mcp-auto")) $("mcp-auto").textContent = gates.auto_promote ? "on" : "off";

  const gateRow = $("mcp-gates");
  if (gateRow) {
    const chips = [
      ["paper", paper],
      ["auto_promote", !!gates.auto_promote],
      ["smile_enabled", st?.settings?.smile_enabled !== false],
      ["allow_trade", allow],
    ];
    gateRow.innerHTML = chips
      .map(([name, on]) => `<span class="agent-gate ${on ? "on" : "off"}">${name}: ${on ? "on" : "off"}</span>`)
      .join("");
  }

  setRows($("mcp-promote-body"), renderKvRows([
    ["min N", escapeHtml(gates.min_n ?? "—")],
    ["min hit", gates.min_hit != null ? `${(gates.min_hit * 100).toFixed(0)}%` : "—"],
    ["expect bps", escapeHtml(gates.expect_bps ?? "—")],
    ["cost bps", escapeHtml(gates.cost_bps ?? "—")],
    ["auto promote", gates.auto_promote ? "yes" : "no"],
    ["MLP", m.ready ? `ready ${(Number(m.acc || 0) * 100).toFixed(0)}%` : "warming"],
    ["MLP arch", escapeHtml(m.arch || "—")],
    ["MLP samples", escapeHtml(m.samples ?? 0)],
  ]));

  const body = $("mcp-patterns-body");
  const patterns = lab?.patterns || [];
  if (!patterns.length) {
    setRows(body, emptyRow(6, "ยังไม่มีแพทเทิร์น — สั่งใน Cursor: ดู lab"));
  } else {
    setRows(
      body,
      patterns.slice(0, 40).map((p) => `<tr>
        <td class="mono">${escapeHtml(p.bucket)}</td>
        <td>${sideBadge(p.side)}</td>
        <td class="mono">${escapeHtml(p.n)}</td>
        <td class="mono">${(Number(p.hit || 0) * 100).toFixed(0)}%</td>
        <td class="mono">${fmt(p.expect_bps, 1)}</td>
        <td>${escapeHtml(p.status)}</td>
      </tr>`).join("")
    );
  }
}

async function refreshLab(st) {
  const lab = await softJSON("/api/lab");
  const gates = lab?.gates || {};
  $("lab-gates").innerHTML = `
    <span class="lab-gates-label">เกณฑ์ promote</span>
    <span class="lab-gate">min N ${gates.min_n ?? "—"}</span>
    <span class="lab-gate">hit ${(gates.min_hit != null ? (gates.min_hit * 100).toFixed(0) : "—")}%</span>
    <span class="lab-gate">expect ${gates.expect_bps ?? "—"} bps</span>
    <span class="lab-gate">cost ${gates.cost_bps ?? "—"} bps</span>
    <span class="lab-gate">${gates.auto_promote ? "auto on" : "auto off"}</span>
  `;

  const body = $("pattern-body");
  const patterns = lab?.patterns || [];
  if (!patterns.length) {
    setRows(body, emptyRow(7, "ยังไม่มีแพทเทิร์น"));
  } else {
    setRows(
      body,
      patterns
        .map(
          (p) => `<tr>
      <td class="mono">${escapeHtml(p.bucket)}</td>
      <td>${sideBadge(p.side)}</td>
      <td class="mono">${escapeHtml(p.n)}</td>
      <td class="mono">${(Number(p.hit || 0) * 100).toFixed(0)}%</td>
      <td class="mono">${fmt(p.expect_bps, 1)}</td>
      <td>${escapeHtml(p.status)}</td>
      <td class="lab-acts">
        <button type="button" class="btn btn-sm btn-promote" data-b="${escapeHtml(p.bucket)}">promote</button>
        <button type="button" class="btn btn-sm btn-demote" data-b="${escapeHtml(p.bucket)}">demote</button>
      </td></tr>`
        )
        .join("")
    );
  }

  body.querySelectorAll(".btn-promote").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const r = await softJSON("/api/lab/promote?bucket=" + encodeURIComponent(btn.dataset.b));
      if (!r.ok) Swal.fire("Promote", r.error || "failed", "error");
      refreshLab();
    });
  });
  body.querySelectorAll(".btn-demote").forEach((btn) => {
    btn.addEventListener("click", async () => {
      await softJSON("/api/lab/demote?bucket=" + encodeURIComponent(btn.dataset.b));
      refreshLab();
    });
  });

  const prices = priceMap(st?.market);
  const openBody = $("lab-open-body");
  const open = lab?.open || [];
  if (!open.length) {
    setRows(openBody, emptyRow(10, "ไม่มีไม้ lab เปิดอยู่"));
  } else {
    setRows(
      openBody,
      open
        .map((o) => {
          const now = prices[o.symbol] || 0;
          const bps = moveBps(o.side, o.entry, now);
          o.move_bps = bps;
          o.tp_bps = o.tp_bps;
          const mfe = Number(o.mfe_bps) || 0;
          const mae = Number(o.mae_bps) || 0;
          return `<tr class="row-click" data-symbol="${escapeHtml(o.symbol)}">
        <td class="mono">${escapeHtml(o.symbol)}</td>
        <td>${sideBadge(o.side)}</td>
        <td class="mono">${fmt(o.entry, 5)}</td>
        <td class="mono">${now ? fmt(now, 5) : "—"}</td>
        <td class="mono ${bps >= 0 ? "profit-pos" : "profit-neg"}">${fmt(bps, 1)}</td>
        <td class="mono profit-pos">${mfe ? fmt(mfe, 1) : "—"}</td>
        <td class="mono profit-neg">${mae ? fmt(mae, 1) : "—"}</td>
        <td class="mono">${escapeHtml(o.bucket)}</td>
        <td class="mono">${fmt(o.age_min, 1)}</td>
        <td>${o.explore ? '<span class="pill-dec skip">explore</span>' : '<span class="pill-dec buy">live</span>'}</td>
      </tr>`;
        })
        .join("")
    );
    bindSymbolClicks(openBody);
  }
  return lab;
}

async function refreshJournal() {
  const list = await softJSON("/api/decisions");
  const body = $("journal-body");
  const rows = (Array.isArray(list) ? list : []).slice(0, 80);
  if (!rows.length) {
    setRows(body, emptyRow(5, t("empty_journal")));
    return;
  }
  setRows(
    body,
    rows
      .map(
        (d) => `<tr ${d.symbol ? `class="row-click" data-symbol="${escapeHtml(d.symbol)}"` : ""}>
      <td class="col-time">${escapeHtml(d.ts)}</td>
      <td>${sideBadge(d.decision)}</td>
      <td>${escapeHtml(d.strategy)}</td>
      <td class="mono">${escapeHtml(d.symbol)}</td>
      <td class="col-reason">${escapeHtml(d.reasons)}</td>
    </tr>`
      )
      .join("")
  );
  bindSymbolClicks(body);
}

let consoleFilter = "all";
let consoleLastSig = "";

function consoleTime(ts) {
  if (!ts) return "—";
  try {
    const d = new Date(ts);
    if (Number.isNaN(d.getTime())) return escapeHtml(String(ts).slice(11, 19) || ts);
    return d.toLocaleTimeString("th-TH", { hour12: false, hour: "2-digit", minute: "2-digit", second: "2-digit" });
  } catch {
    return escapeHtml(String(ts));
  }
}

function consoleMetaInline(meta) {
  if (!meta || typeof meta !== "object") return "";
  const skip = new Set(["explain", "features"]);
  const parts = [];
  for (const [k, v] of Object.entries(meta)) {
    if (skip.has(k) || v == null || v === "") continue;
    if (typeof v === "object") continue;
    let s = String(v);
    if (k === "confidence" && Number.isFinite(+v)) s = (+v).toFixed(2);
    if (k === "hit" && Number.isFinite(+v)) s = `${(+v * 100).toFixed(0)}%`;
    parts.push(`${k}=${s}`);
    if (parts.length >= 6) break;
  }
  if (Array.isArray(meta.explain) && meta.explain.length) {
    const ex = meta.explain.filter(Boolean).slice(0, 2).join(",");
    if (ex) parts.push(ex);
  }
  return parts.length ? "  " + parts.join(" ") : "";
}

function renderConsoleRows(events, activity, total) {
  const feed = $("console-feed");
  if (!feed) return;
  let list = Array.isArray(events) ? events : [];
  if (consoleFilter !== "all") {
    list = list.filter((e) => (e.kind || "") === consoleFilter);
  }
  const act = activity || {};
  const head = [
    `<span class="t-dim">smile@brain</span> <span class="t-accent">~</span> <span class="t-dim">${escapeHtml(act.label || "—")}${act.detail ? " · " + escapeHtml(act.detail) : ""}</span> <span class="t-dim">(${total ?? list.length})</span>`,
    `<span class="t-dim">────────────────────────────────────────────────────────────</span>`,
  ];
  if (!list.length) {
    feed.innerHTML = `${head.join("\n")}\n<span class="t-dim">(no events${consoleFilter !== "all" ? " · filter=" + escapeHtml(consoleFilter) : ""})</span>\n<span class="t-prompt">$</span> <span class="t-cursor">█</span>`;
    return;
  }
  // show oldest→newest like a terminal scrollback (list is newest-first from API)
  const chron = [...list].reverse();
  const lines = chron.map((e) => {
    const kind = e.kind || "system";
    const level = e.level || "info";
    const count = e.count > 1 ? ` ×${e.count}` : "";
    const sym = e.symbol ? ` ${e.symbol}` : "";
    const detail = e.detail ? `  ${e.detail}` : "";
    const meta = consoleMetaInline(e.meta);
    return `<span class="t-line lv-${escapeHtml(level)}"><span class="t-time">${consoleTime(e.ts)}</span>  <span class="t-kind k-${escapeHtml(kind)}">${escapeHtml(kind.padEnd(9))}</span> <span class="t-msg">${escapeHtml(e.title || kind)}${escapeHtml(sym)}${escapeHtml(count)}${escapeHtml(detail)}${escapeHtml(meta)}</span></span>`;
  });
  feed.innerHTML = `${head.join("\n")}\n${lines.join("\n")}\n<span class="t-prompt">$</span> <span class="t-cursor">█</span>`;
  const live = $("console-autoscroll");
  if (!live || live.checked) {
    feed.scrollTop = feed.scrollHeight;
  }
}

async function refreshConsole(force) {
  const data = await softJSON("/api/console?limit=200");
  if (!data) return;
  const sig = JSON.stringify([
    data.activity?.label,
    data.activity?.detail,
    data.total,
    ...(data.events || []).slice(0, 30).map((e) => [e.id, e.count, e.ts]),
  ]);
  if (!force && sig === consoleLastSig) return;
  consoleLastSig = sig;
  renderConsoleRows(data.events || [], data.activity, data.total);
}

$("console-filters")?.addEventListener("click", (ev) => {
  const btn = ev.target.closest("[data-filter]");
  if (!btn) return;
  consoleFilter = btn.getAttribute("data-filter") || "all";
  $("console-filters").querySelectorAll(".console-chip").forEach((c) => {
    c.classList.toggle("active", c === btn);
  });
  consoleLastSig = "";
  refreshConsole(true);
});

$("btn-console-refresh")?.addEventListener("click", () => {
  consoleLastSig = "";
  refreshConsole(true);
});

async function loadSettings() {
  const s = await softJSON("/api/settings");
  const form = $("settings-form");
  if (!form || !s) return;
  [...form.elements].forEach((el) => {
    if (!el.name) return;
    if (el.type === "checkbox") el.checked = !!s[el.name];
    else if (s[el.name] != null) el.value = s[el.name];
  });
}

$("settings-form")?.addEventListener("submit", async (ev) => {
  ev.preventDefault();
  const form = ev.target;
  const patch = {};
  [...form.elements].forEach((el) => {
    if (!el.name) return;
    if (el.type === "checkbox") patch[el.name] = el.checked;
    else if (el.type === "number") patch[el.name] = Number(el.value);
    else patch[el.name] = el.value;
  });
  const r = await softJSON("/api/settings", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(patch),
  });
  if (r?.error) Swal.fire("Settings", r.error, "error");
  else Swal.fire({ toast: true, position: "top-end", timer: 1200, showConfirmButton: false, icon: "success", title: "saved" });
});

$("btn-mcp-refresh")?.addEventListener("click", () => refresh());

$("btn-cal-prev")?.addEventListener("click", () => shiftCalendar(-1));
$("btn-cal-next")?.addEventListener("click", () => shiftCalendar(1));
$("btn-cal-today")?.addEventListener("click", () => {
  const n = new Date();
  calYear = n.getFullYear();
  calMonth = n.getMonth() + 1;
  loadProfitCalendar(true);
});

$("btn-news-refresh")?.addEventListener("click", async () => {
  const r = await softJSON("/api/news/refresh?confirm=1", { method: "POST" });
  if (r?.error || r?.ok === false) {
    Swal.fire("News", r?.error || "fetch failed", "error");
    return;
  }
  Swal.fire({
    toast: true, position: "top-end", timer: 1400, showConfirmButton: false,
    icon: "success", title: `news ${r?.total ?? r?.showing ?? ""} events`,
  });
  await refreshNews();
});

$("btn-mlp-train")?.addEventListener("click", async () => {
  const ok = await Swal.fire({
    title: "Train deep MLP?",
    text: "เทรนจาก smile_episodes ทั้งก้อน (พื้นหลัง)",
    showCancelButton: true,
  });
  if (!ok.isConfirmed) return;
  const r = await softJSON("/api/mlp/train?confirm=1");
  if (r?.error) Swal.fire("MLP", r.error, "error");
  else Swal.fire({ toast: true, position: "top-end", timer: 1500, showConfirmButton: false, icon: "success", title: "training started" });
  refresh();
});

async function runHistoryBacktest() {
  const ok = await Swal.fire({
    title: "Backtest + Train MLP?",
    text: "ย้อนหลัง history.json → จำลอง buy/sell (TP/SL) → episodes → เทรน MLP",
    showCancelButton: true,
  });
  if (!ok.isConfirmed) return;
  const r = await softJSON("/api/backtest?run=1&confirm=1&train=1");
  if (r?.error) {
    Swal.fire("Backtest", r.error, "error");
    return;
  }
  Swal.fire({
    toast: true, position: "top-end", timer: 1800, showConfirmButton: false,
    icon: "success", title: r?.already_running ? "backtest already running" : "backtest started",
  });
  const note = $("backtest-note");
  let n = 0;
  const poll = setInterval(async () => {
    n += 1;
    const st = await softJSON("/api/backtest");
    if (note && st) {
      note.textContent = st.running
        ? `กำลัง backtest… episodes=${st.episodes ?? 0}`
        : (st.note || "idle");
    }
    if (!st?.running || n > 60) {
      clearInterval(poll);
      if (st && !st.running) {
        Swal.fire({
          title: st.ok ? "Backtest done" : "Backtest",
          html: `<pre style="text-align:left;white-space:pre-wrap">${escapeHtml(JSON.stringify({
            episodes: st.episodes, hit: st.hit, expect_bps: st.expect_bps,
            trained: st.trained, mlp: st.mlp, note: st.note,
          }, null, 2))}</pre>`,
        });
      }
      refresh();
    }
  }, 1500);
}

$("btn-backtest")?.addEventListener("click", () => runHistoryBacktest());
$("btn-backtest-settings")?.addEventListener("click", () => runHistoryBacktest());

$("btn-close-all")?.addEventListener("click", () => closeAllLive());

$("btn-ping")?.addEventListener("click", async () => {
  await softJSON("/api/ping-ea");
  Swal.fire({ toast: true, position: "top-end", timer: 1000, showConfirmButton: false, icon: "info", title: "ping sent" });
});

$("btn-test")?.addEventListener("click", async () => {
  const ok = await Swal.fire({ title: "Test buy?", text: "paper_mode จะไม่เปิดออเดอร์จริง", showCancelButton: true });
  if (!ok.isConfirmed) return;
  const r = await softJSON("/api/test-trade?confirm=1&side=buy");
  if (r?.error) Swal.fire("Test", r.error, "error");
});

$("btn-theme")?.addEventListener("click", () => {
  applyTheme(uiTheme === "light" ? "dark" : "light");
});
$("btn-lang")?.addEventListener("click", () => {
  setLang(uiLang === "th" ? "en" : "th");
});

mountSkeletons();
const metricsStrip = $("metrics-strip");
if (metricsStrip?.classList.contains("is-loading")) {
  metricsStrip.dataset.skelAt = String(Date.now());
}
applyTheme(uiTheme);
applyI18n();
if (location.hash) {
  const tab = location.hash.replace(/^#/, "");
  if (document.querySelector(`#main-tabs .tab[data-tab="${tab}"]`)) activateTab(tab);
}
loadSettings();
refresh();
setInterval(refresh, 3000);
