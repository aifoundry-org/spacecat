// Loaded first in every shared page: window.share, the page's way to save
// what its readers enter. The page is sandboxed and cannot reach the service;
// the viewer around it saves in the reader's name. See `shelley share guide forms`.
(() => {
  const inViewer = window.parent !== window;
  const waiting = new Map();
  const listeners = new Set();
  let seq = 0;
  const ask = (op, args) => new Promise((resolve, reject) => {
    if (!inViewer) return reject(new Error("Open this page in its viewer to load and save answers."));
    waiting.set(++seq, { resolve, reject });
    window.parent.postMessage({ shelleyShare: true, type: "call", id: seq, op, ...args }, location.origin);
  });
  window.addEventListener("message", (e) => {
    if (e.source !== window.parent || !e.data || !e.data.shelleyShare) return;
    if (e.data.type === "reply") {
      const w = waiting.get(e.data.id);
      waiting.delete(e.data.id);
      if (w) e.data.ok ? w.resolve(e.data.value) : w.reject(new Error(e.data.error));
    }
    if (e.data.type === "records-changed") listeners.forEach((fn) => fn());
  });

  const share = window.share = {
    // Who is reading: {name, role}, role being view, edit or owner.
    viewer: () => ask("viewer"),
    records: {
      list: (collection) => ask("list", { collection }),
      add: (collection, data) => ask("add", { collection, data }),
      update: (id, data) => ask("update", { record: id, data }),
      remove: (id) => ask("remove", { record: id }),
      // fn runs whenever anyone's records on this page change.
      onChange: (fn) => { listeners.add(fn); return () => listeners.delete(fn); },
    },
  };

  // <form data-share-form="rsvp"> saves itself: one answer per reader,
  // which they can change, or every submission with data-share-many.
  const fields = (form) => {
    const data = {};
    for (const [k, v] of new FormData(form)) {
      if (typeof v !== "string") continue;
      data[k] = k in data ? [].concat(data[k], v) : v;
    }
    return data;
  };
  const fill = (form, data) => {
    for (const el of form.elements) {
      if (!el.name || !(el.name in data)) continue;
      const v = data[el.name];
      if (el.type === "checkbox" || el.type === "radio") el.checked = [].concat(v).includes(el.value);
      else el.value = v;
    }
  };
  const note = (form, text, bad) => {
    let el = form.querySelector("[data-share-note]");
    if (!el) { el = document.createElement("p"); el.dataset.shareNote = ""; el.setAttribute("role", "status"); form.append(el); }
    el.textContent = text;
    el.style.color = bad ? "#c0392b" : "";
  };
  const mine = async (collection) => {
    const [me, all] = await Promise.all([share.viewer(), share.records.list(collection)]);
    return all.filter((r) => r.author === me.name).pop();
  };
  const counts = async () => {
    for (const el of document.querySelectorAll("[data-share-count]")) {
      el.textContent = (await share.records.list(el.dataset.shareCount)).length;
    }
  };
  document.addEventListener("submit", async (e) => {
    const form = e.target.closest("form[data-share-form]");
    if (!form) return;
    e.preventDefault();
    const collection = form.dataset.shareForm;
    try {
      const old = "shareMany" in form.dataset ? null : await mine(collection);
      const saved = old ? await share.records.update(old.id, fields(form)) : await share.records.add(collection, fields(form));
      if ("shareMany" in form.dataset) form.reset();
      note(form, form.dataset.shareDone || (old ? "Your answer is updated." : "Saved. Thank you."));
      form.dispatchEvent(new CustomEvent("share:saved", { bubbles: true, detail: saved }));
    } catch (err) {
      note(form, err.message, true);
    }
  });
  document.addEventListener("DOMContentLoaded", () => {
    if (!inViewer) return;
    for (const form of document.querySelectorAll("form[data-share-form]:not([data-share-many])")) {
      mine(form.dataset.shareForm).then((r) => r && fill(form, r.data), () => {});
    }
    if (document.querySelector("[data-share-count]")) { counts(); share.records.onChange(counts); }
  });
})();
