# Making a page worth sharing

A shared page is opened by a busy person, often on a phone, who decides in
five seconds whether to read it. Build for that person.

## The steps

1. **Decide the kind of page.** A document to read, a data explorer, a
   diagram to click through, a deck to present, a tool to use. If it
   reports research, an investigation or an exploration, it is a research
   report: read `spacecat guide research` before anything else.
2. **Outline it, then choose a form for each part.** For every section ask:
   can this be seen instead of read? Numbers become tiles and charts, steps
   become a timeline, structure becomes a diagram, options become a table.
   Prose carries only what a picture cannot: why, so what, what next.
3. **Check for a saved look**: `spacecat look list`. If the user named
   one, or has exactly one, read it and follow it.
4. **Write one self-contained HTML file.** CSS in a `<style>` tag, scripts
   inline, data inline. Pictures go beside it in a folder you publish whole.
5. **Publish**, read the warnings it prints, and fix them.
6. **Look at it before you say it is done.** `spacecat check DIR -shots
   /tmp/shots` opens it at 1280 px and at 390 px, tries what can be
   clicked, lists what is broken and saves screenshots: look at each. Fix and publish again if you see: text cut off or
   overlapping, sideways scrolling, a screen that is all prose, a chart
   without labels, anything under 14 px. Click every control once.
7. Give the user the address, once.

For a job that takes more than a minute, run `spacecat working SLUG
"what you are doing"` first and give the user the address straight away.

## Rules that always hold

- `<meta name="viewport" content="width=device-width, initial-scale=1">`.
- A `<title>` and a one-line `-description`.
- No fixed pixel widths on containers. `max-width` plus `width:100%`.
- The page never scrolls sideways. Wide tables and code scroll inside
  their own `overflow-x:auto` wrapper.
- Nothing is available only on hover. Phones have no hover.
- Never invent numbers to fill a chart. No data, no chart.
- The file works when opened from disk.

## Topics

Read the ones your page needs, before you write it.

| Run `spacecat guide …` | When the page has |
|---|---|
| `design` | always: layout, type, colour, writing |
| `research` | what research or an investigation found: how not to turn it into a pitch, and how to argue a case from it when asked |
| `site` | too much for one page: many sections behind a sidebar, source reports attached, still one page to the reader |
| `charts` | numbers |
| `explore` | a set of things: products, companies, layers, cost lines, estimates that disagree. Tables a reader filters and opens, a facts table, and `spacecat check` |
| `diagrams` | a finding with a shape: a timeline, a block diagram, a flow, before and after, a matrix |
| `interactive` | things to click: explorers, diagrams, tools, anything that fills the window |
| `forms` | answers to collect: an RSVP, a poll, a sign-up sheet, a shared checklist |
| `decks` | slides to present |
| `math` | formulas |
| `images` | photographs or illustrations |
| `looks` | a house style to follow or to save |
