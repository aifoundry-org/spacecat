# Research reports, and what is argued from them

A page that comes out of research, an investigation or an exploration is,
unless the user says otherwise, a **research report**: something a team
reads to discuss and review, each reader reaching their own view. It is not
a pitch. It is also read at a glance first: contents, charts, tables and numbers a
reader sees without opening anything. Mark it in `<head>`:

    <meta name="share-kind" content="research">

The usual failure is a page that picks the conclusion the user seemed to
want and lines the research up behind it. That page is defensive: it hides
what does not fit, and its reader can only agree or distrust it.

## The question is the first request, not the last message

- **The question** is what the research set out to learn, taken from the
  first request. Do not paste the request. Tell it in a few lines: the goal
  ("how large is this market, who buys, what hurts them"), the constraints
  it set, and the asker's leaning ("the owner expected this to be a good
  fit"), labelled as theirs. The request's own wording, if a reader needs
  it, goes in the method fold-out.
- **The title names the problem or the field that was studied**, in words
  that stay true whichever option wins and even if all are rejected. Not a
  product, not a solution, not something we would sell, not an activity
  ("Replacing obsolete chips" is already an answer; "Unsupported chips in
  long-lived equipment: market and buyers" is the subject). When the user
  later reframes the work, the title still names the subject.
- **The user's direction** is what they said later: a preference, a
  reframing, a hunch. It is one position. Report it as theirs ("The owner's
  current view: …"), test it like any other, never write it as the page's
  own voice or headline.
- **A named company, person or deal** in the request is an example to work
  through, not the audience and not the goal, unless the user says it is.

## Two parts, kept visibly apart

One page, two tabs (or two files with a link between them), so that a
reader can stop after the first and think for themselves.

### Part one: the research

| Section | `data-part` | Holds |
|---|---|---|
| The question | `question` | the goal, constraints and the asker's leaning, in a few lines (not the request pasted); scope; what was and was not looked at |
| What was found | `findings/NAME`, one per topic | facts, with the source next to each |
| Where the evidence disagrees | `disagreements` | sources that contradict each other; for each main finding the strongest thing found against it |
| Examples | `examples` | real cases, labelled as cases: what each shows and what it cannot show |
| What is not known | `unknowns` | what was not looked for, not found, or only assumed |
| For the team to settle | `to-settle` | contradictions inside the research itself (two memos, two numbers; a model that says one thing and a report another), as a numbered list: a discussion agenda |
| What changed and why | `changes` | a table, one row per topic: what the earlier round said, what the later one says, why. Visible, not folded |
| How this was researched | `method` | see below |

### How this was researched (`data-part="method"`)

A reader judges findings by how they were reached. Show the research as a
map of branches, in a table, one row per line of enquiry:

| Column | Holds |
|---|---|
| Branch | the question that line of work asked |
| Status | one of **pursued**, **dead end**, **left out**, **still open** |
| What came of it | for pursued: where its findings are on the page. For a dead end: what was tried and why it led nowhere. For left out: who decided, and why (out of scope, no time, no access). For still open: what the next step would be |

Include the branches nobody took: if the request implied a line of enquiry
and the work never went there, it is a row marked "left out". Then say
plainly how the work was done and what went wrong in doing it: how many
rounds, which agents or people, which of them failed or came back empty,
who reviewed what, and whether the reviewer was independent of the author.
A "still open" branch that someone should take up is also a research need:
file it with `spacecat comment PAGE -block part:method -research "…"`.

### Part two: the stress test (`data-part="stress-test"`)

Planning is here to test the research, not to conclude it.

- Lay out the options the research leaves open, the owner's direction
  among them, side by side: for each, what in part one supports it, what
  argues against it, what it assumes, and what evidence would change the
  picture.
- Bring in comparisons and patterns from elsewhere that the conversation
  raised.
- For each option ask: is there enough in part one to judge it? Every gap
  is a research need: `spacecat comment PAGE -block part:stress-test
  -research "what must be found out"`.
- **No recommendation.** If the user has stated a view, it appears once, in
  a box labelled as theirs.

## Easy to read

Write for a colleague reading between two meetings.

- **The introduction tells the story in order**, in three or four short
  sentences a newcomer can follow: who asked what, what the work did, what
  changed along the way, what this page holds. No inside names without a
  word of explanation. Under it one small line of facts: date of the
  research, rounds, how many agents or people, when the page was updated.
- **Short everything.** Sentences of about a dozen words. Paragraphs of two
  or three sentences. One idea per paragraph.
- **Table cells hold a few words**, a dozen at most. A cell that needs
  sentences means the content is not a table: use cards, or a short
  section per item. Tables are for scanning down a column.
- **A subheading over every visual and every group of paragraphs**, saying
  what it shows ("Bottom-up model by sector"), so the page can be read by
  its headings alone.
- **A narrow column and room to breathe:** text and tables no wider than
  52rem, body text 18px, clear space between sections (56px or so). Wide
  pages of small text read as a wall.
- **Plain words.** Say "buyers pay for upkeep, not for chips", not
  "sustainment spend is evidenced while recreation incidence is modeled".
  Spell out or explain every abbreviation the reader may not know.

## Show it, do not bury it

A research page that is all paragraphs and fold-outs gets skimmed and
trusted or distrusted on tone. A reader should see the shape of the
evidence before reading a sentence.

- **Contents first.** Under the introduction, an "On this page" list
  linking every section (`<nav class="toc">`), in two columns when long.
- **Numbers are drawn.** Three or more numbers that can be compared go in a
  chart (`spacecat guide charts`), never in a sentence, and not in a table
  when a chart would show it: every model, range, split and trend in the
  research gets its own chart. A long report has several. Each
  chart has a title that says what it shows, and under it one grey line
  saying what the numbers are (measured, estimated, assumed) and what they
  must not be taken for.
- **Tiles carry their caveat.** A big number on a tile has a small line
  beneath: "Unvalidated planning range, not a market size".
- **Comparisons are tables.** Options, cases, buyers, partners, before and
  after: columns, not prose. Give case tables a "what it does not
  establish" column.
- **Evidence stays open.** At most four `<details>` on the page, and only
  for raw model inputs, method detail and the full source list. What a
  reader needs in order to judge a finding is never folded.
- **Processes are numbered steps;** sets of like things are cards.
- **Look at it** at desktop width and at 390 px before every publish, and
  fix what you see.

### Moving between the two parts

The switch between research and stress test is at the top, stays in reach
while scrolling, and each part ends with a button to the other, so a
reader who finishes the research is led on. Use this as it is:

```html
<style>
.parts{position:sticky;top:0;z-index:5;display:flex;gap:8px;padding:10px 0;background:var(--bg,#fff)}
.parts a,.go{font:inherit;font-weight:600;padding:8px 14px;border:1px solid #c9ccd3;border-radius:8px;text-decoration:none;color:inherit;background:none}
.parts a[aria-current]{background:var(--accent,#1d4ed8);border-color:transparent;color:#fff}
.go{display:block;margin:48px 0 0;padding:18px;text-align:center;font-size:1.1rem;border-color:var(--accent,#1d4ed8)}
[data-view]{display:none}
</style>
<nav class="parts" aria-label="Parts of this report">
  <a href="#research" data-go="research">01 Research</a>
  <a href="#stress-test" data-go="stress-test">02 Stress test</a>
</nav>
<div data-view="research">
  … part one …
  <a class="go" href="#stress-test" data-go="stress-test">Continue to the stress test →</a>
</div>
<div data-view="stress-test" data-part="stress-test">
  … part two …
  <a class="go" href="#research" data-go="research">← Back to the research</a>
</div>
<script>
function show(){
  const want = location.hash === "#stress-test" ? "stress-test" : location.hash && location.hash !== "#research" ? null : "research";
  if (!want) { // a link to a section: open the part that holds it
    const el = document.getElementById(location.hash.slice(1)), part = el && el.closest("[data-view]");
    if (part) pick(part.dataset.view); if (el) el.scrollIntoView(); return;
  }
  pick(want); scrollTo(0, 0);
}
function pick(view){
  document.querySelectorAll("[data-view]").forEach(v => v.style.display = v.dataset.view === view ? "block" : "none");
  document.querySelectorAll(".parts a").forEach(a => a.dataset.go === view ? a.setAttribute("aria-current", "page") : a.removeAttribute("aria-current"));
}
addEventListener("hashchange", show); show();
</script>
```

The contents list links to section ids in either part; the script opens
the right part.

## Rules against defensive writing

- Headings name the topic or ask the question ("How large is the market?"),
  never the verdict ("The market is large enough").
- No finding is left out, softened or moved into a footnote because it cuts
  against a direction.
- Nothing is deleted because the direction moved. It goes to `changes`.
- Every number says what it is: **measured** (someone counted), **estimated**
  (derived, with the method), or **assumed** (chosen to make a model run).
- Words like "clearly", "only", "must" and "the answer" are a pitch
  speaking. Take them out.
- Before each version, read the page as a colleague who disagrees with the
  owner. Whatever they would call missing or slanted: fix it, or list it
  under `unknowns`.

## When it grows

New material is added to part one. A comment or message that changes the
framing adds an option to part two; it does not rewrite the headline or the
findings. If the user wants the old framing replaced outright, they will
say so: ask in a comment when unsure ("Replace the framing, or add this
alongside?").

## A briefing or a proposal, when someone asks for one

After reading the report a person may choose a case to make and ask for a
page that makes it. In the viewer that is the "Argue a case" button, which
posts a comment that starts "@shelley Make a briefing…" or "@shelley Make a
proposal…", with the case and the audience.

- It is a **separate page**: `spacecat publish DIR -slug REPORT-SLUG-proposal`
  (or `-briefing`), private until the user shares it. The report stays as it is.
- Mark it `<meta name="share-kind" content="briefing">` or `proposal`.
- Here the case comes first and the page argues it, for the named audience.
- Its first screen carries `data-part="source-report"`: a link to the report
  and one line saying this page argues one of the options in it.
- It uses only what the report holds. It names the strongest objection from
  the report and answers it. A claim the report cannot back becomes a
  research need on the report, not a sentence on the proposal.
- Reply in the thread with the new page's address.

A **briefing** informs a named audience so they can decide; it may rank the
options. A **proposal** asks for a decision and says what is asked.
