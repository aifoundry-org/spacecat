// The explorer kit. A page copies this file beside itself (`spacecat kit`)
// and marks plain tables: <div data-kit="gallery" id="kits"><table>…. Each
// table is the data; the kit draws a form the reader can explore, and keeps
// the table one click away. With no script the tables still show.
(() => {
  "use strict";
  const Kit = (window.Kit = { hosts: [], errors: [] });
  const fail = (host, msg) => { Kit.errors.push(`#${host.id || "?"}: ${msg}`); console.error("kit: #" + (host.id || "?") + ": " + msg); };
  const el = (tag, attrs, ...kids) => {
    const e = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) if (k === "html") e.innerHTML = v; else if (v !== null && v !== false) e.setAttribute(k, v === true ? "" : v);
    for (const k of kids) if (k !== null && k !== undefined && k !== false) e.append(k);
    return e;
  };
  const slug = (s) => s.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "").slice(0, 48) || "x";
  const num = (s) => { const m = /-?\d[\d,]*\.?\d*/.exec(String(s).replace(/\u2212/g, "-")); return m ? parseFloat(m[0].replace(/,/g, "")) : NaN; };
  const fmt = (v) => (Math.abs(v) >= 100 ? Math.round(v) : Math.round(v * 10) / 10).toLocaleString("en");
  const list = (host, name) => (host.dataset[name] || "").split(",").map((s) => s.trim()).filter(Boolean);

  // read turns the host's table into columns and rows.
  function read(host) {
    const table = host.querySelector("table");
    if (!table || !table.tHead || !table.tBodies[0]) return fail(host, "needs a <table> with <thead> and <tbody>");
    const cols = [...table.tHead.rows[0].cells].map((th, i) => ({ i, name: th.textContent.trim(), detail: th.hasAttribute("data-detail") }));
    const rows = [...table.tBodies[0].rows].map((tr) => ({ tr, html: [...tr.cells].map((td) => td.innerHTML.trim()), text: [...tr.cells].map((td) => td.textContent.replace(/\s+/g, " ").trim()) }));
    if (!rows.length) return fail(host, "the table has no rows");
    const seen = {};
    for (const r of rows) {
      let s = slug(r.text[0]);
      if (seen[s]) s += "-" + ++seen[s]; else seen[s] = 1;
      r.slug = s; r.id = host.id + "--" + s;
    }
    const col = (name) => cols.find((c) => c.name.toLowerCase() === name.toLowerCase());
    const wrap = el("div", { class: "kit-table", hidden: true });
    table.before(wrap); wrap.append(table);
    return { table, wrap, cols, rows, col };
  }
  // record lists every column of a row: what a reader sees on opening it.
  const record = (d, r, skip) => el("dl", {}, ...d.cols.filter((c) => c.i !== skip && r.html[c.i]).flatMap((c) => [el("dt", {}, c.name), el("dd", { html: r.html[c.i] })]));
  const panel = (title, ...body) => {
    const p = el("div", { class: "kit-detail", role: "region", "aria-label": title }, el("button", { class: "kit-close", "aria-label": "Close" }, "\u00d7"), el("h4", {}, title), ...body);
    p.querySelector(".kit-close").onclick = () => p.dispatchEvent(new Event("kit:close"));
    return p;
  };
  const address = (id) => { history.replaceState(null, "", id ? "#" + id : location.pathname + location.search); document.dispatchEvent(new Event("share:hash")); };
  const sortable = (d) => {
    [...d.table.tHead.rows[0].cells].forEach((th, i) => {
      th.tabIndex = 0; th.setAttribute("role", "button");
      const sort = () => {
        const dir = th.getAttribute("aria-sort") === "ascending" ? -1 : 1;
        for (const o of th.parentNode.cells) o.removeAttribute("aria-sort");
        th.setAttribute("aria-sort", dir > 0 ? "ascending" : "descending");
        const numeric = d.rows.every((r) => !r.text[i] || !isNaN(num(r.text[i])));
        const sorted = [...d.rows].sort((a, b) => dir * (numeric ? (num(a.text[i]) || 0) - (num(b.text[i]) || 0) : a.text[i].localeCompare(b.text[i])));
        for (const r of sorted) d.table.tBodies[0].append(r.tr);
      };
      th.onclick = sort; th.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); sort(); } };
    });
  };

  const forms = {
    // gallery: many like things. Cards or, with data-compact, chips; filter
    // chips per facet column; with data-group, one band per group.
    gallery(host, d) {
      const values = (r, c) => r.text[c.i].split(/[,;]/).map((s) => s.trim()).filter(Boolean);
      // With no filters named, columns of a few repeating short values serve.
      const repeats = (c) => { const n = new Set(d.rows.flatMap((r) => values(r, c))).size; return n > 1 && n <= 8 && n <= d.rows.length / 2 && d.rows.every((r) => r.text[c.i].length <= 28); };
      const facets = host.hasAttribute("data-facets") ? list(host, "facets").map((n) => d.col(n) || fail(host, `no column "${n}" to filter by`)).filter(Boolean) : d.cols.filter((c) => c.i > 0 && c.name !== host.dataset.group && repeats(c)).slice(0, 2);
      const group = host.dataset.group ? d.col(host.dataset.group) : null;
      if (host.dataset.group && !group) fail(host, `no column "${host.dataset.group}" to group by`);
      const compact = host.hasAttribute("data-compact");
      const on = facets.map(() => new Set());
      const search = el("input", { type: "search", placeholder: `Search ${d.rows.length}`, "aria-label": "Search" });
      const count = el("span", { class: "kit-count", "aria-live": "polite" });
      const view = el("button", { class: "kit-view", "aria-pressed": "false" }, "Show as table");
      const bar = el("div", { class: "kit-bar" }, d.rows.length > 8 ? search : null);
      const grid = el("div", { class: "kit-grid" + (compact ? " kit-compact" : "") });
      facets.forEach((c, f) => {
        const tally = new Map();
        for (const r of d.rows) for (const v of values(r, c)) tally.set(v, (tally.get(v) || 0) + 1);
        const box = el("div", { class: "kit-facet", role: "group", "aria-label": c.name }, el("span", {}, c.name));
        for (const [v, n] of [...tally].sort((a, b) => b[1] - a[1])) {
          const b = el("button", { "aria-pressed": "false", "data-value": v }, v, el("i", {}, String(n)));
          b.onclick = () => { on[f].has(v) ? on[f].delete(v) : on[f].add(v); b.setAttribute("aria-pressed", String(on[f].has(v))); draw(); };
          box.append(b);
        }
        bar.append(box);
      });
      bar.append(count, view);
      let open = null;
      const cards = new Map();
      // A card carries the columns that are short; the rest wait for a click.
      const typical = (c) => d.rows.map((r) => r.text[c.i].length).sort((a, b) => a - b)[d.rows.length >> 1];
      const brief = d.cols.filter((c) => c.i > 0 && !c.detail && c !== group && !facets.includes(c) && typical(c) <= 40);
      for (const r of d.rows) {
        const shown = brief.slice(0, compact ? 0 : 3);
        const card = el("button", { class: "kit-card", id: r.id, "data-part": host.id + "/" + r.slug, "aria-expanded": "false" }, el("b", {}, r.text[0]),
          ...shown.filter((c) => r.text[c.i]).map((c) => el("span", {}, el("em", {}, c.name + " "), r.text[c.i])),
          compact ? null : el("span", { class: "kit-tags" }, ...facets.flatMap((c) => values(r, c).map((v) => el("i", {}, v)))));
        card.onclick = () => show(open === r ? null : r);
        cards.set(r, card);
      }
      const visible = (r) => facets.every((c, f) => !on[f].size || values(r, c).some((v) => on[f].has(v))) && (!search.value || r.text.join(" ").toLowerCase().includes(search.value.toLowerCase()));
      function draw() {
        grid.replaceChildren();
        const rows = d.rows.filter(visible);
        for (const r of d.rows) r.tr.hidden = !rows.includes(r);
        const bands = new Map();
        for (const r of rows) { const g = group ? r.text[group.i] : ""; if (!bands.has(g)) bands.set(g, []); bands.get(g).push(r); }
        for (const [g, rs] of bands) {
          if (group) grid.append(el("h4", { class: "kit-band" }, g, el("i", {}, String(rs.length))));
          for (const r of rs) {
            grid.append(cards.get(r));
            cards.get(r).setAttribute("aria-expanded", String(open === r));
            if (open === r) { const p = panel(r.text[0], record(d, r, 0)); p.addEventListener("kit:close", () => show(null)); grid.append(p); }
          }
        }
        if (!rows.length) grid.append(el("p", { class: "kit-none" }, "Nothing matches. Clear a filter."));
        count.textContent = rows.length === d.rows.length ? `${rows.length}` : `${rows.length} of ${d.rows.length}`;
      }
      function show(r) { open = r; draw(); address(r && r.id); if (r) cards.get(r).focus(); }
      search.oninput = draw;
      view.onclick = () => { const t = d.wrap.hidden; d.wrap.hidden = !t; grid.hidden = t; view.setAttribute("aria-pressed", String(t)); view.textContent = t ? "Show as cards" : "Show as table"; };
      host.prepend(bar, grid);
      sortable(d); draw();
      return { items: d.rows.map((r) => r.id), open: (id) => show(d.rows.find((r) => r.id === id) || null) };
    },

    // matrix: two things crossed. The table stays; cells are toned by a
    // scale and open on a click.
    matrix(host, d) {
      const scale = list(host, "scale").map((s) => s.toLowerCase());
      d.wrap.hidden = false; d.table.classList.add("kit-matrix");
      const cells = d.rows.flatMap((r) => [...r.tr.cells].slice(1).map((td, j) => ({ r, td, c: d.cols[j + 1] })));
      const nums = cells.map((x) => num(x.td.dataset.v || x.td.textContent)).filter((v) => !isNaN(v));
      const lo = Math.min(...nums), hi = Math.max(...nums);
      const out = el("div", {});
      let open = null;
      for (const x of cells) {
        const word = (x.td.dataset.v || x.td.textContent).trim().toLowerCase();
        const at = scale.findIndex((s) => word.startsWith(s));
        const v = num(x.td.dataset.v || x.td.textContent);
        const tone = scale.length ? (at < 0 ? 0 : 1 - at / Math.max(1, scale.length - 1)) : isNaN(v) || hi === lo ? 0 : (v - lo) / (hi - lo);
        x.td.style.setProperty("--kit-tone", (8 + tone * 62).toFixed(0) + "%");
        if (tone > 0.6) x.td.classList.add("kit-strong");
        x.id = x.r.id + "--" + slug(x.c.name); x.td.id = x.id;
        x.td.dataset.part = host.id + "/" + x.r.slug + "/" + slug(x.c.name);
        x.td.tabIndex = 0; x.td.setAttribute("role", "button");
        x.td.onclick = () => show(open === x ? null : x);
        x.td.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); x.td.onclick(); } };
      }
      function show(x) {
        open = x;
        for (const y of cells) y.td.classList.toggle("kit-on", y === x);
        out.replaceChildren();
        if (x) { const p = panel(`${x.r.text[0]} \u00d7 ${x.c.name}`, el("div", { html: x.td.innerHTML })); p.addEventListener("kit:close", () => show(null)); out.append(p); }
        address(x && x.id);
      }
      host.append(out);
      return { items: cells.map((x) => x.id), open: (id) => show(cells.find((x) => x.id === id) || null) };
    },

    // ranges: numbers that disagree. One line per label, one dot per row,
    // a bar from the lowest to the highest.
    ranges(host, d) {
      const vc = d.cols.find((c) => c.i > 0 && d.rows.every((r) => !isNaN(num(r.text[c.i]))));
      if (!vc) return fail(host, "needs a column that is a number in every row");
      const unit = host.dataset.unit || "", log = host.hasAttribute("data-log");
      for (const r of d.rows) r.v = num(r.text[vc.i]);
      const max = Math.max(...d.rows.map((r) => r.v)), min = Math.min(...d.rows.map((r) => r.v));
      if (log && min <= 0) return fail(host, "data-log needs every number above zero");
      const pos = (v) => (log ? (Math.log(v) - Math.log(min / 1.5)) / (Math.log(max * 1.2) - Math.log(min / 1.5)) : v / (max * 1.05)) * 100;
      const lines = new Map();
      for (const r of d.rows) { if (!lines.has(r.text[0])) lines.set(r.text[0], []); lines.get(r.text[0]).push(r); }
      const box = el("div", { class: "kit-ranges" });
      const out = el("div", {});
      let open = null;
      for (const [label, rs] of lines) {
        const a = Math.min(...rs.map((r) => r.v)), b = Math.max(...rs.map((r) => r.v));
        const track = el("div", { class: "kit-track" }, el("span", { class: "kit-span", style: `left:${pos(a)}%;width:${Math.max(0.4, pos(b) - pos(a))}%` }));
        for (const r of rs) {
          r.dot = el("button", { class: "kit-dot", id: r.id, "data-part": host.id + "/" + r.slug, style: `left:${pos(r.v)}%`, "aria-label": `${label}: ${r.text[vc.i]} ${unit}` });
          r.dot.onclick = () => show(open === r ? null : r);
          track.append(r.dot);
        }
        box.append(el("div", { class: "kit-line" }, el("b", {}, label), track, el("span", { class: "kit-val" }, a === b ? `${fmt(a)} ${unit}` : `${fmt(a)}\u2013${fmt(b)} ${unit}`, rs.length > 1 ? el("i", {}, ` ${rs.length} sources`) : null)));
      }
      function show(r) {
        open = r;
        for (const y of d.rows) y.dot.classList.toggle("kit-on", y === r);
        out.replaceChildren();
        if (r) { const p = panel(`${r.text[0]}: ${r.text[vc.i]} ${unit}`, record(d, r, 0)); p.addEventListener("kit:close", () => show(null)); out.append(p); }
        address(r && r.id);
      }
      const view = el("button", { class: "kit-view", "aria-pressed": "false" }, "Show as table");
      view.onclick = () => { d.wrap.hidden = !d.wrap.hidden; view.setAttribute("aria-pressed", String(!d.wrap.hidden)); };
      host.prepend(box, out, el("div", { class: "kit-bar" }, el("span", { class: "kit-count" }, log ? "Log scale. " : "Scale starts at zero. ", lines.size < d.rows.length ? "Each dot is one source: select it." : "Select a dot for what is behind it."), view));
      sortable(d);
      return { items: d.rows.map((r) => r.id), open: (id) => show(d.rows.find((r) => r.id === id) || null) };
    },

    // breakdown: parts of a whole, with parts inside parts. A split bar;
    // selecting a part that has parts goes inside it.
    breakdown(host, d) {
      const vc = d.col(host.dataset.value || "") || d.cols.find((c) => c.i > 0 && d.rows.some((r) => !isNaN(num(r.text[c.i]))));
      const pc = d.col(host.dataset.parent || "Parent");
      if (!vc) return fail(host, "needs a column of numbers");
      const unit = host.dataset.unit || "";
      for (const r of d.rows) { r.v = num(r.text[vc.i]) || 0; r.parent = pc ? r.text[pc.i] : ""; }
      const kids = (name) => d.rows.filter((r) => r.parent === name);
      for (const r of d.rows) if (r.parent && !d.rows.some((p) => p.text[0] === r.parent)) fail(host, `"${r.text[0]}" names a parent "${r.parent}" that is not a row`);
      const crumbs = el("div", { class: "kit-crumbs" }), bar = el("div", { class: "kit-split" }), legend = el("div", { class: "kit-legend" }), out = el("div", {});
      let at = "", open = null;
      function draw() {
        const rs = kids(at), total = rs.reduce((s, r) => s + r.v, 0) || 1;
        const path = []; for (let p = at; p; p = (d.rows.find((r) => r.text[0] === p) || {}).parent) path.unshift(p);
        crumbs.replaceChildren(...["All", ...path].flatMap((p, i, all) => {
          const b = el("button", { disabled: i === all.length - 1 }, p); b.onclick = () => { at = i ? p : ""; open = null; draw(); };
          return i ? [" \u203a ", b] : [b];
        }), el("span", { class: "kit-count" }, ` ${fmt(total)} ${unit}`));
        bar.replaceChildren(); legend.replaceChildren(); out.replaceChildren();
        rs.forEach((r, i) => {
          const share = (r.v / total) * 100, inside = kids(r.text[0]).length;
          const pick = () => { if (inside && open === r) { at = r.text[0]; open = null; } else open = open === r ? null : r; draw(); address(open && open.id); };
          const seg = el("button", { class: "kit-seg" + (open === r ? " kit-on" : ""), style: `width:${share}%;--kit-i:${i % 6}`, "aria-label": `${r.text[0]}: ${fmt(r.v)} ${unit}, ${fmt(share)}%`, tabindex: "-1" }, share > 9 ? fmt(share) + "%" : "");
          const row = el("button", { class: "kit-row" + (open === r ? " kit-on" : ""), id: r.id, "data-part": host.id + "/" + r.slug, style: `--kit-i:${i % 6}` }, el("i", { class: "kit-key" }), el("b", {}, r.text[0]), el("span", {}, `${fmt(r.v)} ${unit}`), el("span", {}, fmt(share) + "%"), inside ? el("em", {}, `${inside} parts \u203a`) : null);
          seg.onclick = row.onclick = pick;
          bar.append(seg); legend.append(row);
        });
        if (open) {
          const inside = kids(open.text[0]).length, into = inside ? el("button", { class: "kit-view" }, `Look inside: ${inside} parts`) : null;
          if (into) into.onclick = () => { at = open.text[0]; open = null; draw(); };
          const p = panel(open.text[0], record(d, open, 0), into); p.addEventListener("kit:close", () => { open = null; draw(); }); out.append(p);
        }
      }
      const view = el("button", { class: "kit-view", "aria-pressed": "false" }, "Show as table");
      view.onclick = () => { d.wrap.hidden = !d.wrap.hidden; view.setAttribute("aria-pressed", String(!d.wrap.hidden)); };
      host.prepend(crumbs, bar, legend, out, el("div", { class: "kit-bar" }, view));
      sortable(d); draw();
      return { items: d.rows.map((r) => r.id), open: (id) => { const r = d.rows.find((x) => x.id === id); at = r ? r.parent : ""; open = r || null; draw(); } };
    },

    // facts: every number once, with its kind and source. Elsewhere the
    // page writes <span data-fact="ID"></span> and the kit prints it.
    facts(host, d) {
      const idc = d.col("Id") || d.cols[0], vc = d.col("Value") || d.cols[1];
      d.wrap.hidden = false; sortable(d);
      const by = new Map(d.rows.map((r) => [r.text[idc.i], r]));
      for (const r of d.rows) r.tr.id = "fact-" + slug(r.text[idc.i]);
      for (const s of document.querySelectorAll("[data-fact]")) {
        const r = by.get(s.dataset.fact);
        if (!r) { s.classList.add("kit-missing"); s.textContent = "?" + s.dataset.fact; fail(host, `no fact "${s.dataset.fact}"`); continue; }
        if (!s.textContent.trim()) s.innerHTML = r.html[vc.i];
        s.classList.add("kit-fact"); s.tabIndex = 0; s.setAttribute("role", "button"); s.setAttribute("aria-expanded", "false");
        const toggle = () => {
          const next = s.nextElementSibling;
          if (next && next.classList.contains("kit-pop")) { next.remove(); s.setAttribute("aria-expanded", "false"); return; }
          const rest = d.cols.filter((c) => c !== idc && c !== vc && r.html[c.i]).map((c) => `<b>${c.name}:</b> ${r.html[c.i]}`).join(" \u00b7 ");
          s.after(el("span", { class: "kit-pop", html: `${rest} <a href="#${r.tr.id}">All facts</a>` })); s.setAttribute("aria-expanded", "true");
        };
        s.onclick = toggle; s.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); toggle(); } };
      }
      return { items: [], open() {} };
    },
  };
  // flow: what feeds what. Each row names the rows it feeds; rows stand in
  // columns by how far down the chain they are, joined by lines.
  forms.flow = (host, d) => {
    const fc = d.col(host.dataset.feeds || "Feeds");
    if (!fc) return fail(host, 'needs a column "Feeds" naming the rows each row feeds');
    const by = new Map(d.rows.map((r) => [r.text[0].toLowerCase(), r]));
    for (const r of d.rows) {
      r.to = r.text[fc.i].split(/[,;]/).map((s) => s.trim()).filter(Boolean).map((n) => by.get(n.toLowerCase()) || fail(host, `"${r.text[0]}" feeds "${n}", which is not a row`)).filter(Boolean);
      r.from = []; r.rank = 0;
    }
    for (const r of d.rows) for (const t of r.to) t.from.push(r);
    for (let pass = 0, moved = true; moved; pass++) {
      if (pass > d.rows.length) return fail(host, "the rows feed each other in a circle");
      moved = false;
      for (const r of d.rows) for (const t of r.to) if (t.rank < r.rank + 1) { t.rank = r.rank + 1; moved = true; }
    }
    const box = el("div", { class: "kit-flow" }), out = el("div", {});
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("aria-hidden", "true"); box.append(svg);
    const ranks = [...new Set(d.rows.map((r) => r.rank))].sort((a, b) => a - b);
    for (const k of ranks) {
      const col = el("div", { class: "kit-rank" });
      for (const r of d.rows.filter((x) => x.rank === k)) {
        r.node = el("button", { class: "kit-node", id: r.id, "data-part": host.id + "/" + r.slug, "aria-expanded": "false" }, r.text[0]);
        r.node.onclick = () => show(open === r ? null : r);
        col.append(r.node);
      }
      box.append(col);
    }
    const edges = d.rows.flatMap((r) => r.to.map((t) => ({ a: r, b: t, path: document.createElementNS("http://www.w3.org/2000/svg", "path") })));
    for (const e of edges) svg.append(e.path);
    let open = null;
    function lines() {
      const o = box.getBoundingClientRect(), down = getComputedStyle(box).flexDirection === "column";
      svg.setAttribute("width", o.width); svg.setAttribute("height", o.height);
      for (const e of edges) {
        const a = e.a.node.getBoundingClientRect(), b = e.b.node.getBoundingClientRect();
        const [x1, y1, x2, y2] = down ? [a.left + a.width / 2 - o.left, a.bottom - o.top, b.left + b.width / 2 - o.left, b.top - o.top] : [a.right - o.left, a.top + a.height / 2 - o.top, b.left - o.left, b.top + b.height / 2 - o.top];
        const m = down ? (y1 + y2) / 2 : (x1 + x2) / 2;
        e.path.setAttribute("d", down ? `M${x1},${y1} C${x1},${m} ${x2},${m} ${x2},${y2}` : `M${x1},${y1} C${m},${y1} ${m},${y2} ${x2},${y2}`);
      }
    }
    const names = (rs) => rs.map((r) => r.text[0]).join(", ");
    function show(r) {
      open = r;
      for (const x of d.rows) {
        x.node.setAttribute("aria-expanded", String(x === r));
        x.node.classList.toggle("kit-near", !!r && (r.to.includes(x) || r.from.includes(x)));
        x.node.classList.toggle("kit-far", !!r && x !== r && !r.to.includes(x) && !r.from.includes(x));
      }
      for (const e of edges) e.path.setAttribute("class", r && (e.a === r || e.b === r) ? "kit-on" : "");
      out.replaceChildren();
      if (r) {
        const links = el("dl", {}, ...(r.from.length ? [el("dt", {}, "Fed by"), el("dd", {}, names(r.from))] : []), ...(r.to.length ? [el("dt", {}, "Feeds"), el("dd", {}, names(r.to))] : []));
        const p = panel(r.text[0], links, record(d, r, 0)); p.addEventListener("kit:close", () => show(null)); out.append(p);
        p.querySelectorAll("dl")[1].querySelectorAll("dt").forEach((dt) => { if (dt.textContent === fc.name) { dt.nextElementSibling.remove(); dt.remove(); } });
      }
      address(r && r.id); lines();
    }
    const view = el("button", { class: "kit-view", "aria-pressed": "false" }, "Show as table");
    view.onclick = () => { d.wrap.hidden = !d.wrap.hidden; view.setAttribute("aria-pressed", String(!d.wrap.hidden)); };
    host.prepend(box, out, el("div", { class: "kit-bar" }, el("span", { class: "kit-count" }, `${d.rows.length} in ${ranks.length} steps, ${edges.length} links. Select one to see what it feeds.`), view));
    sortable(d);
    new ResizeObserver(lines).observe(box);
    document.addEventListener("share:shown", lines);
    return { items: d.rows.map((r) => r.id), open: (id) => show(d.rows.find((r) => r.id === id) || null) };
  };
  forms.layers = (host, d) => {
    if (!host.dataset.group) host.dataset.group = d.cols[1] ? d.cols[1].name : "";
    host.setAttribute("data-compact", "");
    return forms.gallery(host, d);
  };

  function start() {
    document.head.append(el("style", { html: CSS }));
    for (const host of document.querySelectorAll("[data-kit]")) {
      const kind = host.dataset.kit;
      if (!host.id) { fail(host, `a data-kit="${kind}" block needs an id`); continue; }
      if (!forms[kind]) { fail(host, `no form "${kind}"; there are: ${Object.keys(forms).join(", ")}`); continue; }
      const d = read(host);
      if (!d) continue;
      const made = forms[kind](host, d);
      if (made) { host.classList.add("kit"); Kit.hosts.push({ id: host.id, kind, ...made }); }
    }
    const go = () => {
      const id = decodeURIComponent(location.hash.slice(1));
      const h = Kit.hosts.find((x) => x.items.includes(id));
      if (!h) return;
      h.open(id);
      const e = document.getElementById(id);
      if (e) e.scrollIntoView({ block: "center" });
    };
    addEventListener("hashchange", go); go();
    document.documentElement.dataset.kitReady = "1";
  }

  const CSS = `
.kit{--kit-accent:var(--accent,#2563eb);--kit-line:color-mix(in srgb,currentColor 18%,transparent);--kit-soft:color-mix(in srgb,currentColor 6%,transparent);margin:1rem 0}
.kit,.kit *{box-sizing:border-box}
.kit button{font:inherit;color:inherit;cursor:pointer}
.kit-bar{display:flex;flex-wrap:wrap;gap:.5rem .75rem;align-items:center;margin:.5rem 0;font-size:.85rem}
.kit-bar input{font:inherit;padding:.45rem .6rem;border:1px solid var(--kit-line);border-radius:8px;background:transparent;color:inherit;min-width:9rem;min-height:40px}
.kit-facet{display:flex;flex-wrap:wrap;gap:.3rem;align-items:center}
.kit-facet>span{opacity:.65;margin-right:.15rem}
.kit-facet button,.kit-view,.kit-crumbs button{border:1px solid var(--kit-line);background:transparent;border-radius:999px;padding:.3rem .7rem;min-height:36px}
.kit-facet button i,.kit-band i{font-style:normal;opacity:.55;margin-left:.35rem;font-size:.75rem}
.kit [aria-pressed=true]{background:var(--kit-accent);border-color:var(--kit-accent);color:#fff}
.kit-count{opacity:.7;margin-left:auto}
.kit-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(100%,13.5rem),1fr));gap:.6rem}
.kit-grid.kit-compact{display:flex;flex-wrap:wrap;gap:.4rem}
.kit-compact .kit-band,.kit-compact .kit-detail{flex:0 0 100%}
.kit-band{grid-column:1/-1;margin:.9rem 0 .1rem;font-size:.8rem;letter-spacing:.05em;text-transform:uppercase;opacity:.75;border-top:1px solid var(--kit-line);padding-top:.6rem}
.kit-card{display:flex;flex-direction:column;gap:.2rem;text-align:left;border:1px solid var(--kit-line);border-radius:10px;padding:.65rem .75rem;background:var(--kit-soft);min-height:44px;overflow-wrap:anywhere}
.kit-compact .kit-card{padding:.35rem .7rem;border-radius:8px}
.kit-card span{font-size:.82rem;opacity:.85}.kit-card>span:not(.kit-tags){display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden}.kit-card em{font-style:normal;opacity:.6}
.kit-tags{display:flex;flex-wrap:wrap;gap:.25rem;margin-top:.15rem}
.kit-tags i{font-style:normal;font-size:.75rem;border:1px solid var(--kit-line);border-radius:999px;padding:0 .45rem}
.kit-card[aria-expanded=true],.kit-on{outline:2px solid var(--kit-accent);outline-offset:1px}
.kit-detail{grid-column:1/-1;position:relative;border:1px solid var(--kit-accent);border-radius:10px;padding:.8rem 2.6rem .8rem 1rem;margin:.3rem 0 .6rem;font-size:.92rem}
.kit-detail h4{margin:0 0 .5rem;font-size:1rem}
.kit-detail dl{display:grid;grid-template-columns:minmax(6rem,max-content) minmax(0,1fr);gap:.3rem 1rem;margin:0}
.kit-detail dt{opacity:.65}.kit-detail dd{margin:0;overflow-wrap:anywhere}
.kit-close{position:absolute;top:.3rem;right:.4rem;border:0;background:transparent;font-size:1.4rem;line-height:1;min-width:40px;min-height:40px}
.kit-none{grid-column:1/-1;opacity:.7}
.kit-table{overflow-x:auto;margin:.5rem 0}
.kit-table th[role=button]{cursor:pointer;white-space:nowrap}
.kit-table th[aria-sort=ascending]::after{content:" \u25b2";font-size:.7em}.kit-table th[aria-sort=descending]::after{content:" \u25bc";font-size:.7em}
.kit-matrix [data-more]{display:none}
.kit-matrix td[role=button]{background:color-mix(in srgb,var(--kit-accent) var(--kit-tone,8%),transparent);cursor:pointer;text-align:center}
.kit-matrix td.kit-strong{color:#fff}
.kit-matrix th:first-child{position:sticky;left:0;background:var(--bg,Canvas);text-align:left}
.kit-ranges{display:grid;gap:.45rem}
.kit-line{display:grid;grid-template-columns:minmax(5rem,11rem) minmax(0,1fr) minmax(5rem,max-content);gap:.75rem;align-items:center;font-size:.9rem}
.kit-line b{font-weight:600;overflow-wrap:anywhere}.kit-val{font-variant-numeric:tabular-nums}.kit-val i{font-style:normal;opacity:.6;font-size:.75rem}
.kit-track{position:relative;height:28px;border-left:1px solid var(--kit-line);background:linear-gradient(var(--kit-line),var(--kit-line)) 0 50%/100% 1px no-repeat}
.kit-span{position:absolute;top:10px;height:8px;border-radius:4px;background:color-mix(in srgb,var(--kit-accent) 30%,transparent)}
.kit-dot{position:absolute;top:2px;width:24px;height:24px;margin-left:-12px;border-radius:50%;border:0;background:transparent;padding:0}
.kit-dot::before{content:"";position:absolute;inset:6px;border-radius:50%;background:var(--kit-accent);border:2px solid var(--bg,Canvas)}
.kit-crumbs{display:flex;flex-wrap:wrap;align-items:center;gap:.3rem;font-size:.85rem;margin-bottom:.4rem}
.kit-crumbs button:disabled{border-color:transparent;font-weight:700;opacity:1;cursor:default;padding-left:0}
.kit-split{display:flex;height:44px;border-radius:8px;overflow:hidden;gap:2px}
.kit-seg{border:0;padding:0;min-width:3px;color:#fff;font-size:.8rem;background:color-mix(in srgb,var(--kit-accent) calc(100% - var(--kit-i)*17%),#9aa)}
.kit-legend{display:grid;gap:.25rem;margin:.6rem 0}
.kit-row{display:grid;grid-template-columns:14px minmax(0,1fr) max-content 3.2rem max-content;gap:.6rem;align-items:center;text-align:left;border:1px solid transparent;border-bottom-color:var(--kit-line);background:transparent;padding:.4rem .3rem;min-height:40px;font-variant-numeric:tabular-nums}
.kit-row b{font-weight:600}.kit-row em{font-style:normal;opacity:.65;font-size:.8rem}
.kit-key{width:12px;height:12px;border-radius:3px;background:color-mix(in srgb,var(--kit-accent) calc(100% - var(--kit-i)*17%),#9aa)}
.kit-flow{position:relative;display:flex;gap:2.5rem;align-items:stretch;overflow-x:auto;padding:.25rem}
.kit-flow svg{position:absolute;left:0;top:0;pointer-events:none}
.kit-flow path{fill:none;stroke:currentColor;stroke-opacity:.28;stroke-width:1.5}
.kit-flow path.kit-on{stroke:var(--kit-accent);stroke-opacity:1;stroke-width:2.5;outline:0}
.kit-rank{display:flex;flex-direction:column;justify-content:center;gap:.6rem;flex:1 1 0;min-width:7rem}
.kit-node{position:relative;z-index:1;border:1px solid var(--kit-line);border-radius:8px;background:var(--bg,Canvas);padding:.5rem .7rem;min-height:44px;text-align:left;font-weight:600;font-size:.9rem;overflow-wrap:anywhere}
.kit-node[aria-expanded=true]{outline:2px solid var(--kit-accent);outline-offset:1px}
.kit-node.kit-near{border-color:var(--kit-accent)}.kit-node.kit-far{opacity:.4}
.kit-fact{border-bottom:1px dotted currentColor;cursor:pointer}
.kit-missing{color:#b91c1c;font-weight:700}
.kit-pop{display:inline-block;font-size:.8rem;border:1px solid var(--kit-line);border-radius:6px;padding:.1rem .45rem;margin:0 .3rem;background:var(--kit-soft)}
@media (max-width:600px){.kit-flow{flex-direction:column;gap:1.6rem}.kit-rank{flex-direction:row;flex-wrap:wrap;min-width:0}.kit-rank .kit-node{flex:1 1 7rem}.kit-line{grid-template-columns:minmax(0,1fr) max-content}.kit-line .kit-track{grid-column:1/-1;grid-row:2}.kit-count{margin-left:0}.kit-row{grid-template-columns:14px minmax(0,1fr) max-content 3rem}.kit-row em{grid-column:2/-1}}
`;
  if (document.readyState === "loading") addEventListener("DOMContentLoaded", start); else start();
})();
