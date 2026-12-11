// The playground page: sends a prompt to the playground API and shows
// what the gateway decided, step by step, with the rules behind it.
//
// Everything that came from the server or the visitor is put on the page
// with textContent, never innerHTML, so it can't inject markup.
import { config } from "./config.js";

const MOCK = new URLSearchParams(location.search).has("mock");
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)").matches;
const $ = (id) => document.getElementById(id);

const state = { token: MOCK ? "mock" : null, widget: null, busy: false, preset: null };

// ---------- Words ----------

const CHECKS = {
  access: ["Access", "Valid key, active system, and a risk tier that may use models."],
  status: ["System status", "The AI system is registered and active."],
  risk_tier: ["Risk tier", "Its EU AI Act risk tier allows it to use models."],
  rate_limit: ["Rate limit", "Within the system’s request limit."],
  model_policy: ["Model and region", "This system may use this model where it’s hosted."],
  token_budget: ["Token budget", "Within the system’s monthly token budget."],
  pii_redaction: ["Personal data", "No personal data found."],
  policy: ["Company rules", "No company rule was broken."],
  tool_calls: ["Actions", "The actions the model asked for are allowed."],
  response: ["Answer check", "The answer contains nothing it shouldn’t."],
};

const ACTIONS = { allow: "Passed", modify: "Changed", hold: "Held", block: "Blocked", sent: "Sent", skipped: "Skipped", pending: "" };
const STAMPS = { allow: "Allowed", modify: "Changed", hold: "Held", block: "Blocked" };

const PII = { PERSON: "name", EMAIL: "email address", IBAN: "IBAN", PHONE: "phone number", LOCATION: "place", CREDIT_CARD: "card number" };

const capitalise = (s) => (s ? s[0].toUpperCase() + s.slice(1) : "");

// "redacted 1 EMAIL, 1 IBAN" -> "Replaced 1 email address and 1 IBAN."
function describeRedaction(reason) {
  const parts = [...(reason || "").matchAll(/(\d+) ([A-Z_]+)/g)].map(([, n, type]) => {
    const word = PII[type] || type.toLowerCase().replaceAll("_", " ");
    return `${n} ${word}${n === "1" || word === "IBAN" ? "" : "s"}`;
  });
  if (!parts.length) return capitalise(reason);
  const list = parts.length > 1 ? parts.slice(0, -1).join(", ") + " and " + parts.at(-1) : parts[0];
  return `Replaced ${list}.`;
}

// ---------- Rendering helpers ----------

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text != null) node.textContent = text;
  return node;
}

// Appends text to `parent`, turning [EMAIL_1] into a black redaction label.
function appendRedacted(parent, text) {
  let last = 0;
  for (const m of text.matchAll(/\[([A-Z_]+)_(\d+)\]/g)) {
    parent.append(text.slice(last, m.index));
    const word = PII[m[1]] || m[1].toLowerCase().replaceAll("_", " ");
    const tag = el("span", "redact", `${word} ${m[2]}`);
    tag.title = `Replaced by the gateway: the model saw ${m[0]}`;
    parent.append(tag);
    last = m.index + m[0].length;
  }
  parent.append(text.slice(last));
}

function lawUrl(law, article) {
  const n = (article || "").match(/\d+/)?.[0];
  if (!n) return null;
  if (law === "GDPR") return `https://gdpr-info.eu/art-${n}-gdpr/`;
  if (law === "EU AI Act") return `https://artificialintelligenceact.eu/article/${n}/`;
  return null;
}

// ---------- The route ----------

function routeRows(ex) {
  const steps = ex.steps || [];
  const rows = [];
  const access = steps.filter((s) => s.stage === "access");
  const request = steps.filter((s) => s.stage === "request");
  const answer = steps.filter((s) => s.stage === "answer");

  if (ex.decided_by === "rate_limit") {
    return [{ check: "rate_limit", action: "block", reason: "Too many requests for this AI system right now." }];
  }
  // Auth records only refusals; if the request checks ran, access passed.
  rows.push(...(access.length ? access : [{ check: "access", action: "allow" }]));
  if (access.some((s) => s.action === "block")) {
    rows.push({ title: "Everything after this", reason: "Skipped: this AI system may not run at all.", action: "skipped" });
    return rows;
  }
  rows.push(...request);
  if (ex.forwarded) {
    const region = (ex.region || "").toUpperCase();
    rows.push({ title: "Model", reason: `Sent to ${ex.model} on ${capitalise(ex.provider)}, hosted in the ${region}.`, action: "sent" });
  } else {
    rows.push({ title: "Model", reason: "Never sent: nothing left the gateway.", action: "skipped" });
  }
  rows.push(...answer);
  return rows;
}

function renderLane(rows, animate) {
  const lane = $("lane");
  lane.replaceChildren();
  for (const r of rows) {
    const [title, fallback] = CHECKS[r.check] || [r.title || r.check, ""];
    let desc = r.reason ? capitalise(r.reason) : fallback;
    if (r.check === "pii_redaction" && r.action === "modify") desc = describeRedaction(r.reason);
    if (r.reason && !/[.!?]$/.test(desc)) desc += ".";

    const li = el("li");
    li.dataset.action = r.action;
    const body = el("div", "step-body");
    const head = el("div", "step-title");
    head.append(el("span", null, title), el("span", "step-action", ACTIONS[r.action] ?? r.action));
    body.append(head, el("p", "step-desc", desc));
    li.append(body);
    lane.append(li);
  }
  if (!animate || reducedMotion) return Promise.resolve();
  // The route lights up one checkpoint at a time, then the stamp lands.
  lane.classList.add("is-animating");
  const items = [...lane.children];
  return new Promise((done) => {
    items.forEach((li, i) => setTimeout(() => li.classList.add("is-in"), 120 * i));
    setTimeout(() => {
      lane.classList.remove("is-animating");
      done();
    }, 120 * items.length + 150);
  });
}

// ---------- The verdict ----------

function headlineFor(ex) {
  const piiChanged = (ex.steps || []).some((s) => s.check === "pii_redaction" && s.action === "modify");
  switch (ex.decision) {
    case "block":
      if (["risk_tier", "status"].includes(ex.decided_by)) return "This AI system isn’t allowed to run.";
      if (ex.decided_by === "rate_limit") return "This AI system is over its request limit.";
      return ex.forwarded ? "The gateway withheld the model’s answer." : "Stopped before any model saw it.";
    case "hold":
      return "The model tried to act. A person has to approve it first.";
    case "modify":
      return piiChanged ? "Personal data was replaced before the model saw it." : "The gateway adjusted the request before sending it.";
    default:
      return "Nothing needed changing. Your prompt went through as typed.";
  }
}

function reasonFor(ex, data) {
  if (ex.decision === "modify") {
    const pii = (ex.steps || []).find((s) => s.check === "pii_redaction" && s.action === "modify");
    return pii ? describeRedaction(pii.reason) : capitalise(ex.reason);
  }
  if (ex.decision === "allow") return "";
  let r = capitalise(ex.reason || data.message || "");
  if (r && !/[.!?]$/.test(r)) r += ".";
  return r;
}

function renderModelSaw(ex) {
  const saw = $("saw");
  const note = $("saw-note");
  const user = (ex.model_saw || []).filter((m) => m.role === "user").at(-1);
  const system = (ex.model_saw || []).find((m) => m.role === "system");
  saw.replaceChildren();
  saw.className = "document";

  if (!user) {
    $("saw-title").textContent = "What the model received";
    saw.classList.add("is-empty");
    saw.textContent = ["risk_tier", "status", "rate_limit"].includes(ex.decided_by)
      ? "Nothing. The gateway refused the request before reading it."
      : "Nothing. The gateway stopped the request before checking it for personal data, so your text isn’t shown here either.";
    note.hidden = true;
  } else {
    appendRedacted(saw, user.text);
    if (ex.forwarded) {
      $("saw-title").textContent = "What the model received";
      note.textContent = /\[[A-Z_]+_\d+\]/.test(user.text) ? "Black labels show where the gateway replaced personal data." : "";
    } else {
      $("saw-title").textContent = "What the model would have received";
      saw.classList.add("is-unsent");
      note.textContent = "It was never sent.";
    }
    note.hidden = !note.textContent;
  }
  $("instructions").hidden = !system;
  $("instructions-text").textContent = system ? system.text : "";
}

function renderReply(ex, data) {
  const block = $("reply-block");
  const reply = $("reply");
  reply.replaceChildren();
  const a = data.answer;

  if (a && (a.text || a.tool_calls?.length)) {
    for (const para of (a.text || "").split(/\n{2,}/).filter(Boolean)) {
      const p = el("p");
      appendRedacted(p, para);
      reply.append(p);
    }
    for (const call of a.tool_calls || []) reply.append(toolCallNote(call));
  } else if (ex.decision === "hold" && ex.decided_by === "tool_calls") {
    reply.append(el("p", "tool-call", "The model asked to issue a refund. It waits in a review queue until a person approves it, so nothing has happened yet."));
  } else if (ex.decision === "block" && ex.forwarded) {
    reply.append(el("p", "tool-call", "The model answered, but the gateway withheld the answer."));
  } else {
    block.hidden = true;
    return;
  }
  block.hidden = false;
}

function toolCallNote(call) {
  let args = "";
  try {
    args = Object.entries(JSON.parse(call.arguments || "{}"))
      .map(([k, v]) => `${k.replaceAll("_", " ")} ${v}`)
      .join(", ");
  } catch {
    args = call.arguments;
  }
  return el("p", "tool-call", `The model asked to run ${call.name}${args ? ` (${args})` : ""}.`);
}

function renderBasis(ex) {
  const list = $("basis");
  list.replaceChildren();
  for (const b of ex.basis || []) {
    const li = el("li");
    const cite = el("p", "cite");
    if (b.kind === "law") {
      cite.textContent = b.article;
      cite.classList.toggle("is-long", b.article.length > 7);
      cite.append(el("small", null, b.law));
    } else {
      cite.classList.add("is-policy");
      cite.textContent = "Company rule";
      cite.append(el("small", null, "Not a law"));
    }
    const text = el("div");
    const why = el("p", "why", b.why + " ");
    const url = b.kind === "law" && lawUrl(b.law, b.article);
    if (url) {
      const link = el("a", null, `Read ${b.article}`);
      link.href = url;
      link.rel = "noopener noreferrer";
      link.target = "_blank";
      why.append(link);
    }
    text.append(el("p", "title", b.title), why);
    li.append(cite, text);
    list.append(li);
  }
}

async function renderResult(data) {
  const ex = data.explanation || {};
  const verdict = $("verdict");
  verdict.classList.remove("is-loading", "is-landing");
  verdict.dataset.decision = ex.decision || "";

  const stamp = STAMPS[ex.decision] || "Done";
  const headline = headlineFor(ex);
  const reason = reasonFor(ex, data);

  // Fill everything first; the route animation is the only delay.
  $("stamp").textContent = stamp;
  $("headline").textContent = headline;
  $("reason").textContent = reason;
  $("reason").hidden = !reason;
  renderModelSaw(ex);
  renderReply(ex, data);
  renderBasis(ex);
  $("tries").textContent = data.tries_left != null ? `You have ${data.tries_left} ${data.tries_left === 1 ? "try" : "tries"} left today.` : "";

  await renderLane(routeRows(ex), true);
  void verdict.offsetWidth; // restart the stamp animation
  verdict.classList.add("is-landing");
  $("announce").textContent = `${stamp}. ${headline} ${reason}`;
}

function showLoading() {
  const result = $("result");
  result.hidden = false;
  $("verdict").classList.add("is-loading");
  $("verdict").classList.remove("is-landing");
  renderLane(["Access", "Personal data", "Company rules", "Model"].map((title) => ({ title, reason: "Checking…", action: "pending" })), false);
}

// ---------- Talking to the server ----------

function notice(text, info = false) {
  const n = $("notice");
  n.textContent = text || "";
  n.hidden = !text;
  n.classList.toggle("is-info", info);
}

async function callApi(payload) {
  if (MOCK) {
    const { samples } = await import("./mock.js");
    await new Promise((r) => setTimeout(r, 500));
    return { ok: true, data: samples[payload.preset || "custom"] };
  }
  const res = await fetch(`${config.apiUrl}/api/try`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ ...payload, turnstile: state.token }),
  });
  const data = await res.json().catch(() => ({}));
  return { ok: res.ok, data };
}

async function send(payload) {
  if (state.busy || !state.token) return;
  state.busy = true;
  notice("");
  updateControls();
  showLoading();
  const result = $("result");
  result.scrollIntoView({ behavior: reducedMotion ? "auto" : "smooth", block: "start" });

  try {
    const { ok, data } = await callApi(payload);
    if (!ok || !data.explanation) {
      result.hidden = true;
      notice(data.error || "Something went wrong on the server. Try again in a minute.");
      $("composer").scrollIntoView({ behavior: reducedMotion ? "auto" : "smooth" });
      return;
    }
    $("result-title").focus({ preventScroll: true });
    await renderResult(data);
  } catch {
    result.hidden = true;
    notice("Can’t reach the playground server. It may be restarting; try again in a minute.");
  } finally {
    state.busy = false;
    // A human-check token works once. Ask Cloudflare for a fresh one.
    if (!MOCK) {
      state.token = null;
      if (window.turnstile && state.widget != null) window.turnstile.reset(state.widget);
    }
    updateControls();
  }
}

// ---------- Controls ----------

function selectedSystem() {
  return document.querySelector('input[name="system"]:checked').value;
}

function updateControls() {
  const text = $("prompt").value.trim();
  const ready = !!state.token && !state.busy;
  $("send").disabled = !ready || !text;
  $("send").textContent = state.busy ? "Checking…" : "Send through the gateway";
  for (const b of document.querySelectorAll(".preset")) b.disabled = !ready;
  const n = $("prompt").value.length;
  $("counter").textContent = `${n} / 400`;
  $("counter").classList.toggle("is-full", n >= 400);
}

function setupTurnstile() {
  if (MOCK) {
    notice("Mock mode: these are recorded sample answers, no server is involved.", true);
    return;
  }
  if (config.apiUrl.includes("YOUR-") || config.turnstileSiteKey.includes("YOUR-")) {
    notice("This page isn’t connected to its server yet. Add the server address and the Turnstile site key in config.js, or open the page with ?mock to see sample answers.");
    return;
  }
  window.onTurnstileLoad = () => {
    state.widget = window.turnstile.render("#turnstile", {
      sitekey: config.turnstileSiteKey,
      theme: "light",
      callback: (token) => {
        state.token = token;
        updateControls();
      },
      "expired-callback": () => {
        state.token = null;
        updateControls();
      },
      "error-callback": () => {
        notice("The human check couldn’t load. If you use a content blocker, allow challenges.cloudflare.com and reload the page.");
      },
    });
  };
  const script = document.createElement("script");
  script.src = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit&onload=onTurnstileLoad";
  script.async = true;
  script.onerror = () => notice("The human check couldn’t load. If you use a content blocker, allow challenges.cloudflare.com and reload the page.");
  document.head.append(script);
}

function init() {
  const prompt = $("prompt");
  prompt.addEventListener("input", () => {
    state.preset = null; // edited: it's the visitor's own prompt now
    updateControls();
  });
  prompt.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) $("send").click();
  });

  $("send").addEventListener("click", () => {
    const payload = state.preset ? { preset: state.preset } : { system: selectedSystem(), prompt: prompt.value.trim() };
    send(payload);
  });

  for (const b of document.querySelectorAll(".preset")) {
    b.addEventListener("click", () => {
      document.querySelector(`input[name="system"][value="${b.dataset.system}"]`).checked = true;
      prompt.value = b.dataset.prompt;
      state.preset = b.dataset.preset;
      updateControls();
      send({ preset: b.dataset.preset });
    });
  }
  for (const r of document.querySelectorAll('input[name="system"]')) {
    r.addEventListener("change", () => {
      state.preset = null;
    });
  }

  setupTurnstile();
  updateControls();
}

init();
