// PK95 Patch web UI: single page app (vanilla JS) on top of PK95 Design (ui/) and helpers.js.
// This file: API, sign-in and its end, frame, navigation and routing. common.js has the labels, job
// and host dialogs that several pages use; the pages are in the other files, one per topic.
"use strict";

// ---------- state ----------
const state = { user: null, setup: false, passkeys: false, expired: false, lost: false, version: "", instance: "", demo: false, locked: null, page: "", ov: null, ovAt: 0 };
let pageTimer = null, pageTick = null, pageFn = null;
let pageToken = 0;
// verText: the version with a "v" in front of a number ("dev" stays).
const verText = () => (/^\d/.test(state.version) ? "v" : "") + state.version;
const NONE = '<span class="pk-muted">—</span>';

// ---------- API ----------
const AWAY = "PK95 Patch ist gerade nicht erreichbar.";
async function api(method, path, body) {
  const opt = { method, headers: { "X-PK95": "1", ...(personActive() ? { "X-PK95-Active": "1" } : {}) }, credentials: "same-origin" };
  if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
  let res;
  try { res = await fetch(path, opt); } catch (e) {
    pk95ui.checkConnection();
    throw Object.assign(new Error(method === "GET" ? AWAY : `${AWAY} Deine Eingaben bleiben stehen, versuch es gleich noch einmal.`), { network: true });
  }
  let data = {};
  try { data = await res.json(); } catch (e) { /* empty */ }
  if (res.status === 401 && !path.startsWith("/api/login") && !path.startsWith("/api/setup") && !path.startsWith("/api/account")) {
    if (state.user) sessionEnded();
    throw Object.assign(new Error(state.lost ? "Du bist abgemeldet. Melde dich neu an, dann speichere noch einmal." : data.error || "Bitte anmelden."), { status: 401 });
  }
  if (!res.ok) {
    const err = Object.assign(new Error(data.error || `Fehler ${res.status}`), { fields: data.fields || null, status: res.status });
    if (state.locked && res.status === 403) { err.demo = true; toastLocked(err.message); } // public demo: the same answer everywhere
    throw err;
  }
  return data;
}
const GET = (p) => api("GET", p);
const POST = (p, b) => api("POST", p, b ?? {});
const PUT = (p, b) => api("PUT", p, b ?? {});
const DEL = (p) => api("DELETE", p);

// ---------- end of a sign-in ----------
// A sign-in ends after a time without use and at the latest after a maximum duration (settings,
// "Abmeldung"). The pages refresh themselves; only requests shortly after a click, key or scroll
// of the person carry X-PK95-Active and count as use.
let lastInput = Date.now();
for (const ev of ["pointerdown", "keydown", "wheel", "touchstart"]) addEventListener(ev, () => { lastInput = Date.now(); }, { capture: true, passive: true });
function personActive() { return Date.now() - lastInput < 60000; }
const SESSION_WARN = 120; // s before the end
let sessionDlg = null, maxWarned = false;

// sessionEnded shows the sign-in. With unsaved input the page stays and says so instead: after a
// sign-in in another tab it goes on here, see checkSession.
function sessionEnded() {
  if (sessionDlg) sessionDlg.close();
  if (unsaved()) {
    state.lost = true;
    const box = qsa("dialog[open] .pk-dialog__body").pop() || qs("#page");
    if (box && !qs("[data-lost]", box)) {
      box.insertAdjacentHTML("afterbegin", `<div data-lost>${callout("red", "Du bist abgemeldet", "Deine Eingaben bleiben stehen. Melde dich in einem neuen Tab an und speichere dann hier.", `<a class="pk-btn pk-btn--plain" href="/" target="_blank">Neu anmelden</a>`)}</div>`);
      box.firstElementChild.scrollIntoView({ block: "nearest" });
    }
    return;
  }
  state.user = null; state.expired = true; state.lost = false;
  qsa("dialog[open]").forEach((d) => d.close());
  render();
}
function signedIn(r, name) {
  state.user = r.user || name; state.expired = maxWarned = false; lastInput = Date.now();
  render();
}
async function signOut() {
  if (!(await mayLeave())) return;
  state.user = null; state.ov = null; // first: a check running meanwhile must not call it expired
  await POST("/api/logout").catch(() => {});
  render();
}
async function checkSession() {
  if (!state.user) return;
  let s;
  try { s = await GET("/api/session"); } catch (e) { return; } // server away: the next round asks again
  if (!state.user) return;
  if (!s.user) return sessionEnded();
  if (state.lost) {
    state.lost = false;
    qsa("[data-lost]").forEach((x) => x.remove());
    if (s.user !== state.user) { // somebody else signed in meanwhile
      state.user = s.user;
      if (!unsaved()) return render(true);
    }
  }
  const ss = s.session;
  if (!ss) return;
  if (ss.left > SESSION_WARN) { if (sessionDlg) sessionDlg.close(); }
  else if (!ss.max || !maxWarned) sessionWarning(ss);
}
setInterval(checkSession, 30000);
addEventListener("focus", () => { if (state.lost) checkSession(); }); // back from the tab with the sign-in
document.addEventListener("visibilitychange", () => { // e.g. the computer wakes up
  if (document.hidden) return;
  checkSession();
  pollOverview();
  if (pageTick) pageTick();
});
function sessionWarning(ss) {
  const end = Date.now() + ss.left * 1000;
  if (sessionDlg) { sessionDlg.dataset.end = end; return; }
  if (ss.max) maxWarned = true;
  const idle = ss.idle_minutes;
  const why = ss.max ? "Eine Anmeldung gilt nur begrenzt lange." : `Nach ${sessionTime(idle).replace(/^1 Stunde$/, "einer Stunde")} ohne Benutzung endet die Anmeldung.`;
  const d = sessionDlg = openDialog(dialogHTML({
    title: ss.max ? "Anmeldung endet bald" : "Abmeldung wegen Inaktivität",
    body: `<p>${why} Abmeldung in <b class="pk-mono" data-left></b>.</p>`,
    foot: `<button class="pk-btn pk-btn--plain" type="button" data-out>Jetzt abmelden</button><button class="pk-btn" type="button" data-stay>${ss.max ? "Verstanden" : "Angemeldet bleiben"}</button>`,
  }));
  d.dataset.end = end;
  const out = qs("[data-left]", d);
  const tick = () => {
    const left = Math.max(0, Math.ceil((Number(d.dataset.end) - Date.now()) / 1000));
    out.textContent = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;
    if (left === 0) { clearInterval(timer); setTimeout(checkSession, 1000); }
  };
  const timer = setInterval(tick, 1000);
  tick();
  // closing it in any way is a click or key of the person: the check renews the sign-in
  d.addEventListener("close", () => { clearInterval(timer); sessionDlg = null; checkSession(); });
  qs("[data-stay]", d).onclick = () => d.close();
  qs("[data-out]", d).onclick = () => { d.close(); signOut(); };
  qs("[data-stay]", d).focus();
}
const sessionTime = (min) => min < 60 ? `${min} Minuten` : min === 60 ? "1 Stunde" : min < 1440 || min % 1440 ? `${fmtNum(min / 60, 1)} Stunden` : min === 1440 ? "1 Tag" : `${min / 1440} Tage`;
// toastLocked: the answer of the public demo to everything that would change something. It stands
// once and goes by itself.
function toastLocked(text) {
  const same = () => qsa(".pk-toast").filter((t) => t.textContent.trim() === text.trim());
  same().forEach((t) => t.remove());
  toast(text, "error");
  same().forEach((t) => setTimeout(() => t.remove(), 5000));
}

// ---------- navigation ----------
const NAV = [
  { path: "/", label: "Übersicht", icon: "home" },
  { head: "Clients" },
  { path: "/hosts", label: "Clients", icon: "server" },
  { path: "/software", label: "Wichtige Pakete", icon: "box" },
  { path: "/vulns", label: "Sicherheitslücken", icon: "shield" },
  { path: "/containers", label: "Container", icon: "apps" },
  { path: "/packages", label: "Paketsuche", icon: "search" },
  { path: "/jobs", label: "Aufträge", icon: "list" },
  { path: "/proxmox", label: "Proxmox-Patchplan", icon: "sync" },
  { path: "/calendar", label: "Wartungskalender", icon: "calendar" },
  { path: "/events", label: "Ereignisse", icon: "eventlog" },
  { head: "Einrichtung" },
  { path: "/policies", label: "Update-Richtlinien", icon: "clock" },
  { path: "/blocks", label: "Update-Sperren", icon: "lock" },
  { path: "/agents", label: "Agents & SSH", icon: "download" },
  { path: "/notifications", label: "Benachrichtigungen", icon: "bell" },
  { path: "/settings", label: "Einstellungen", icon: "cog" },
];
const isHere = (p) => location.pathname === p || (p !== "/" && location.pathname.startsWith(p + "/"));

// mayLeave asks before a page with unsaved changes is left.
async function mayLeave() {
  if (!qs("#page form[data-dirty]")) return true;
  return confirmDialog({ title: "Seite verlassen?", text: "Deine Änderungen auf dieser Seite sind noch nicht gespeichert.", button: "Verlassen" });
}
addEventListener("beforeunload", (e) => { if (unsaved()) e.preventDefault(); });
async function go(path) {
  if (!(await mayLeave())) return;
  if (location.pathname + location.search + location.hash !== path) history.pushState({}, "", path);
  if (document.body.classList.contains("pk-menu-open")) qs(".pk-scrim").click();
  render();
  window.scrollTo(0, 0);
}
window.addEventListener("popstate", () => { qsa("dialog[open]").forEach((d) => d.close()); render(); });
document.addEventListener("click", (e) => {
  if (e.button !== 0) return;
  const plain = !e.metaKey && !e.ctrlKey && !e.shiftKey;
  const a = e.target.closest("a[data-go]");
  if (a) { if (plain) { e.preventDefault(); go(a.getAttribute("href")); } return; }
  // table rows with data-href open their page (links and buttons inside keep their own action)
  const tr = e.target.closest("tr[data-href]");
  if (!tr || e.target.closest("a, button, input, select, label") || String(getSelection())) return;
  if (plain) go(tr.dataset.href); else window.open(tr.dataset.href, "_blank");
});

// ---------- frame ----------
// mount replaces the whole page; dialogs, messages and the strip "Keine Verbindung" stay.
function mount(html) {
  [...app.children].forEach((x) => { if (!x.matches("script, dialog, [popover]")) x.remove(); });
  app.insertAdjacentHTML("afterbegin", html);
}
const themeBtn = (cls = "") => `<button class="pk-iconbtn pk-iconbtn--bar${cls}" type="button" data-pk-theme ${tip("Hell oder dunkel")}>${icon("moon")}${icon("sun")}</button>`;

function shell() {
  const open = !document.documentElement.classList.contains("pk-menu-collapsed") && matchMedia("(min-width: 1024px)").matches;
  mount(`<header class="pk-topbar">
      <div>
        <button class="pk-iconbtn pk-iconbtn--bar" type="button" data-pk-menu aria-label="Menü" aria-expanded="${open}">${icon("menu")}</button>
        <a class="pk-brand" href="/" data-go><img src="/ui/logos/patch.svg" alt=""><span>PK95 Patch</span></a>
        <span class="pk-tag pk-instance" data-inst${state.instance ? "" : " hidden"}>${esc(state.instance)}</span>
        ${state.demo ? `<span class="pk-tag pk-only-large" data-pk-tip="${state.locked ? "Beispieldaten" : "Simulierte Clients (PK95PATCH_DEMO=1)"}">Demo</span>` : ""}
      </div>
      <div>
        <a class="pk-iconbtn pk-iconbtn--bar pa-ind" href="/jobs?state=active" data-go data-job-ind ${tip("Laufende Aufträge")} hidden>${icon("sync")}<span class="pk-count pa-count--blue"></span></a>
        <a class="pk-iconbtn pk-iconbtn--bar pa-ind" href="/hosts?filter=security" data-go data-sec-ind ${tip("Clients mit Sicherheitsupdates")}>${icon("shield")}<span class="pk-count pa-count--yellow" hidden></span></a>
        ${themeBtn()}
        <details class="pk-menu"><summary class="pk-user"><span class="pk-avatar" aria-hidden="true">${esc((state.user || "?").slice(0, 2).toUpperCase())}</span><span class="pk-only-large">${esc(state.user)}</span></summary>
          <div class="pk-menu__box"><p><b>${esc(state.user)}</b></p>
            <a href="/settings/account" data-go>${icon("key")} Passwort und Passkeys</a><hr>
            <button type="button" data-logout>${icon("logout")} Abmelden</button></div></details>
      </div>
    </header>
    <div class="pk-frame">
      <nav class="pk-sidebar" aria-label="Hauptmenü">
        <ul class="pk-nav">${NAV.map((n) => n.head ? `<li class="pk-nav__head">${esc(n.head)}</li>`
    : `<li><a href="${n.path}" data-go${isHere(n.path) ? ' aria-current="page"' : ""}>${icon(n.icon)}<span>${esc(n.label)}</span></a></li>`).join("")}</ul>
        <a class="pk-sidebar__foot" href="/settings/update" data-go>PK95 Patch ${esc(verText())}</a>
      </nav>
      <div class="pk-scrim"></div>
      <main class="pk-main">${state.locked ? `<div class="pk-note pk-note--slim">${icon("info")}<div><b>Demo:</b> Alle Daten sind Beispieldaten, nichts davon ist echt. Du kannst alles ansehen, Speichern und Ändern ist gesperrt.</div></div>` : ""}<div class="pa-page" id="page"></div></main>
    </div>`);
  qs("[data-logout]").onclick = signOut;
  drawInd();
  pollOverview();
}

function setInstance(name) {
  state.instance = name || "";
  const t = qs("[data-inst]");
  if (t) { t.textContent = state.instance; t.hidden = !state.instance; }
  setTitle();
}
// setTitle names the browser tab: the app first, because a tab cuts off the end, then the page and the
// name of this installation. Without an argument the page stays the same.
function setTitle(page = state.page) {
  state.page = page;
  document.title = ["PK95 Patch", page, state.instance].filter(Boolean).join(" - ");
}

// The error at a field goes as soon as somebody corrects it, not only with the next try.
for (const ev of ["input", "change"]) document.addEventListener(ev, (e) => {
  const box = e.target.closest && e.target.closest("[data-field]"), slot = box && qs("[data-error]", box);
  if (!slot || slot.hidden) return;
  slot.hidden = true; slot.textContent = "";
  qsa(`[aria-describedby~="${CSS.escape(slot.id)}"]`, box).forEach((el) => { describeBy(el, slot.id, false); el.removeAttribute("aria-invalid"); });
});

// ---------- overview polling and the two signs in the bar ----------
let ovTimer = null;
async function loadOverview() {
  const r = await GET("/api/overview");
  state.ov = r; state.ovAt = Date.now();
  drawInd();
  return r;
}
async function pollOverview() {
  clearTimeout(ovTimer);
  if (!state.user || !qs("[data-sec-ind]")) return;
  if ((!document.hidden || !state.ov) && !state.lost && Date.now() - state.ovAt > 10000) { try { await loadOverview(); } catch (e) { /* keep last state */ } }
  clearTimeout(ovTimer);
  ovTimer = setTimeout(pollOverview, 15000);
}
function drawInd() {
  const o = state.ov, s = qs("[data-sec-ind]"), j = qs("[data-job-ind]");
  if (!o || !s) return;
  const sign = (a, n, text) => {
    const c = qs(".pk-count", a);
    c.hidden = !n; c.textContent = n > 99 ? "99+" : String(n);
    a.dataset.pkTip = text; a.setAttribute("aria-label", text);
  };
  const sec = int(o.totals.security), run = (o.running || []).length;
  sign(s, sec, sec ? `${plural(sec, "Client", "Clients")} mit Sicherheitsupdates` : "Keine offenen Sicherheitsupdates");
  j.hidden = !run;
  sign(j, run, run === 1 ? "1 Auftrag läuft oder wartet" : `${run} Aufträge laufen oder warten`);
}

// ---------- pages ----------
const PAGES = {};
const ROUTES = [
  [/^\/hosts\/[^/]+$/, "/hosts/:id"],
  [/^\/settings\/[a-z]+$/, "/settings"],
  [/^\/notifications\/[a-z]+$/, "/notifications"],
];
const route = (p) => PAGES[p] || PAGES[(ROUTES.find(([re]) => re.test(p)) || [])[1]];

// ERRORS: what happened and the one way on, as on the pages the server answers itself
// (errorTexts in internal/api/pages.go).
const ERRORS = {
  403: ["Kein Zugriff", "Diese Seite ist für dich gesperrt."],
  404: ["Diese Seite gibt es nicht", "Vielleicht wurde der Eintrag gelöscht oder die Adresse ist falsch geschrieben."],
  419: ["Die Seite ist abgelaufen", "Lade sie neu und versuch es dann noch einmal."],
  429: ["Zu viele Anfragen", "Bitte warte einen Moment und versuch es dann noch einmal."],
  500: ["Da ist etwas schiefgelaufen", "Der Fehler liegt an PK95 Patch, nicht an dir. Kommt er wieder, steht der Grund im Protokoll."],
};
function errorView(el, code, text = "") {
  const [title, std] = ERRORS[code] || ERRORS[500];
  const back = code === 403 || code === 404;
  setTitle(title);
  el.innerHTML = `<div class="pk-panel" data-error-page="${code}">${empty(title, esc(text || std), back ? `<a class="pk-btn" href="/" data-go>Zur Übersicht</a>` : `<button class="pk-btn" type="button" data-again>Erneut versuchen</button>`, back ? (code === 403 ? "lock" : "search") : "warn")}</div>`;
  const b = qs("[data-again]", el);
  if (b) b.onclick = () => render();
}

async function render(fresh = false) {
  clearTimeout(pageTimer);
  pageTick = pageFn = null;
  pageToken++;
  if (!state.user) {
    try {
      const s = await GET("/api/session");
      state.setup = s.setup; state.version = s.version || ""; state.user = s.user || null; state.passkeys = !!s.passkeys; state.demo = !!s.demo; state.locked = s.public_demo || null;
      setInstance(s.instance);
    } catch (e) {
      mount(sheet("Anmeldung", callout("red", "Keine Verbindung", esc(e.message), `<button class="pk-btn pk-btn--plain" type="button" data-again>Erneut versuchen</button>`)));
      qs("[data-again]").onclick = () => render();
      return;
    }
  }
  if (!state.user) { clearTimeout(ovTimer); state.ov = null; state.ovAt = 0; return state.setup ? setupPage() : loginPage(); }
  if (fresh === true || !qs(".pk-topbar")) shell();
  else qsa(".pk-nav a").forEach((a) => { if (isHere(a.getAttribute("href"))) a.setAttribute("aria-current", "page"); else a.removeAttribute("aria-current"); });
  const el = qs("#page");
  const token = pageToken;
  const here = NAV.find((n) => n.path && isHere(n.path));
  if (here) setTitle(here.label);
  const page = route(location.pathname);
  if (!page) return errorView(el, 404);
  try { await page(el, token); }
  catch (e) {
    if (token !== pageToken || !state.user) return;
    errorView(el, e.network ? 500 : e.status || 500, e.network ? e.message : [404, 429].includes(e.status) ? "" : e.status ? e.message : "");
    if (!e.status && !e.network) console.error(e);
  }
}

// pageBusy: somebody is working on the page, a live refresh would get in the way.
const pageBusy = () => state.lost || !!qs("dialog[open], .pk-popup:popover-open") || unsaved();
// every re-runs fn every ms while the page is shown and nobody works on it; also at once when the
// connection is back or the tab is looked at again. ms may be a function (adaptive interval).
// A page has one loop: a new call replaces the old one, even while its fn still waits for an answer.
let pageLoop = 0;
function every(ms, token, fn) {
  if (token !== pageToken) return;
  clearTimeout(pageTimer);
  const loop = ++pageLoop, on = () => token === pageToken && loop === pageLoop;
  let running = false;
  const wait = () => (typeof ms === "function" ? ms() : ms);
  const tick = async () => {
    clearTimeout(pageTimer);
    if (!on() || running) return;
    running = true;
    if (!document.hidden && !pageBusy()) { try { await fn(); } catch (e) { /* keep last view */ } }
    running = false;
    if (on()) pageTimer = setTimeout(tick, wait());
  };
  pageTick = tick; pageFn = fn;
  pageTimer = setTimeout(tick, wait());
}
// refreshPage loads the page again after something was done on it.
async function refreshPage() {
  try { await (pageFn ? pageFn() : render()); } catch (e) { toastErr(e); }
}
document.addEventListener("pk-online", () => {
  if (!state.user) { if (qs("[data-again]")) render(); return; }
  checkSession();
  if (qs("#page [data-error-page]")) render(); else if (pageTick) pageTick();
});

// ---------- blocks of the pages ----------
// sortTh: a heading that sorts its table (pk95-ui.js); th is a plain one.
const sortTh = (label, cls = "") => `<th${cls ? ` class="${cls}"` : ""}><button type="button">${esc(label)}</button></th>`;
const th = (label, cls = "") => `<th${cls ? ` class="${cls}"` : ""}>${label}</th>`;
// redraw replaces the content of box and keeps focus, opened parts and the order of the table.
function redraw(box, html) {
  const head = qs("th[aria-sort]", box), at = head && [head.cellIndex, head.getAttribute("aria-sort")];
  keepView(box, () => {
    box.innerHTML = html;
    const t = at && qs(".pk-table", box);
    if (t && t.tHead.rows[0].cells[at[0]]) pk95ui.sort(t, at[0], at[1]);
  });
}
const tableWrap = (head, rows, cls = "") => `<div class="pk-tablewrap"><table class="pk-table pk-table--stack${cls ? " " + cls : ""}"><thead><tr>${head}</tr></thead><tbody>${rows}</tbody></table></div>`;
// panel with a title; "flush" for tables and lists.
const panel = (title, body, { actions = "", flush = false, foot = "", count = "" } = {}) => `<section class="pk-panel${flush ? " pk-panel--flush" : ""}">${title || actions ? `<div class="pk-panel__head"><h2 class="pk-panel__title">${esc(title)}${count !== "" ? ` <span class="pk-muted">${esc(count)}</span>` : ""}</h2>${actions}</div>` : ""}${body}${foot ? `<div class="pk-panel__foot">${foot}</div>` : ""}</section>`;
const kv = (rows) => `<dl class="pk-kv">${rows.filter(Boolean).map(([k, v]) => `<div><dt>${esc(k)}</dt><dd>${v}</dd></div>`).join("")}</dl>`;
const searchBox = (attr, value, placeholder = "Suchen …") => `<label class="pk-search">${icon("search")}<input class="pk-input" type="search" ${attr} value="${esc(value)}" placeholder="${esc(placeholder)}" aria-label="${esc(placeholder.replace(/ …$/, ""))}"></label>`;
const selectBox = (attr, label, options, value) => `<select class="pk-input" ${attr} aria-label="${esc(label)}">${options.map(([v, l]) => `<option value="${esc(v)}"${String(v) === String(value) ? " selected" : ""}>${esc(l)}</option>`).join("")}</select>`;
// setOptions changes the options of a select without closing it while it is unchanged.
function setOptions(sel, options, value) {
  const html = options.map(([v, l]) => `<option value="${esc(v)}"${String(v) === String(value) ? " selected" : ""}>${esc(l)}</option>`).join("");
  if (sel.dataset.now === html) return;
  sel.innerHTML = html;
  sel.dataset.now = html;
}
// tabBar: tabs over one pane each; bindTabs calls fn(key) also for the arrow keys.
const tabBar = (label, list, cur, extra = () => "") => `<div class="pk-tabs" role="tablist" aria-label="${esc(label)}">${list.map(([k, l]) => `<button type="button" role="tab" data-tab="${k}" aria-selected="${k === cur}" tabindex="${k === cur ? 0 : -1}">${esc(l)}${extra(k)}</button>`).join("")}</div>`;
function bindTabs(root, fn) {
  const bar = qs(".pk-tabs", root);
  let cur = (qs('[aria-selected="true"]', bar) || { dataset: {} }).dataset.tab;
  const pick = () => { const b = qs('[role="tab"][aria-selected="true"]', bar); if (b && b.dataset.tab !== cur) { cur = b.dataset.tab; fn(cur); } };
  bar.addEventListener("click", () => setTimeout(pick));
  bar.addEventListener("keydown", () => setTimeout(pick));
}
// setQuery keeps the filters of a list in the address, for links and "back".
function setQuery(path, q) {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v) p.set(k, v);
  history.replaceState({}, "", path + (String(p) ? "?" + p : ""));
}
// formSubmit saves a form of a page; prefix = section of the error names (stripErr).
function formSubmit(form, fn, prefix) {
  form.onsubmit = async (e) => {
    e.preventDefault();
    try {
      showErrors(form, null);
      await busy(qs('button[type="submit"]', form), () => fn(formValues(form)));
      saved(form);
    } catch (err) { showErrors(form, prefix ? stripErr(err, prefix) : err); }
  };
}
const saveRow = (label = "Speichern", extra = "") => `<div class="pk-form__wide pk-actions pk-actions--end">${extra}<button class="pk-btn" type="submit">${esc(label)}</button></div>`;

// ---------- passkeys (WebAuthn) ----------
// The API carries binary values as base64url.
const b64dec = (s) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
const b64enc = (buf) => btoa(Array.from(new Uint8Array(buf), (b) => String.fromCharCode(b)).join("")).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
// passkeyProblem: why passkeys cannot work on this address or in this browser ("" = they can).
function passkeyProblem() {
  if (/^[\d.]+$|^\[/.test(location.hostname)) return "Passkeys brauchen einen Namen in der Adresszeile (z. B. patch.example.de). Mit einer IP-Adresse gehen sie nicht.";
  if (!window.isSecureContext) return "Passkeys brauchen HTTPS, diese Seite ist über HTTP geöffnet.";
  if (!window.PublicKeyCredential || !navigator.credentials) return "Dieser Browser unterstützt keine Passkeys.";
  return "";
}
function passkeyError(e) {
  if (!(e instanceof DOMException)) return e;
  if (e.name === "InvalidStateError") return new Error("Auf diesem Gerät oder in diesem Passwortmanager gibt es schon einen Passkey für dieses Konto.");
  if (e.name === "NotAllowedError" && !/certificate/i.test(e.message)) return new Error("Abgebrochen oder Zeit abgelaufen.");
  if (e.name === "NotAllowedError" || e.name === "SecurityError") return new Error("Der Browser erlaubt hier keine Passkeys. Dafür braucht die Adresse ein gültiges (nicht selbst signiertes) Zertifikat.");
  return new Error(`Passkey nicht möglich: ${e.message}`);
}
async function passkeyLogin() {
  const o = await POST("/api/login/passkey/begin");
  let c;
  try { c = await navigator.credentials.get({ publicKey: { challenge: b64dec(o.challenge), timeout: o.timeout, userVerification: "required" } }); }
  catch (e) { throw passkeyError(e); }
  const a = c.response;
  return POST("/api/login/passkey", { id: b64enc(c.rawId), client_data: b64enc(a.clientDataJSON), auth_data: b64enc(a.authenticatorData), signature: b64enc(a.signature), user_handle: a.userHandle ? b64enc(a.userHandle) : "" });
}
async function passkeyCreate(name, password) {
  const o = await POST("/api/account/passkeys/begin", { name, password });
  let c;
  try {
    c = await navigator.credentials.create({ publicKey: { challenge: b64dec(o.challenge), timeout: o.timeout, rp: { name: "PK95 Patch" },
      user: { id: b64dec(o.user_id), name: o.user, displayName: o.user }, pubKeyCredParams: o.algorithms.map((alg) => ({ type: "public-key", alg })),
      excludeCredentials: o.exclude.map((id) => ({ type: "public-key", id: b64dec(id) })), attestation: "none",
      authenticatorSelection: { residentKey: "required", requireResidentKey: true, userVerification: "required" } } });
  } catch (e) { throw passkeyError(e); }
  return POST("/api/account/passkeys", { name, client_data: b64enc(c.response.clientDataJSON), attestation: b64enc(c.response.attestationObject) });
}
// deviceName suggests a name for a new passkey.
const deviceName = () => ([[/iPhone/, "iPhone"], [/iPad/, "iPad"], [/Android/, "Android-Gerät"], [/Mac/, "Mac"], [/Windows/, "Windows-PC"], [/Linux/, "Linux-PC"]].find(([re]) => re.test(navigator.userAgent)) || [0, ""])[1];

// ---------- sign-in & set-up ----------
// The drawing next to the sheet from 1024 px on; the theme shows one of the two.
const PLAN = ["", "-dark"].map((x) => `<img class="pk-sheetpage__plan${x && " pk-sheetpage__plan--dark"}" src="/ui/plans/patch${x}.svg" alt="" width="760" height="596">`).join("");
const sheet = (title, body, foot = "") => `<div class="pk-sheetpage pk-sheetpage--plan">${themeBtn(" pk-sheetpage__corner")}
    <main class="pk-sheet"><div class="pk-sheet__strip"><span>${esc(title)}</span><span>${esc(verText())}</span></div>
      <div class="pk-sheet__body"><div><h1 class="pk-sheet__brand"><img src="/ui/logos/patch.svg" alt=""><span>PK95 Patch</span></h1>${state.instance ? `<p class="pk-muted">${esc(state.instance)}</p>` : ""}</div>${body}</div>
      ${foot ? `<div class="pk-sheet__foot">${foot}</div>` : ""}</main>${PLAN}</div>`;
// sheetForm binds the form of a sheet and puts the cursor into its first field.
function sheetForm(fn) {
  const form = qs(".pk-sheet form");
  formSubmit(form, fn);
  const first = qs("input", form);
  if (first) first.focus();
  return form;
}

function loginPage() {
  setTitle("Anmeldung");
  mount(sheet("Anmeldung", `<form novalidate>
      ${state.expired ? callout("yellow", "Deine Anmeldung ist abgelaufen", "Nach dem Anmelden geht es auf dieser Seite weiter.") : ""}
      ${formError()}
      ${state.locked ? `<div class="pk-note" role="note" data-demo-login><div><b>Demo</b>Alle Daten sind Beispieldaten. Die Felder sind schon ausgefüllt.
        <dl class="pk-note__list"><dt>Benutzer</dt><dd>${esc(state.locked.user)}</dd><dt>Passwort</dt><dd>${esc(state.locked.password)}</dd></dl></div></div>` : ""}
      ${field({ name: "username", label: "Benutzername", autocomplete: "username", value: state.locked?.user })}
      ${field({ name: "password", label: "Passwort", type: "password", autocomplete: "current-password", value: state.locked?.password })}
      <button class="pk-btn pk-btn--wide" type="submit">Anmelden</button>
      ${state.passkeys && !passkeyProblem() ? `<div class="pk-or">oder</div><button class="pk-btn pk-btn--plain pk-btn--wide" type="button" data-passkey>${icon("key")} Mit Passkey anmelden</button>` : ""}</form>`,
  "Updates für Linux- und Windows-Clients überwachen und automatisch installieren, mit Blick auf Sicherheitslücken und Support-Ende."));
  const form = sheetForm(async (v) => signedIn(await POST("/api/login", v), v.username));
  if (state.locked) qs("[type=submit]", form).focus(); // filled in already: no keyboard on a phone
  const pk = qs("[data-passkey]", form);
  if (pk) pk.onclick = async () => {
    showErrors(form, null);
    try { await busy(pk, async () => signedIn(await passkeyLogin())); } catch (err) { showErrors(form, err); }
  };
}

function setupPage() {
  setTitle("Ersteinrichtung");
  mount(sheet("Ersteinrichtung", `<form novalidate>
      <p class="pk-muted">Willkommen! Den Einrichtungscode findest du in der Datei <code>setup-code</code> im Datenverzeichnis oder im Protokoll des Containers:</p>${codeBlock("docker logs <Container>")}
      ${formError()}
      ${field({ name: "code", label: "Einrichtungscode", placeholder: "ABCD-EFGH", mono: true, required: true })}
      ${field({ name: "username", label: "Benutzername für dich", value: "admin", autocomplete: "username", required: true })}
      ${field({ name: "password", label: "Passwort", type: "password", hint: "Mindestens 10 Zeichen.", autocomplete: "new-password", required: true })}
      <button class="pk-btn pk-btn--wide" type="submit">Konto anlegen und starten</button></form>`,
  "Danach meldest du Clients über den Agent oder per SSH an und legst fest, wann Updates installiert werden."));
  sheetForm(async (v) => {
    const r = await POST("/api/setup", v);
    state.setup = false; history.replaceState({}, "", "/"); signedIn(r, v.username);
  });
}

document.addEventListener("DOMContentLoaded", () => render()); // when all files have added their pages
