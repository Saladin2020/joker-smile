#!/usr/bin/env node
/**
 * Joker Smile Brain MCP (stdio) — health / lab / MLP / news / charts / settings from Cursor chat.
 * Separate from Multi-Brain (joker → :8080). Smile → :8081.
 *
 * Env:
 *   JOKER_SMILE_BRAIN_URL  default http://127.0.0.1:8081
 */
import { createInterface } from "node:readline";

const BASE = (process.env.JOKER_SMILE_BRAIN_URL || "http://127.0.0.1:8081").replace(/\/$/, "");

async function brain(path, { method = "GET", body } = {}) {
  const ctrl = AbortSignal.timeout(20000);
  const opts = {
    method,
    signal: ctrl,
    headers: body
      ? { "Content-Type": "application/json", Accept: "application/json" }
      : { Accept: "application/json" },
  };
  if (body !== undefined) opts.body = JSON.stringify(body);
  const res = await fetch(`${BASE}${path}`, opts);
  const text = await res.text();
  let data;
  try {
    data = text ? JSON.parse(text) : {};
  } catch {
    data = { raw: text };
  }
  if (!res.ok) {
    const err = new Error(data.error || data.hint_th || res.statusText || `HTTP ${res.status}`);
    err.data = data;
    throw err;
  }
  return data;
}

function okText(obj) {
  return {
    content: [{ type: "text", text: typeof obj === "string" ? obj : JSON.stringify(obj, null, 2) }],
  };
}

function errText(e) {
  return {
    isError: true,
    content: [{ type: "text", text: e?.message || String(e) }],
  };
}

const TOOLS = [
  {
    name: "smile_health",
    description:
      "Joker Smile Brain health: paper_mode, EA state, lab_open, smile pattern stats. Use when user asks ตรวจสอบ / สถานะ Smile.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_status",
    description: "Full Smile status bundle (market + smile engine snapshot).",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_lab",
    description:
      "Lab snapshot: open explore trades, patterns, promote gates (min_n / hit / expect). Use when user asks lab / pattern.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_promote",
    description: "Promote a lab pattern bucket to candidate/live. Pass force=true to skip gates.",
    inputSchema: {
      type: "object",
      properties: {
        bucket: { type: "string", description: "Pattern bucket id e.g. r0_m0_g0_t0_s0_p1_n0" },
        force: { type: "boolean", description: "Skip promote gates" },
      },
      required: ["bucket"],
    },
  },
  {
    name: "smile_demote",
    description: "Demote a pattern bucket back to lab.",
    inputSchema: {
      type: "object",
      properties: {
        bucket: { type: "string" },
      },
      required: ["bucket"],
    },
  },
  {
    name: "smile_settings_get",
    description: "Get Smile Brain settings JSON.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_settings_patch",
    description:
      "Patch Smile settings (merge over current). Only pass fields to change. Never wipe unrelated keys.",
    inputSchema: {
      type: "object",
      properties: {
        patch: { type: "object", description: "Partial settings object" },
      },
      required: ["patch"],
    },
  },
  {
    name: "smile_set_paper_mode",
    description: "Turn Smile paper_mode on/off (paper=true means no real orders).",
    inputSchema: {
      type: "object",
      properties: {
        paper_mode: { type: "boolean" },
      },
      required: ["paper_mode"],
    },
  },
  {
    name: "smile_ping_ea",
    description: "Write IPC ping signal to EA (Common\\Files\\smile).",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_test_trade",
    description:
      "Send dashboard test trade signal. Requires confirm=true. Respects paper_mode and allow_test_trade.",
    inputSchema: {
      type: "object",
      properties: {
        confirm: { type: "boolean" },
        side: { type: "string", enum: ["buy", "sell"] },
      },
      required: ["confirm"],
    },
  },
  {
    name: "smile_close_trade",
    description:
      "Close one live MT4 Smile ticket (manual exit). Requires confirm=true. MLP learns this as live_manual_*.",
    inputSchema: {
      type: "object",
      properties: {
        confirm: { type: "boolean" },
        ticket: { type: "number" },
        symbol: { type: "string" },
      },
      required: ["confirm", "ticket"],
    },
  },
  {
    name: "smile_close_all",
    description:
      "Flatten all live Smile magic trades on MT4 (manual). Requires confirm=true.",
    inputSchema: {
      type: "object",
      properties: {
        confirm: { type: "boolean" },
      },
      required: ["confirm"],
    },
  },
  {
    name: "smile_trades",
    description: "List recent Smile trades from DB.",
    inputSchema: {
      type: "object",
      properties: {
        limit: { type: "number" },
      },
    },
  },
  {
    name: "smile_decisions",
    description: "List recent Smile decisions from DB.",
    inputSchema: {
      type: "object",
      properties: {
        limit: { type: "number" },
      },
    },
  },
  {
    name: "smile_mlp",
    description:
      "Deep MLP status: ready, samples, accuracy, loss, arch (16-48-24-2+12), adapt/manage/veto flags. Use when user asks mlp / โมเดล.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_mlp_train",
    description:
      "Start background deep MLP training from lab episodes (side + TP/SL/hold/risk/manage/veto heads). Requires confirm=true.",
    inputSchema: {
      type: "object",
      properties: {
        confirm: { type: "boolean" },
      },
      required: ["confirm"],
    },
  },
  {
    name: "smile_news",
    description:
      "Economic news calendar snapshot (upcoming high/medium impact, near scores). Use when user asks ข่าว / news.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_news_refresh",
    description: "Fetch Forex Factory calendar into news_calendar.json and reload. Requires confirm=true.",
    inputSchema: {
      type: "object",
      properties: {
        confirm: { type: "boolean" },
      },
      required: ["confirm"],
    },
  },
  {
    name: "smile_charts",
    description:
      "Charts data from real smile_live trades only: symbol rank (best→worst), hold stats, equity curve, daily/strategy PnL. Use when user asks charts / กำไรคู่เงิน / ระยะถือ.",
    inputSchema: { type: "object", properties: {} },
  },
  {
    name: "smile_calendar",
    description:
      "Profit calendar for a month (live trades only). Defaults to current month.",
    inputSchema: {
      type: "object",
      properties: {
        year: { type: "number" },
        month: { type: "number", description: "1-12" },
      },
    },
  },
  {
    name: "smile_backtest",
    description:
      "Replay history.json bars: simulate buy/sell with TP/SL, write smile_episodes (source=backtest), optionally train deep MLP. Use when user asks backtest / ย้อนหลัง / เทรนจากกราฟ. Status when run=false.",
    inputSchema: {
      type: "object",
      properties: {
        run: { type: "boolean", description: "true to start backtest" },
        confirm: { type: "boolean", description: "required when run=true" },
        train: { type: "boolean", description: "train MLP after (default true)" },
      },
    },
  },
];

async function callTool(name, args = {}) {
  switch (name) {
    case "smile_health":
      return okText(await brain("/api/health"));
    case "smile_status":
      return okText(await brain("/api/status"));
    case "smile_lab":
      return okText(await brain("/api/lab"));
    case "smile_promote": {
      const q = new URLSearchParams({ bucket: args.bucket || "" });
      if (args.force) q.set("force", "1");
      return okText(await brain(`/api/lab/promote?${q}`));
    }
    case "smile_demote":
      return okText(await brain(`/api/lab/demote?bucket=${encodeURIComponent(args.bucket || "")}`));
    case "smile_settings_get":
      return okText(await brain("/api/settings"));
    case "smile_settings_patch": {
      const cur = await brain("/api/settings");
      const merged = { ...cur, ...(args.patch || {}) };
      return okText(await brain("/api/settings", { method: "POST", body: merged }));
    }
    case "smile_set_paper_mode":
      return okText(
        await brain("/api/settings", {
          method: "POST",
          body: { ...(await brain("/api/settings")), paper_mode: !!args.paper_mode },
        })
      );
    case "smile_ping_ea":
      return okText(await brain("/api/ping-ea"));
    case "smile_test_trade": {
      if (!args.confirm) throw new Error("confirm=true required");
      const side = args.side === "sell" ? "sell" : "buy";
      return okText(await brain(`/api/test-trade?confirm=1&side=${side}`));
    }
    case "smile_close_trade": {
      if (!args.confirm) throw new Error("confirm=true required");
      const ticket = Number(args.ticket) || 0;
      if (ticket <= 0) throw new Error("ticket required");
      const q = new URLSearchParams({ confirm: "1", ticket: String(ticket) });
      if (args.symbol) q.set("symbol", args.symbol);
      return okText(await brain(`/api/close-trade?${q}`));
    }
    case "smile_close_all": {
      if (!args.confirm) throw new Error("confirm=true required");
      return okText(await brain("/api/close-all?confirm=1"));
    }
    case "smile_trades":
      return okText(await brain("/api/trades"));
    case "smile_decisions":
      return okText(await brain("/api/decisions"));
    case "smile_mlp":
      return okText(await brain("/api/mlp"));
    case "smile_mlp_train": {
      if (!args.confirm) throw new Error("confirm=true required");
      return okText(await brain("/api/mlp/train?confirm=1"));
    }
    case "smile_news":
      return okText(await brain("/api/news"));
    case "smile_news_refresh": {
      if (!args.confirm) throw new Error("confirm=true required");
      return okText(await brain("/api/news/refresh?confirm=1", { method: "POST" }));
    }
    case "smile_charts":
      return okText(await brain("/api/charts"));
    case "smile_calendar": {
      const q = new URLSearchParams();
      if (args.year) q.set("year", String(args.year));
      if (args.month) q.set("month", String(args.month));
      const qs = q.toString();
      return okText(await brain(`/api/calendar${qs ? `?${qs}` : ""}`));
    }
    case "smile_backtest": {
      if (!args.run) return okText(await brain("/api/backtest"));
      if (!args.confirm) throw new Error("confirm=true required to run backtest");
      const train = args.train === false ? "0" : "1";
      return okText(await brain(`/api/backtest?run=1&confirm=1&train=${train}`));
    }
    default:
      return errText(new Error(`unknown tool: ${name}`));
  }
}

function write(msg) {
  process.stdout.write(JSON.stringify(msg) + "\n");
}

async function handle(msg) {
  const { id, method, params } = msg;
  if (method === "initialize") {
    write({
      jsonrpc: "2.0",
      id,
      result: {
        protocolVersion: "2024-11-05",
        capabilities: { tools: {} },
        serverInfo: { name: "joker-smile-brain", version: "1.3.0" },
      },
    });
    return;
  }
  if (method === "notifications/initialized" || method === "initialized") return;
  if (method === "tools/list") {
    write({ jsonrpc: "2.0", id, result: { tools: TOOLS } });
    return;
  }
  if (method === "tools/call") {
    const name = params?.name;
    const args = params?.arguments || {};
    try {
      const result = await callTool(name, args);
      write({ jsonrpc: "2.0", id, result });
    } catch (e) {
      write({ jsonrpc: "2.0", id, result: errText(e) });
    }
    return;
  }
  if (method === "ping") {
    write({ jsonrpc: "2.0", id, result: {} });
    return;
  }
  if (id !== undefined) {
    write({
      jsonrpc: "2.0",
      id,
      error: { code: -32601, message: `Method not found: ${method}` },
    });
  }
}

const rl = createInterface({ input: process.stdin, crlfDelay: Infinity });
rl.on("line", (line) => {
  const trimmed = line.trim();
  if (!trimmed) return;
  let msg;
  try {
    msg = JSON.parse(trimmed);
  } catch {
    return;
  }
  handle(msg).catch((e) => {
    if (msg?.id !== undefined) write({ jsonrpc: "2.0", id: msg.id, result: errText(e) });
  });
});

process.stderr.write(`joker-smile-mcp ready → ${BASE}\n`);
