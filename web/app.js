// The viewer around a shared page, and the list of pages. No framework: one
// file, DOM built with h().
"use strict";

const EMOJI = ["👍", "👎", "❤️", "🎉", "😄", "🤔", "👀", "🙏", "✅", "❌", "🔥", "🚀"];
const app = document.getElementById("app");
const put = (el, ...kids) => el.replaceChildren(...kids.flat().filter((k) => k != null && k !== false));

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else if (k in el && k !== "list") el[k] = v;
    else el.setAttribute(k, v);
  }
  el.append(...kids.flat(2).filter((k) => k != null && k !== false));
  return el;
}

async function api(method, path, body) {
  const res = await fetch("/api" + path, {
    method,
    headers: body ? { "Content-Type": "application/json" } : {},
    body: body ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return null;
  const data = await res.json();
  if (!res.ok) throw Object.assign(new Error(data.error), { status: res.status });
  return data;
}

function toast(text) {
  document.querySelector(".toast")?.remove();
  const t = h("div", { class: "toast", role: "status" }, text);
  document.body.append(t);
  setTimeout(() => t.remove(), 3500);
}
const fail = (e) => toast(e.message);

const handle = (name) => (name.includes("@") ? name : "@" + name);
function avatar(name) {
  let n = 0;
  for (const c of name) n = (n * 31 + c.charCodeAt(0)) % 360;
  const a = h("span", { class: "avatar", title: handle(name) }, name[0] || "?");
  a.style.background = `hsl(${n} 55% 45%)`;
  return a;
}
function ago(iso) {
  const s = (Date.now() - new Date(iso)) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + "m ago";
  if (s < 86400) return Math.floor(s / 3600) + "h ago";
  return Math.floor(s / 86400) + "d ago";
}
const when = (iso) => h("time", { title: new Date(iso).toLocaleString() }, ago(iso));

// Comment text: plain, with `code`, links and @mentions picked out.
function rich(text) {
  const out = [];
  const re = /(`[^`\n]+`)|(https?:\/\/[^\s)]+)|(@[a-zA-Z0-9_.-]+)/g;
  let last = 0;
  for (let m; (m = re.exec(text));) {
    out.push(text.slice(last, m.index));
    if (m[1]) out.push(h("code", null, m[1].slice(1, -1)));
    else if (m[2]) out.push(h("a", { href: m[2], target: "_blank", rel: "noreferrer" }, m[2]));
    else out.push(h("span", { class: "mention" + (m[3] === "@shelley" ? " agent" : "") }, m[3]));
    last = re.lastIndex;
  }
  out.push(text.slice(last));
  return out;
}

// --- popovers: one at a time ---
let pop = null;
function closePop() { pop?.remove(); pop = null; }
function openPop(el, anchor, place) {
  closePop();
  if (anchor === popShut) { popShut = null; return; }
  popBy = anchor;
  pop = el;
  document.body.append(el);
  const r = anchor instanceof Element ? anchor.getBoundingClientRect() : anchor;
  const w = el.offsetWidth, ht = el.offsetHeight;
  let left = place === "left" ? r.left : r.right - w;
  let top = r.bottom + 8;
  if (top + ht > innerHeight - 8) top = Math.max(8, r.top - ht - 8);
  el.style.left = Math.max(8, Math.min(left, innerWidth - w - 8)) + "px";
  el.style.top = top + "px";
  el.querySelector("[autofocus]")?.focus();
}
// A press outside closes it. When the press is on the button that opened
// it, the click that follows must not open it again.
let popBy = null, popShut = null;
document.addEventListener("mousedown", (e) => {
  popShut = null;
  if (!pop || pop.contains(e.target)) return;
  if (popBy?.contains?.(e.target)) popShut = popBy;
  closePop();
});
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape") return;
  if (pop) closePop(); else if (S.pin) setPin(false);
});

// ===================== dashboard =====================

async function dashboard() {
  const [me, list, notices] = await Promise.all([api("GET", "/me"), api("GET", "/artifacts"), api("GET", "/notices")]);
  const said = (n) => (n.agent ? "🐚 " : "") + ({ comment: "commented on", reply: "replied on", mention: "mentioned you on", failed: "could not answer a comment on", shared: "shared with you", record: "answered" })[n.kind];
  document.title = "spacecat";
  app.replaceChildren(h("div", { class: "dash" },
    brand(),
    h("h1", null, "Shared pages"),
    h("p", { class: "me" }, "You are ", h("b", null, handle(me.name)), ". ",
      me.name.includes("@")
        ? ["To see the pages of your own account on this machine, run ", h("code", null, "spacecat link"), " in a terminal there and open the link it prints."]
        : "Pages you published, and pages shared with you."),
    notices.length > 0 && h("section", { class: "news" },
      h("div", { class: "row" }, h("h2", null, "New for you"), h("span", { class: "spacer" }),
        h("button", { class: "btn", onclick: () => api("POST", "/notices/seen").then(dashboard, fail) }, "Mark all read")),
      notices.map((n) => h("a", { class: "item", href: `/@${n.owner}/${n.slug}` + (n.comment_id ? `?comment=${n.comment_id}` : "") },
        avatar(n.actor),
        h("div", { class: "main" },
          h("div", { class: "t" }, h("b", null, handle(n.actor)), " ", said(n), " ", h("b", null, n.title)),
          n.body && n.kind !== "shared" && n.kind !== "record" && h("div", { class: "d" }, n.body)),
        h("span", { class: "sub" }, ago(n.created_at))))),
    list.length === 0 && h("p", { class: "empty" }, "Nothing here yet. Ask Shelley to “share this page”, or press Share on a page it shows you."),
    list.map((a) => h("a", { class: "item", href: `/@${a.owner}/${a.slug}` },
      avatar(a.owner),
      h("div", { class: "main" },
        h("div", { class: "t" }, a.title),
        h("div", { class: "d" }, handle(a.owner), a.description ? " · " + a.description : "")),
      a.status && h("span", { class: "chip working" }, h("span", { class: "dot" }), "Shelley is working"),
      a.open_comments > 0 && h("span", { class: "chip" }, "💬 " + a.open_comments),
      a.records > 0 && h("span", { class: "chip" }, "📥 " + a.records),
      h("span", { class: "chip" }, a.access === "everyone" ? "🌐 Everyone" : a.role !== "owner" ? "👥 Shared with you" : a.shared ? "👥 Shared" : "🔒 Private"),
      h("span", { class: "sub" }, ago(a.updated_at)))),
  ));
}

// ===================== viewer =====================

const S = {
  path: "", me: null, art: null, threads: [], viewing: undefined, shown: null,
  rail: false, pin: false, showResolved: false, focus: null, frameReady: false,
};
let frame, barEl, railEl, overlayEl, stage, composerBox;

async function viewer(owner, slug) {
  S.path = `/a/${owner}/${slug}`;
  try {
    [S.me, S.art, S.threads] = await Promise.all([api("GET", "/me"), api("GET", S.path), api("GET", S.path + "/comments")]);
  } catch (e) {
    app.replaceChildren(h("div", { class: "dash" }, brand(), h("h1", null, "Can't open this page"), h("p", { class: "me" }, e.message), h("a", { href: "/" }, "Your shared pages")));
    return;
  }
  frame = h("iframe", { title: "Shared page", sandbox: "allow-scripts allow-forms allow-popups allow-downloads allow-modals", allow: "fullscreen; clipboard-write" });
  barEl = h("div", { class: "bar" });
  railEl = h("aside", { class: "rail hidden", "aria-label": "Comments" });
  overlayEl = h("div");
  stage = h("div", { class: "stage" }, frame, railEl);
  composerBox = h("textarea", { rows: 1, placeholder: "Comment on the page…", "aria-label": "Comment on the whole page" });
  mentions(composerBox);
  composerBox.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); post({ body: composerBox.value }).then(() => { composerBox.value = ""; }); }
  });
  app.replaceChildren(stage, barEl, overlayEl);
  const want = new URLSearchParams(location.search);
  if (want.get("comment")) {
    const id = Number(want.get("comment")); // a thread, or a reply in one
    S.rail = true;
    S.focus = S.threads.find((t) => t.id === id || t.replies.some((c) => c.id === id))?.id;
  }
  if (want.get("comments") === "show") S.rail = true;
  render();
  const events = new EventSource("/api" + S.path + "/events");
  events.addEventListener("change", refresh);
  api("POST", S.path + "/seen").catch(() => {});
  setInterval(() => S.art.status && renderOverlay(), 1000);
}

async function refresh() {
  try {
    [S.art, S.threads] = await Promise.all([api("GET", S.path), api("GET", S.path + "/comments")]);
  } catch (e) {
    if (e.status === 404) location.href = "/";
    return;
  }
  render();
  toFrame({ type: "records-changed" });
}

const toFrame = (m) => frame.contentWindow.postMessage({ shelleyShare: true, ...m }, "*");

// A page asks the viewer to load and save records for it. The page is not
// trusted: it can only reach its own records, and can save only right
// after the reader clicked or typed in it.
let toldSaved = false;
async function pageCall(m) {
  const rec = S.path + "/records";
  const write = m.op === "add" || m.op === "update" || m.op === "remove";
  if (write && !navigator.userActivation.isActive) throw new Error("A page can save only when its reader has just clicked or typed.");
  let out;
  if (m.op === "viewer") out = { name: S.me.name, role: S.art.role };
  else if (m.op === "list") out = await api("GET", rec + "?collection=" + encodeURIComponent(m.collection || ""));
  else if (m.op === "add") out = await api("POST", rec, { collection: String(m.collection), data: m.data });
  else if (m.op === "update") out = await api("PATCH", `${rec}/${Number(m.record)}`, { data: m.data });
  else if (m.op === "remove") out = await api("DELETE", `${rec}/${Number(m.record)}`);
  else throw new Error("Unknown call " + m.op);
  if (write && !toldSaved) { toldSaved = true; toast(`Saved to this page as ${handle(S.me.name)}`); }
  return out;
}

function render() {
  document.title = S.art.title;
  document.body.classList.toggle("rail-open", S.rail);
  if (S.viewing === undefined) S.viewing = S.art.draft && new URLSearchParams(location.search).has("draft") ? "draft" : null;
  if (S.viewing === "draft" && !S.art.draft) S.viewing = null;
  if (!S.art.version && S.art.draft) S.viewing = "draft"; // nothing else to show yet
  const version = S.viewing || S.art.version;
  const shown = version + (S.viewing === "draft" ? S.art.draft.created_at : "");
  if (shown !== S.shown) {
    S.shown = shown;
    S.frameReady = false;
    delete frame.dataset.ready;
    if (version) frame.src = `/c/@${S.art.owner}/${S.art.slug}/${version}/${location.hash}`;
  }
  renderBar(); renderRail(); renderOverlay(); pushState();
}

// What the page's own script needs to draw markers; no comment text goes in.
function pushState() {
  if (!S.frameReady) return;
  frame.contentWindow.postMessage({
    shelleyShare: true, type: "state", pin: S.pin, markers: true,
    threads: S.threads.filter((t) => t.block).map((t) => ({ id: t.id, block: t.block, quote: t.quote || "", resolved: t.resolved, count: 1 + t.replies.length })),
  }, "*");
}

window.addEventListener("message", (e) => {
  if (!frame || e.source !== frame.contentWindow || !e.data?.shelleyShare) return;
  const m = e.data;
  if (m.type === "ready") { S.frameReady = true; frame.dataset.ready = ""; pushState(); }
  if (m.type === "selection") frame.toggleAttribute("data-selection", m.on); // the reader has words selected, and is offered to quote them
  if (m.type === "down") closePop();
  if (m.type === "toggle-pin") setPin(!S.pin);
  if (m.type === "escape") { if (pop) closePop(); else setPin(false); }
  if (m.type === "open-thread") { S.rail = true; S.focus = m.id; render(); }
  if (m.type === "pin") pinComposer(m);
  if (m.type === "call") {
    pageCall(m).then((value) => toFrame({ type: "reply", id: m.id, ok: true, value }), (err) => toFrame({ type: "reply", id: m.id, ok: false, error: err.message }));
  }
  if (m.type === "open") follow(m);
  // The page keeps its view in its hash; mirror it so a copied link opens the same view.
  if (m.type === "hash" && /^(#.*)?$/.test(m.hash)) history.replaceState(null, "", location.pathname + location.search + m.hash);
});

// A link the reader clicked in the page: another shared page opens in this
// tab, another site in a new one that has no way back to the viewer.
function follow(m) {
  if (!navigator.userActivation.isActive) return toast("A page can open a link only when its reader clicks it.");
  const url = new URL(m.url);
  if (url.protocol !== "https:" && url.protocol !== "http:") return;
  if (url.origin === location.origin && !m.tab) location.assign(url);
  else window.open(url, "_blank", "noopener,noreferrer");
}

function setPin(on) { S.pin = on; render(); }

const canEdit = () => S.art.role === "owner" || S.art.role === "edit";
const openCount = () => S.threads.filter((t) => !t.resolved).length;

// The service's name and mark, as on the dashboard.
const brand = () => h("a", { class: "brand", href: "/" }, h("img", { src: "/static/cat.png", alt: "" }), "spacecat");

// The cat in flight, shown while a page is being made.
const flight = () => h("div", { class: "flight", "aria-hidden": "true" },
  [[12, 18], [78, 12], [55, 78], [90, 60], [30, 70], [40, 24]].map(([x, y], i) => h("i", { class: "star", style: `left:${x}%;top:${y}%;animation-delay:${i * 0.23}s` })),
  h("span", { class: "trail" }, Array.from({ length: 10 }, () => h("i"))),
  h("img", { src: "/static/cat.png", alt: "" }));

function renderBar() {
  const a = S.art;
  const n = openCount();
  put(barEl,
    h("a", { class: "logo", href: "/", title: "All shared pages", "aria-label": "All shared pages" }, h("img", { src: "/static/cat.png", alt: "" })),
    h("button", { class: "title", title: canEdit() ? "Rename" : a.title, onclick: canEdit() ? rename : null }, a.title),
    h("span", { class: "owner" }, handle(a.owner)),
    h("button", { class: "chip", title: "Who can open this. Opens sharing.", onclick: shareDialog },
      ...(a.access === "everyone" ? ["🌐", "Everyone here"] : a.shared ? ["👥", "Shared"] : ["🔒", "Private"])
        .map((t, i) => i ? h("span", { class: "wide" }, t) : t)),
    a.status && a.version > 0 && h("span", { class: "chip working wide", title: a.status.text }, h("span", { class: "dot" }), "Shelley is editing"),
    a.listening && canEdit() && a.version > 0 && h("button", { class: "chip", title: "Made up your mind? Ask Shelley for a briefing or a proposal that argues it, as a separate page.",
      "aria-label": "Argue a case from this report", onclick: argueDialog }, "📣", h("span", { class: "wide" }, " Argue a case")),
    a.listening && h("span", { class: "chip wide", title: "Mention @shelley in a comment and the conversation that made this page will get it." }, "🐚 @shelley listens"),
    h("span", { class: "spacer" }),
    a.version > 0 && h("button", { class: "chip wide", title: "Version history", onclick: versionsMenu }, S.viewing === "draft" ? "draft" : "v" + (S.viewing || a.version)),
    a.records > 0 && h("button", { class: "chip", title: "What readers saved through this page", onclick: recordsDialog }, "📥 ", a.records, h("span", { class: "wide" }, a.records === 1 ? " answer" : " answers")),
    h("button", { class: "icon", title: "Comments", "aria-label": `Comments, ${n} open`, onclick: () => { S.rail = !S.rail; render(); } },
      "💬", n > 0 && h("span", { class: "badge" }, n)),
    h("button", { class: "icon", title: "More", "aria-label": "More", onclick: moreMenu }, "⋯"),
    h("button", { class: "btn primary", onclick: shareDialog }, "Share"),
  );
}

async function rename() {
  const input = h("input", { class: "input", value: S.art.title, autofocus: true, "aria-label": "Title" });
  const save = async () => {
    try { S.art = await api("PATCH", S.path, { title: input.value }); closePop(); render(); } catch (e) { fail(e); }
  };
  input.addEventListener("keydown", (e) => e.key === "Enter" && save());
  openPop(h("div", { class: "pop" }, h("h2", null, "Rename"), h("div", { class: "row" }, input, h("button", { class: "btn primary", onclick: save }, "Save"))),
    barEl.querySelector(".title"), "left");
}

function copyLink(extra) {
  navigator.clipboard.writeText(location.origin + location.pathname + (extra || location.hash)).then(() => toast("Link copied"), () => toast(location.href));
}

function moreMenu(e) {
  const item = (label, fn) => h("button", { onclick: () => { closePop(); fn(); } }, label);
  openPop(h("div", { class: "pop menu" },
    item("Version history", () => versionsMenu({ currentTarget: e.currentTarget })),
    item("Copy link", () => copyLink()),
    item("Open without the viewer", () => window.open(frame.src, "_blank", "noopener")),
    S.art.role === "owner" && item("Delete this page…", confirmDelete),
  ), e.currentTarget);
}

// A report lays out the options; this asks its Shelley for a page that argues one.
function argueDialog(e) {
  const kind = (value, label, note, checked) => h("label", { class: "kind" },
    h("input", { type: "radio", name: "kind", value, checked }), h("span", null, h("b", null, label), " ", note));
  const what = h("textarea", { class: "input", rows: 3, "aria-label": "The case to make", placeholder: "The option or argument you chose, in your words" });
  const who = h("input", { class: "input", "aria-label": "Who it is for", placeholder: "Who it is for" });
  const send = () => {
    if (!what.value.trim()) return what.focus();
    const chosen = pop.querySelector("input[name=kind]:checked").value;
    const body = `@shelley Make a ${chosen} from this report, as a separate page.\nThe case to make: ${what.value.trim()}` + (who.value.trim() ? `\nFor: ${who.value.trim()}` : "");
    post({ body }).then(() => { closePop(); S.rail = true; render(); });
  };
  openPop(h("div", { class: "pop" }, h("h2", null, "Argue a case from this report"),
    h("p", { class: "sub" }, "This report stays as it is. Shelley writes a separate, private page that makes your case from what the report holds."),
    kind("briefing", "Briefing", "informs an audience so they can decide", true),
    kind("proposal", "Proposal", "asks for a decision"),
    what, who,
    h("div", { class: "row end" }, h("button", { class: "btn primary", onclick: send }, "Ask Shelley"))), e.currentTarget);
  what.focus();
}

// --- records ---

async function recordsDialog(e) {
  const anchor = e.currentTarget;
  const records = await api("GET", S.path + "/records").catch(fail);
  if (!records) return;
  const text = (v) => v == null ? "" : typeof v === "object" ? (Array.isArray(v) ? v.join(", ") : JSON.stringify(v)) : String(v);
  const tables = [...new Set(records.map((r) => r.collection))].map((name) => {
    const rows = records.filter((r) => r.collection === name);
    const keys = [...new Set(rows.flatMap((r) => Object.keys(r.data)))];
    const csv = [["who", "when", ...keys], ...rows.map((r) => [r.author, r.updated_at, ...keys.map((k) => text(r.data[k]))])]
      .map((row) => row.map((c) => `"${String(c).replaceAll('"', '""')}"`).join(",")).join("\n");
    return h("section", null,
      h("div", { class: "row" }, h("h3", null, name, " · ", rows.length), h("span", { class: "spacer" }),
        h("a", { class: "btn", download: `${S.art.slug}-${name}.csv`, href: URL.createObjectURL(new Blob([csv], { type: "text/csv" })) }, "Download CSV")),
      h("div", { class: "scroll" }, h("table", { class: "records" },
        h("thead", null, h("tr", null, h("th", null, "Who"), keys.map((k) => h("th", null, k)), h("th", null, "When"), h("th"))),
        h("tbody", null, rows.map((r) => h("tr", null,
          h("td", null, handle(r.author)), keys.map((k) => h("td", null, text(r.data[k]))), h("td", { class: "sub" }, ago(r.updated_at)),
          h("td", null, (canEdit() || r.author === S.me.name) && h("button", { class: "icon", title: "Delete this answer", "aria-label": "Delete this answer",
            onclick: (ev) => api("DELETE", `${S.path}/records/${r.id}`).then(() => ev.target.closest("tr").remove(), fail) }, "🗑"))))))));
  });
  openPop(h("div", { class: "pop wide-pop" },
    h("h2", null, "Answers"),
    h("p", { class: "sub" }, "What readers saved through this page. Everyone who can open the page can see these."),
    tables), anchor);
}

function confirmDelete() {
  openPop(h("div", { class: "pop" },
    h("h2", null, `Delete “${S.art.title}”?`),
    h("p", { class: "sub" }, "All its versions and comments go with it. This cannot be undone."),
    h("div", { class: "row" }, h("span", { class: "spacer" }),
      h("button", { class: "btn", onclick: closePop }, "Cancel"),
      h("button", { class: "btn danger", onclick: () => api("DELETE", S.path).then(() => { location.href = "/"; }, fail) }, "Delete")),
  ), barEl.querySelector(".btn.primary"));
}

// --- sharing ---

function shareDialog() {
  const a = S.art;
  const owner = a.role === "owner";
  const anchor = barEl.querySelector(".btn.primary");
  const who = h("input", { class: "input", placeholder: "username, or tailnet login", autofocus: true, "aria-label": "Who to add" });
  const role = h("select", { class: "select", "aria-label": "Role" }, h("option", { value: "view" }, "Can view"), h("option", { value: "edit" }, "Can edit"));
  const apply = (p) => p.then((art) => { S.art = art; render(); shareDialog(); }, fail);
  const add = () => who.value.trim() && apply(api("PUT", S.path + "/grants", { principal: who.value, role: role.value }));
  who.addEventListener("keydown", (e) => e.key === "Enter" && add());
  const access = h("select", { class: "select", "aria-label": "General access", onchange: () => apply(api("PATCH", S.path, { access: access.value })) },
    h("option", { value: "restricted" }, "🔒 Restricted"), h("option", { value: "everyone" }, "🌐 Everyone here"));
  access.value = a.access;
  access.disabled = !owner;
  openPop(h("div", { class: "pop" },
    h("h2", null, `Share “${a.title}”`),
    owner && h("div", { class: "row" }, who, role, h("button", { class: "btn primary", onclick: add }, "Add")),
    h("div", { class: "label" }, "People with access"),
    h("div", { class: "person" }, avatar(a.owner), h("span", { class: "who" }, handle(a.owner)), h("span", { class: "sub" }, "Owner")),
    owner
      ? (a.grants || []).map((g) => {
        const sel = h("select", { class: "select", "aria-label": "Role of " + g.principal,
          onchange: () => apply(api("PUT", S.path + "/grants", { principal: g.principal, role: sel.value })) },
        h("option", { value: "view" }, "Can view"), h("option", { value: "edit" }, "Can edit"));
        sel.value = g.role;
        return h("div", { class: "person" }, avatar(g.principal), h("span", { class: "who" }, handle(g.principal)), sel,
          h("button", { class: "icon", title: "Remove " + handle(g.principal), "aria-label": "Remove " + handle(g.principal),
            onclick: () => apply(api("DELETE", S.path + "/grants/" + encodeURIComponent(g.principal))) }, "✕"));
      })
      : h("div", { class: "person" }, avatar(S.me.name), h("span", { class: "who" }, handle(S.me.name) + " (you)"), h("span", { class: "sub" }, "Can " + a.role)),
    h("div", { class: "label" }, "General access"),
    h("div", { class: "row" }, access, h("span", { class: "sub" },
      a.access === "everyone" ? "Anyone who can reach this service can view and comment." : "Only the people added can open it.")),
    h("div", { class: "row", style: "margin-top:18px" },
      h("button", { class: "btn", onclick: () => copyLink() }, "🔗 Copy link"), h("span", { class: "spacer" }),
      h("button", { class: "btn primary", onclick: closePop }, "Done")),
  ), anchor);
}

// --- versions ---

async function versionsMenu(e) {
  const anchor = e.currentTarget;
  const list = await api("GET", S.path + "/versions");
  openPop(h("div", { class: "pop" },
    h("h2", null, "Version history"),
    list.map((v, i) => h("div", { class: "version", role: "button", tabindex: 0, onclick: () => { S.viewing = i === 0 ? null : v.number; closePop(); render(); } },
      avatar(v.author),
      h("div", { class: "who" },
        h("div", null, h("b", null, "v" + v.number), v.message ? " · " + v.message : "", " ", i === 0 && h("span", { class: "tag latest" }, "LATEST")),
        h("div", { class: "sub" }, handle(v.author), v.agent ? " · Shelley" : "", " · ", ago(v.created_at), " · ", new Date(v.created_at).toLocaleString()))))),
  anchor);
}

function renderOverlay() {
  const a = S.art;
  const kids = [];
  const draftDo = (method, path, done) => api(method, S.path + path).then(() => { S.viewing = null; toast(done); return refresh(); }, fail);
  const draftActions = () => [
    h("button", { class: "link", onclick: () => draftDo("POST", "/draft/publish", "Published as a new version") }, a.version ? "Publish as v" + (a.version + 1) : "Publish"),
    h("button", { class: "link muted", onclick: () => draftDo("DELETE", "/draft", "Draft discarded") }, "Discard")];
  if (S.viewing === "draft") {
    kids.push(h("div", { class: "banner draft", role: "status" },
      h("span", null, h("b", null, "This is a draft"), ` by ${handle(a.draft.author)}${a.draft.agent ? "’s Shelley" : ""}, ${ago(a.draft.created_at)}. Only you and editors see it.`),
      draftActions(),
      a.version > 0 && h("button", { class: "link muted", onclick: () => { S.viewing = null; render(); } }, "Back to published")));
  } else if (a.draft && !S.viewing) {
    kids.push(h("div", { class: "banner draft", role: "status" },
      h("span", null, h("b", null, "A draft is waiting"), ` · ${a.draft.message || "no note"} · ${a.draft.changed}`),
      h("button", { class: "link", onclick: () => { S.viewing = "draft"; render(); } }, "Look at it"),
      draftActions()));
  } else if (S.viewing) {
    kids.push(h("div", { class: "banner", role: "status" },
      h("span", null, h("b", null, `Viewing v${S.viewing}`), ". Comments still apply to the latest version."),
      canEdit() && h("button", { class: "link", onclick: () => api("POST", S.path + "/restore", { version: S.viewing }).then(() => { S.viewing = null; toast("Restored as a new version"); }, fail) }, "Restore this version"),
      h("button", { class: "link", onclick: () => { S.viewing = null; render(); } }, "Back to latest")));
  } else if (S.pin) {
    kids.push(h("div", { class: "hint", role: "status" },
      h("span", null, h("b", null, "Click"), " anything to pin a comment · ", h("b", null, "Select words"), " to quote them"),
      h("button", { class: "link", onclick: () => setPin(false) }, "Done")));
  }
  if (a.version === 0 && !a.draft) {
    const st = a.status || { text: "Getting started", done: [], since: a.updated_at };
    const secs = Math.max(0, Math.floor((Date.now() - new Date(st.since)) / 1000));
    kids.push(h("div", { class: "working-card" }, h("div", { class: "card" },
      flight(),
      h("h1", null, "Shelley is working on it"),
      h("div", { class: "sub" }, a.title, a.description ? " — " + a.description : ""),
      h("div", { class: "step" }, st.text, "…"),
      h("ul", null, st.done.map((d) => h("li", null, "✓ " + d))),
      h("p", { class: "sub" }, `${Math.floor(secs / 60)}:${String(secs % 60).padStart(2, "0")} · this page fills in by itself`))));
  }
  // The round button turns on choosing a spot to comment on; beside it, what waits for the reader.
  if (a.version > 0 || a.draft) {
    const n = openCount(), qs = a.questions || [];
    const research = qs.filter((q) => q.research).length, plain = qs.length - research;
    const waiting = [plain && `${plain} ${plain === 1 ? "question" : "questions"} for you`, research && `${research} to research`].filter(Boolean).join(" · ");
    kids.push(h("div", { class: "fab-row" },
      !S.rail && qs.length > 0 && h("button", { class: "fab-pill ask", onclick: () => { S.rail = true; S.focus = qs[0].id; render(); } }, "🐚 Shelley has ", waiting, " ›"),
      !S.rail && S.pin && n > 0 && h("button", { class: "fab-pill", onclick: () => { S.rail = true; render(); } }, `${n} ${n === 1 ? "comment" : "comments"} ›`),
      h("button", { class: "fab" + (S.pin ? " on" : ""), title: S.pin ? "Stop choosing (Esc)" : "Comment on anything: click it, or select words (C)",
        "aria-label": "Comment on anything", "aria-pressed": String(S.pin), onclick: () => setPin(!S.pin) },
      bubbleIcon(), n > 0 && h("span", { class: "badge" }, n))));
  }
  put(overlayEl, kids);
}

function bubbleIcon() {
  const el = h("span", { class: "bubble", "aria-hidden": "true" });
  el.innerHTML = '<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M21 11.5a8.4 8.4 0 0 1-12.3 7.4L3 21l2.1-5.7A8.4 8.4 0 1 1 21 11.5z"/><path d="M8.5 10h7M8.5 13.5h4.5"/></svg>';
  return el;
}

// --- comments ---

async function post(c) {
  if (!c.body.trim()) return;
  try {
    const made = await api("POST", S.path + "/comments", c);
    await refresh();
    S.focus = made.parent_id || made.id; // show it, and Shelley working on it
    renderRail();
  } catch (e) { fail(e); throw e; }
}

// Typing @ in a comment box offers the page's Shelley and its people.
let mentionList;
function mentions(box) {
  let at = -1, pick = 0, shown = [];
  const close = () => { mentionList?.remove(); mentionList = null; at = -1; };
  const choose = (c) => {
    const end = box.selectionStart;
    box.setRangeText("@" + c.name + " ", at, end, "end");
    box.dispatchEvent(new Event("input", { bubbles: true }));
    close();
  };
  const draw = () => {
    mentionList?.remove();
    const r = box.getBoundingClientRect();
    mentionList = h("div", { class: "pop menu mentions", role: "listbox", "aria-label": "Mention" },
      shown.map((c, i) => h("button", { role: "option", "aria-selected": String(i === pick), class: i === pick ? "on" : "",
        // Not a press outside the popover the box may be in: keep it open.
        onmousedown: (e) => { e.preventDefault(); e.stopPropagation(); choose(c); } },
      c.agent ? h("span", { class: "avatar shell" }, "🐚") : avatar(c.name), h("b", null, "@" + c.name), h("span", { class: "sub" }, c.note))));
    document.body.append(mentionList);
    const hgt = mentionList.offsetHeight;
    mentionList.style.left = Math.max(8, Math.min(r.left, innerWidth - mentionList.offsetWidth - 8)) + "px";
    mentionList.style.top = (r.top - hgt - 6 > 8 ? r.top - hgt - 6 : r.bottom + 6) + "px";
  };
  box.addEventListener("input", () => {
    const m = /(^|[\s(])@([\w.@-]*)$/.exec(box.value.slice(0, box.selectionStart));
    if (!m) return close();
    at = box.selectionStart - m[2].length - 1;
    const all = [
      S.art.listening && { name: "shelley", agent: true, note: S.art.role === "view" ? `once ${handle(S.art.owner)} agrees` : "this page's agent" },
      ...[...new Set([...S.art.people, ...S.threads.flatMap((t) => [t, ...t.replies]).map((c) => c.author)])]
        .filter((n) => n !== S.me.name).map((n) => ({ name: n, note: n === S.art.owner ? "owner" : S.art.people.includes(n) ? "can open this page" : "commented here" })),
    ].filter(Boolean);
    shown = all.filter((c) => c.name.toLowerCase().startsWith(m[2].toLowerCase()));
    if (!shown.length) return close();
    pick = Math.min(pick, shown.length - 1);
    draw();
  });
  box.addEventListener("keydown", (e) => {
    if (!mentionList || at < 0) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") pick = (pick + (e.key === "ArrowDown" ? 1 : shown.length - 1)) % shown.length;
    else if (e.key === "Enter" || e.key === "Tab") choose(shown[pick]);
    else if (e.key === "Escape") close();
    else return;
    e.preventDefault();
    e.stopImmediatePropagation();
    if (mentionList) draw();
  });
  box.addEventListener("blur", close);
}

function pinComposer(m) {
  const fr = frame.getBoundingClientRect();
  const rect = { left: fr.left + m.rect.left, right: fr.left + Math.max(m.rect.right, m.rect.left + 340), top: fr.top + m.rect.top, bottom: fr.top + m.rect.bottom };
  const box = h("textarea", { rows: 2, placeholder: "Comment… @shelley asks the agent", autofocus: true, "aria-label": "Comment" });
  mentions(box);
  const send = () => post({ block: m.block, block_text: m.blockText, quote: m.quote, body: box.value }).then(() => { closePop(); S.rail = true; setPin(false); });
  box.addEventListener("keydown", (e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); send(); } });
  openPop(h("div", { class: "pop pin-composer" },
    h("div", { class: "where" }, h("span", { class: "blk" }, m.block ? "ON" : "WHOLE PAGE"), m.block && h("q", null, m.quote || m.blockText)),
    box,
    h("div", { class: "foot" }, h("span", null, "↵ post · esc cancel"), h("button", { class: "btn primary small", onclick: send }, "Post")),
  ), rect, "left");
}

function commentEl(c, thread) {
  const mine = (r) => r.by.includes(S.me.name);
  const react = (emoji) => api("POST", `${S.path}/comments/${c.id}/reactions`, { emoji }).catch(fail);
  return h("div", { class: "comment" },
    h("div", { class: "head" }, avatar(c.author), h("b", null, handle(c.author)),
      c.agent && h("span", { class: "tag", title: `Posted by ${handle(c.author)}'s Shelley` }, "AGENT"), when(c.created_at)),
    h("div", { class: "body" }, rich(c.body)),
    h("div", { class: "acts" },
      c.reactions.map((r) => h("button", { class: "react" + (mine(r) ? " mine" : ""), title: r.by.map(handle).join(", "), onclick: () => react(r.emoji) }, `${r.emoji} ${r.by.length}`)),
      h("button", { class: "link muted", "aria-label": "Add a reaction", onclick: (e) => openPop(h("div", { class: "pop emoji" },
        EMOJI.map((x) => h("button", { "aria-label": x, onclick: () => { closePop(); react(x); } }, x))), e.currentTarget, "left") }, "☺ React"),
      c === thread && h("button", { class: "link muted", onclick: () => api("PATCH", `${S.path}/comments/${c.id}`, { resolved: !c.resolved }).catch(fail) }, c.resolved ? "Reopen" : "Resolve"),
      c === thread && h("button", { class: "link muted", onclick: () => copyLink("?comment=" + c.id) }, "Copy link"),
      (c.author === S.me.name || S.art.role === "owner") && h("button", { class: "link muted", onclick: () => api("DELETE", `${S.path}/comments/${c.id}`).catch(fail) }, "Delete"),
      // Shelley acts with its owner's powers, so a reader's request waits for the owner.
      c.asked && c.answered && h("span", { class: "sub", title: "The conversation that made this page took this and finished" }, "🐚 Shelley took it"),
      !c.asked && S.art.listening && S.art.role === "owner" && !(c.agent && c.author === S.art.owner)
        && h("button", { class: "link", onclick: () => api("POST", `${S.path}/comments/${c.id}/ask`).catch(fail) }, "Send to Shelley"),
      !c.asked && S.art.listening && S.art.role !== "owner" && c.body.includes("@shelley")
        && h("span", { class: "sub" }, `Waiting for ${handle(S.art.owner)} to pass it to Shelley`)));
}

const drafts = new Map(); // thread id -> reply being typed, kept across redraws

function threadEl(t) {
  const reply = h("textarea", { rows: 1, placeholder: "Reply… @ names a person or Shelley", "aria-label": "Reply", value: drafts.get(t.id) || "" });
  mentions(reply);
  const all = [t, ...t.replies];
  const asked = all.filter((c) => c.asked && !c.answered && !c.failed);
  const failed = all.filter((c) => c.asked && !c.answered && c.failed);
  // Shelley's turn ended and it said nothing here after the last thing it was asked.
  const last = all.findLast((c) => c.asked);
  const silent = last && last.answered && !all.some((c) => c.agent && c.id > last.id);
  const retry = () => Promise.all(failed.map((c) => api("POST", `${S.path}/comments/${c.id}/retry`))).then(refresh, fail);
  reply.addEventListener("input", () => drafts.set(t.id, reply.value));
  reply.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); drafts.delete(t.id); post({ parent_id: t.id, body: reply.value }); }
  });
  return h("div", { class: "thread" + (S.focus === t.id ? " focus" : ""), "data-thread": t.id },
    t.resolved && h("div", { class: "resolvedbar" }, "✔ Resolved"),
    t.block && h("button", { class: "where", title: "Show on the page",
      onclick: () => frame.contentWindow.postMessage({ shelleyShare: true, type: "scroll-to", block: t.block }, "*") },
    h("span", { class: "blk" }, "ON"), h("q", null, t.quote || t.block_text || t.block), "↗"),
    t.research && h("div", { class: "research", title: "Shelley keeps this page from a conversation it only reads. Finding this out is work for that conversation." },
      h("b", null, "Needs research"), t.handed ? " · asked in the conversation behind this page" : " · ask for it in the conversation behind this page, then update the page"),
    commentEl(t, t),
    t.replies.length > 0 && h("div", { class: "replies" }, t.replies.map((r) => commentEl(r, t))),
    asked.length > 0 && h("div", { class: "shelley-working", role: "status" }, "🐚 ",
      asked.some((c) => c.delivered) ? "Shelley is working" : "Reaching Shelley", h("span", { class: "dots", "aria-hidden": "true" }, h("i"), h("i"), h("i"))),
    failed.length > 0 && h("div", { class: "shelley-failed", role: "status" }, h("span", null, "🐚 Shelley could not answer: ", failed[0].failed),
      S.art.role === "owner" && h("button", { class: "link", onclick: retry }, "Try again")),
    asked.length === 0 && failed.length === 0 && silent && h("div", { class: "shelley-silent" }, "🐚 Shelley finished without replying here"),
    h("div", { style: "margin-top:8px" }, reply));
}

function renderRail() {
  railEl.classList.toggle("hidden", !S.rail);
  if (!S.rail) return;
  const typing = railEl.contains(document.activeElement) && document.activeElement.tagName === "TEXTAREA" ? document.activeElement : null;
  const typingIn = typing?.closest("[data-thread]")?.dataset.thread;
  const scroll = railEl.querySelector(".threads")?.scrollTop;
  const open = S.threads.filter((t) => !t.resolved), done = S.threads.filter((t) => t.resolved);
  const pinSwitch = h("input", { type: "checkbox", checked: S.pin, onchange: () => setPin(pinSwitch.checked) });
  put(railEl,
    h("header", null, `Comments (${open.length})`, h("span", { class: "spacer" }),
      h("label", { class: "switch" }, pinSwitch, "Pin comments"),
      h("button", { class: "icon", title: "Close", "aria-label": "Close comments", onclick: () => { S.rail = false; render(); } }, "✕")),
    h("div", { class: "threads" },
      S.threads.length === 0 && h("div", { class: "empty" }, h("p", null, h("b", null, "Three ways to comment")),
        "Comment on a spot (the round button, or press C), select words to quote them, or write about the whole page below."),
      S.threads.length > 0 && open.length === 0 && h("div", { class: "empty" }, "✔ Nothing open — every thread here is resolved."),
      open.map(threadEl),
      done.length > 0 && h("button", { class: "divider", onclick: () => { S.showResolved = !S.showResolved; renderRail(); } },
        `${S.showResolved ? "▾" : "▸"} RESOLVED (${done.length})`),
      (S.showResolved || done.some((t) => t.id === S.focus)) && done.map(threadEl)),
    h("div", { class: "composer" }, composerBox, h("div", { class: "foot" }, h("span", null, "↵ post · shift+↵ new line"),
      S.art.listening && h("span", null, "@shelley asks the agent"))),
  );
  if (scroll != null) railEl.querySelector(".threads").scrollTop = scroll;
  if (typing === composerBox) composerBox.focus();
  else if (typingIn) railEl.querySelector(`[data-thread="${typingIn}"] textarea`)?.focus();
  if (S.focus) {
    railEl.querySelector(`[data-thread="${S.focus}"]`)?.scrollIntoView({ block: "nearest" });
    const t = S.threads.find((x) => x.id === S.focus);
    if (t?.block && S.frameReady) frame.contentWindow.postMessage({ shelleyShare: true, type: "scroll-to", block: t.block }, "*");
    setTimeout(() => { S.focus = null; }, 0);
  }
}

// --- start ---
const m = location.pathname.match(/^\/(@[^/]+)\/([^/]+)$/);
(m ? viewer(m[1], m[2]) : dashboard()).catch((e) => { app.textContent = e.message; });
