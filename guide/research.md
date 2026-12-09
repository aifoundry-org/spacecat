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
  reframing, a hunch. Report it as theirs ("The owner's current view: …"),
  never as the page's own voice or headline.
- **An example is context, not a lens.** A company, a deal, an analogy
  ("like Broadcom in set-top boxes") or a hunch in the request tells you
  what kind of answer is wanted. It is not the audience, not the goal, and
  not something to measure every finding against. Describe the field in its
  own terms. The example is named once in the question, and checked once at
  the end (see "Examples and hypotheses, checked"). A page that returns to
  the example in every section is arguing with the asker instead of
  informing the team.

## The sections

One page, read top to bottom. When the research is too large for that
(several subjects, more than about 3,000 words, source reports worth
reading in full), make it a **site** instead: the same sections, as routes
of one file with a sidebar. Run `spacecat guide site`.

| Section | `data-part` | Holds |
|---|---|---|
| Key findings | `key-findings` | first, above everything: see below |
| Background | `background` | optional, and skippable: what a newcomer must know to follow (the terms, the players, how the thing works), under a heading that says so ("New to this? Start here"). An expert passes it by |
| The question | `question` | the goal, constraints and the asker's leaning, in a few lines (not the request pasted); scope; what was and was not looked at |
| What was found | `findings/NAME`, one per topic | facts, with the source next to each; the heading states the finding |
| Where the evidence disagrees | `disagreements` | sources that contradict each other; for each main finding the strongest thing found against it |
| Cases | `examples` | real cases the research found, labelled as cases: what each shows and what it cannot show |
| What is not known | `unknowns` | what was not looked for, not found, or only assumed |
| For the team to settle | `to-settle` | contradictions inside the research itself (two memos, two numbers; a model that says one thing and a report another), as a numbered list: a discussion agenda |
| How this was researched | `method` | see below |
| Who did what, and where it is heading | `history` | see below |
| Examples and hypotheses, checked | `checked` | last, and only when people gave any: see below |

### Key findings (`data-part="key-findings"`)

A reader who gives the page one minute must leave with what was found and
how sure it is. So the page opens with it, before the question, the method
or any background.

1. **Three to seven key findings**, each one sentence stating a fact the
   research established, with its number in it, followed by its evidence
   label and a link to the section that shows it. Order them by how much
   they matter to the question, not by the order they were found.
2. **The summary-of-findings table** right under them, one row per finding:

| Column | Holds |
|---|---|
| Finding | a few words |
| Number | the figure, with unit and condition |
| Rests on | what was actually done: "line count of both trees", "three vendor datasheets", "one interview" |
| How sure | one evidence label (below) |
| What would change it | the observation that would overturn or move it: "a synthesis run", "a second customer" |

**Evidence labels.** Every key finding, and every number wherever it
appears on the page, carries one of four, as a small badge:

| Label | Class | Means |
|---|---|---|
| measured | `ev ev-measured` | someone counted or ran it, and the page says how |
| from the source | `ev ev-source` | read in a document, datasheet or code, cited beside it |
| inferred | `ev ev-inferred` | reasoned from other facts; the reasoning is shown |
| assumed | `ev ev-assumed` | chosen to make an estimate work; nobody checked |

```html
<style>
.ev{font-size:.7rem;font-weight:700;letter-spacing:.04em;text-transform:uppercase;border-radius:4px;padding:1px 6px;border:1px solid currentColor;white-space:nowrap}
.ev-measured{color:#166534}.ev-source{color:#1d4ed8}.ev-inferred{color:#a16207}.ev-assumed{color:#b91c1c}
</style>
<li>The v2 pipeline has 7 stages where v1 had 11. <span class="ev ev-source">from the source</span> <a href="#pipeline">How</a></li>
```

A key finding is a **fact**, never advice. "Only 3.6% of v1 lines survive
in v2" is a finding. "v2 should be the base for v1.5" is a verdict: it
belongs to the team, or to a briefing someone asks for. Likelihood and
confidence are different things: say "probably" for how likely, and use the
label for how well it is supported; do not let one stand in for the other.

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

### Who did what, and where it is heading (`data-part="history"`)

Several people read and steer a page. A newcomer must see at once who took
part, what each of them did, what the page did in response, and which way
the work is going now. This is a record of the collaboration, not of how
the conclusions moved: say what was asked, added, questioned and redone,
and leave the findings to their sections.

Gather it from three places before every version: the conversation (each
message a person wrote, with its time), `spacecat comments PAGE` (who
commented, who answered, what is open) and `spacecat versions PAGE`.

1. **Heading now**, first and on its own: one or two lines on what the work
   is currently looking at and who pointed it there, then what is waiting
   on whom ("Two questions wait for @ann; one research need is not taken
   up").
2. **Who took part:** a chip per person and per agent, with what they did
   in a word or two ("@rvs · asked, redirected twice", "@ann · 3 comments",
   "Research agents · 32 runs, 5 failed", "Presenter · 6 versions").
3. **The timeline**, oldest first, one entry per event:

| Part of an entry | Holds |
|---|---|
| When | date, and time when several fall on one day |
| Who | the person's handle, or which agent |
| Kind | one badge: **Asked**, **Redirected**, **Gave an example**, **Withdrew**, **Commented**, **Answered**, **Researched**, **Page updated** |
| What | one short line; a person's own words when short ("look forward, not only at today") |
| Led to | what was added, redone or removed, each linked to its section, and the page version that carries it |

A change of direction is an entry of its own, saying what the focus moved
from and to ("from today's suppliers to where demand is going") and who
asked for it. Do not write "the conclusion changed from X to Y". A comment
nobody has acted on yet is an entry too, with "Led to: nothing yet".
Material that was removed is named here with who asked and why; nothing
vanishes without a line.

Use this as it is:

```html
<style>
.now{border:1px solid var(--accent,#1d4ed8);border-radius:8px;padding:14px 16px;margin:0 0 16px}
.now b{display:block;font-size:.8rem;letter-spacing:.06em;text-transform:uppercase;color:var(--accent,#1d4ed8)}
.who{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 20px;padding:0;list-style:none}
.who li{border:1px solid #d5d8de;border-radius:999px;padding:4px 12px;font-size:.9rem}
.timeline{list-style:none;margin:0;padding:0 0 0 18px;border-left:2px solid #d5d8de}
.timeline li{position:relative;padding:0 0 22px 18px}
.timeline li::before{content:"";position:absolute;left:-25px;top:6px;width:12px;height:12px;border-radius:50%;background:#fff;border:2px solid var(--accent,#1d4ed8)}
.timeline li.agent::before{border-color:#9aa1ad}
.timeline .meta{font-size:.85rem;color:#5b6472}
.timeline .kind{font-size:.72rem;font-weight:700;letter-spacing:.05em;text-transform:uppercase;border:1px solid currentColor;border-radius:4px;padding:1px 6px;margin-left:6px}
.timeline .led{font-size:.9rem;color:#5b6472;margin:4px 0 0}
</style>
<section id="history" data-part="history">
  <h2>Who did what, and where it is heading</h2>
  <p class="now"><b>Heading now</b> … what the work is looking at, who pointed it there, what waits on whom …</p>
  <ul class="who"><li>@rvs · asked, redirected twice</li><li>Research agents · 32 runs, 5 failed</li></ul>
  <ol class="timeline">
    <li><div class="meta">28 Aug, 01:07 · <b>@rvs</b><span class="kind">Asked</span></div>
      <div>… one line …</div>
      <p class="led">Led to: <a href="#layers">the layer map</a>, <a href="#costs">costs</a> · version 2</p></li>
    <li class="agent"><div class="meta">28 Aug · <b>Research agents</b><span class="kind">Researched</span></div>
      <div>13 studies in parallel; 3 came back empty and were redone.</div></li>
  </ol>
</section>
```

### Examples and hypotheses, checked (`data-part="checked"`)

People bring examples and hunches to research: "this looks like Broadcom
in set-top boxes", "Lockheed asked for this, so there is a market", "the
chips run too hot". The findings do not argue with them along the way. At
the end, once, the page checks each against what was found.

- **Collect them all:** from the first request, from later messages, from
  comments on the page, whoever gave them. If there are none, leave this
  section out.
- **One card each:** who gave it and when (link to its entry in the
  history); the example or hypothesis in one line, in their words;
  a verdict; **where it holds**, with links to the findings that show it;
  **where it does not**, with links; and what the research did not cover.
- **When several explanations compete, draw the matrix.** If people gave
  rival accounts of the same thing ("v2 is a rewrite" against "v2 is v1
  re-integrated"), put them in one table before the cards: explanations as
  columns, the main pieces of evidence as rows, each cell **fits**,
  **does not fit** or **says nothing**. The explanation worth most is the
  one with the least evidence against it, not the most for it; evidence
  that fits every column decides nothing, and the table shows that. Give
  it `class="matrix"`.
- **The verdict is a scale, not yes or no:** *holds*, *mostly holds*,
  *partly*, *mostly does not hold*, *does not hold*, or *not covered by
  this research*. Draw it (five segments, the reached ones filled) and say
  in one sentence what tips it.
- A hypothesis the research did not cover is a research need: `spacecat
  comment PAGE -block part:checked -research "what must be found out"`.
- **Withdrawn examples:** when a person says an example was only an
  illustration, or asks for it to be dropped, drop it from everything
  above and record that in the history. Here it gets one line ("withdrawn
  by @rvs on 28 Aug; checked once below" or, if they asked for it to be
  gone altogether, no card at all).
- **No recommendation.** The check says how far each idea is borne out by
  the evidence. It does not say what to do. That is the team's
  conversation, or a briefing someone asks for.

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
- **Headings state what was found.** Over every section, visual and group
  of paragraphs a heading that says it in a full short sentence ("The v2
  front end drops four pipeline stages", not "Pipeline" and not "How did
  the pipeline change?"), so the page can be read by its headings alone.
  Where nothing was established, the heading says that ("Nobody measured
  power").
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
- **Shapes are drawn too.** A finding about change over time, about parts
  that connect, about a flow or about what moved where is a diagram, not a
  paragraph: `spacecat guide diagrams`. Above every picture one sentence
  saying what it shows; on it, the labels and the numbers.
- **Estimates can be tried.** Where a number comes from a model with
  assumed inputs (a die size from gate count and density, a market from
  units and price), show the inputs as controls the reader can move and
  recompute the result beside the page's own figure
  (`spacecat guide interactive`). Each input carries its evidence label.
  The reader then sees which assumption the answer hangs on.
- **Tiles carry their caveat.** A big number on a tile has a small line
  beneath: "Unvalidated planning range, not a market size".
- **Comparisons are tables.** Options, cases, buyers, partners, before and
  after: columns, not prose. Give case tables a "what it does not
  establish" column.
- **Sets are explored, not listed and not cut.** More than about eight
  like things (products, vendors, layers of a chain, cost lines, estimates
  that disagree) go in an explorer: the whole set as a shape, each item
  opening to its full record and source in place. Never a 40-row table,
  and never a 6-row "selection" of one: `spacecat guide explore`.
- **Every number is printed from one facts table** (`data-part="facts"`),
  so each can show its kind and source and none can differ from itself.
- **Evidence stays open.** At most four `<details>` on the page, and only
  for raw model inputs, method detail and the full source list. What a
  reader needs in order to judge a finding is never folded.
- **Processes are numbered steps;** sets of like things are cards.
- **Check it, then look at it.** `spacecat check DIR -shots /tmp/shots`
  before every publish; fix what it lists, look at the screenshots at both
  widths, and fix what you see.

## Rules against defensive writing

- A heading states a finding, never a verdict. A finding is what the
  evidence shows ("Buyers pay for upkeep, not for chips"); a verdict is
  what to do or how to feel about it ("The market is large enough", "v2 is
  the better base"). The title is the exception: it names the subject.
- No finding is left out, softened or moved into a footnote because it cuts
  against a direction.
- Nothing vanishes because the direction moved: the history says what was
  removed, who asked and why.
- Every number carries its evidence label: measured, from the source,
  inferred or assumed.
- Words like "clearly", "only", "must" and "the answer" are a pitch
  speaking. Take them out.
- Before each version, read the page as a colleague who disagrees with the
  owner. Whatever they would call missing or slanted: fix it, or list it
  under `unknowns`.

## When it grows

New material goes into the findings. A comment or message that changes the
direction gets an entry in the history and moves "Heading now"; a new
example or hunch gets a card in the closing check. Neither rewrites the
title. If someone wants earlier material removed, they will say so: ask in
a comment when unsure ("Remove the earlier framing, or keep it beside the
new one?").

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
  and one line saying this page argues a case from it.
- It uses only what the report holds. It names the strongest objection from
  the report and answers it. A claim the report cannot back becomes a
  research need on the report, not a sentence on the proposal.
- Reply in the thread with the new page's address.

A **briefing** informs a named audience so they can decide; it may rank the
options. A **proposal** asks for a decision and says what is asked.
