# Forms and saved answers

A page can keep what its readers enter: an RSVP, a poll, a sign-up sheet, a
checklist several people tick, review verdicts. The saved objects are
called **records**. Each belongs to one page and to a named **collection**
on it, and carries who saved it and when. The service stamps the author;
the page cannot choose it.

Everyone who can open the page can read all of its records, so do not ask
for anything private. Say on the page who will see the answers.

Records work only in the viewer. The page opened from disk shows the form
but cannot save; that is expected.

## A form that saves itself

Give a `<form>` a `data-share-form` attribute naming the collection. No
script is needed.

```html
<form data-share-form="rsvp" data-share-done="Thanks, see you there.">
  <label><input type="radio" name="coming" value="yes" required> Coming</label>
  <label><input type="radio" name="coming" value="no"> Can't make it</label>
  <label>Food <select name="food"><option>Anything</option><option>Vegetarian</option></select></label>
  <label>Note <input name="note" maxlength="200"></label>
  <button>Send</button>
</form>
<p><b data-share-count="rsvp">0</b> answers so far.</p>
```

- Each reader has **one answer**. When they come back the form shows what
  they said, and sending again changes it. Add `data-share-many` for a
  form people may send many times (a suggestion box); it clears after each.
- Field `name`s become the record's keys. Several ticked boxes with one
  name become a list.
- `data-share-done` is the line shown after saving.
- `data-share-count="rsvp"` on any element shows the live number of records.
- The form fires a `share:saved` event (bubbling; `event.detail` is the
  record) after each save.
- Never set `action`: a page cannot post anywhere.

## From a script

```js
const me = await share.viewer();              // {name: "ann", role: "view" | "edit" | "owner"}
const all = await share.records.list("votes"); // [{id, collection, author, data, created_at, updated_at}]
const rec = await share.records.add("votes", {choice: "B"});
await share.records.update(rec.id, {choice: "C"});
await share.records.remove(rec.id);
share.records.onChange(draw);                  // someone's records changed: list again and redraw
```

- `data` is a JSON object of at most 16 KB.
- **Saving needs a click.** `add`, `update` and `remove` work only while
  handling the reader's click or key press, or just after. A page cannot
  save on load or on a timer. `list` and `viewer` work at any time.
- A reader can change and remove their own records; the page's owner and
  editors can change anyone's. Other calls fail with a message to show.
- Draw results from `list` every time `onChange` fires, so readers see each
  other's answers arrive. Start with a real empty state ("No votes yet").
- One answer per reader from a script: find `all.find(r => r.author ===
  me.name)` and `update` it instead of adding.

A poll in full:

```html
<div id="poll" data-part="poll"></div>
<script>
const OPTIONS = ["Monday", "Tuesday", "Thursday"];
async function draw() {
  const [me, votes] = await Promise.all([share.viewer(), share.records.list("day")]);
  const mine = votes.find((v) => v.author === me.name);
  poll.replaceChildren(...OPTIONS.map((o) => {
    const who = votes.filter((v) => v.data.choice === o).map((v) => "@" + v.author);
    const b = document.createElement("button");
    b.textContent = `${o} · ${who.length}`;
    b.title = who.join(", ");
    b.setAttribute("aria-pressed", String(mine?.data.choice === o));
    b.onclick = () => (mine ? share.records.update(mine.id, { choice: o }) : share.records.add("day", { choice: o })).then(draw);
    return b;
  }));
}
draw(); share.records.onChange(draw);
</script>
```

## Reading the answers

- The owner sees an **answers** chip in the viewer's bar: a table for each
  collection, with a CSV download.
- You: `shelley share records PAGE [-collection C] [-json]`.
- The owner is told of each new answer along with comments:
  `shelley share notices`.
- To seed or correct: `shelley share record add PAGE COLLECTION key=value…`
  and `shelley share record delete PAGE ID`.

Records stay when you publish a new version. Keep collection and field
names the same across versions, or old answers stop matching the form.
