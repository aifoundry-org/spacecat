# Research reports, and what is argued from them

A page that comes out of research, an investigation or an exploration is,
unless the user says otherwise, a **research report**: something a team
reads to discuss and review, each reader reaching their own view. It is not
a pitch. Mark it in `<head>`:

    <meta name="share-kind" content="research">

The usual failure is a page that picks the conclusion the user seemed to
want and lines the research up behind it. That page is defensive: it hides
what does not fit, and its reader can only agree or distrust it.

## The question is the first request, not the last message

- **The question** is what the research set out to learn: the first request,
  in the user's words. Quote it at the top.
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
| The question | `question` | the first request, quoted; scope; what was and was not looked at |
| What was found | `findings/NAME`, one per topic | facts, with the source next to each |
| Where the evidence disagrees | `disagreements` | sources that contradict each other; for each main finding the strongest thing found against it |
| Examples | `examples` | real cases, labelled as cases: what each shows and what it cannot show |
| What is not known | `unknowns` | what was not looked for, not found, or only assumed |
| What changed and why | `changes` | framings and numbers the work moved away from, kept, with the reason |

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
