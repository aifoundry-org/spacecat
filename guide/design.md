# Design

## Structure

- **Conclusion first.** The top screen states the finding. Evidence
  follows, background last.
- **It must work as a skim.** Read only the headings, the bold lead
  phrases and the pictures. If the argument is not there, restructure.
- **Headings say the point**, not the topic: "Latency fell 40% after the
  fix", not "Latency".
- **Groups of three to five.** More than that, split or make a table.
- **Summary first, detail on request.** Put long detail, method and
  sources in `<details>` blocks.
- **One idea per section.**

## Pick the form before you write

| The content is | Show it as |
|---|---|
| one number that matters | a tile: the number large, a short label, the change against a named period |
| two to five headline numbers | a row of tiles at the top |
| sizes across categories | horizontal bars, largest first, value at each bar's end |
| change over time | a line chart |
| a share of a whole | one stacked bar |
| before and after | two dots joined by a line, per item |
| more than seven items with values | a sorted table |
| steps or dates | a numbered sequence or a timeline |
| options with trade-offs | a comparison table, verdict in the top row |
| parts and how they connect | a diagram of labelled boxes and lines |
| a mechanism | something the reader can operate |

A document page should hold about 500 words of prose. Three paragraphs in a
row mean one of them should have been a picture. A sentence with two
numbers in it should have been a tile or a chart.

## Type

- Body 17–19 px, line height 1.5–1.65.
- Lines of 55–75 characters: put `max-width:38em` on the text column, not
  on `body`.
- A consistent scale, each step about 1.25 times the last. Headings differ
  by size and weight.
- `text-wrap:balance` on headings. `font-variant-numeric:tabular-nums` on
  columns of numbers.
- System font stack unless a look says otherwise:
  `system-ui,-apple-system,"Segoe UI",sans-serif`.
- Contrast: main text at least 7:1 against its ground, secondary text at
  least 4.5:1. "Muted" means smaller or lighter weight, not hard to read.

## Colour

- White ground, near-black text (`#1a1a1f`). No tinted or cream grounds
  unless a look asks for one.
- One accent colour. Colour means something or it is not used.
- Green is good, amber is caution, red is trouble. Red never fills a
  background; it marks the one thing that is wrong.
- Cards: a thin border on all four sides (`1px solid #e5e5ea`), corner
  radius 4–8 px, no heavy shadow. No thick coloured bar down one side.
- If you support dark mode, do it with CSS variables and
  `@media (prefers-color-scheme:dark)`, and check both.

## Layout

- One column for reading. Columns side by side only to compare.
- A spacing scale built on 8 px. Lay out with flex or grid and `gap`.
- 2–3 rem between sections.
- Page padding `clamp(16px,4vw,32px)` so text never touches the edge.
- Card grids: choose the column count from the number of cards so none is
  left alone on the last row (4 → 2×2, 5 → 3+2, 6 → 3×2). One column
  under 640 px.
- Grid and flex children refuse to shrink below their content. Write
  columns as `minmax(0,1fr)`, never bare `1fr`, and give flex children
  `min-width:0`, or one long word or wide table widens the whole page.
- Tap targets at least 44×44 px with space between them.
- Use `100dvh`, not `100vh`. Use `100%`, not `100vw`.
- `overflow-wrap:anywhere` on long identifiers and addresses.
- Add `@media print` rules: hide controls, open `<details>`, avoid
  breaking inside figures.

## Writing

- Short sentences. One fact each.
- Captions are one line and name the source. Full citations go in one
  collapsed "Sources" block at the end.
- Dates and times: say the zone, or render them in the reader's zone with
  `Intl.DateTimeFormat`.
- State what is measured and what is inferred. Mark inferred parts
  visibly (a dashed outline, a label).

## A starting point

```html
<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Latency fell 40% after the cache fix</title>
<style>
:root{--ink:#1a1a1f;--ink2:#52514a;--line:#e5e5ea;--card:#f7f7f8;--accent:#2a62d6;--good:#17804f;--bad:#c2372f}
*{box-sizing:border-box}
body{margin:0;font:18px/1.6 system-ui,-apple-system,"Segoe UI",sans-serif;color:var(--ink);background:#fff}
main{max-width:46rem;margin:0 auto;padding:clamp(24px,5vw,56px) clamp(16px,4vw,32px) 96px;display:grid;grid-template-columns:minmax(0,1fr);gap:2.5rem}
h1{font-size:clamp(30px,6vw,46px);line-height:1.1;margin:0;text-wrap:balance;letter-spacing:-.01em}
h2{font-size:1.45rem;line-height:1.25;margin:0 0 .6rem;text-wrap:balance}
p{margin:0 0 .8rem;max-width:38em}
.kicker{font-size:.8rem;font-weight:700;letter-spacing:.08em;text-transform:uppercase;color:var(--accent)}
.lede{font-size:1.2rem;color:var(--ink2)}
.tiles{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px}
.tile{border:1px solid var(--line);background:var(--card);border-radius:6px;padding:14px 16px}
.tile b{display:block;font-size:clamp(26px,5vw,38px);line-height:1.1;font-variant-numeric:tabular-nums}
.tile span{font-size:.85rem;color:var(--ink2)}
.wide{overflow-x:auto}
@media (max-width:640px){.tiles{grid-template-columns:1fr}}
@media print{details{display:block}button{display:none}}
</style>
</head>
<body><main>
<header>
  <p class="kicker">Checkout service · week 14</p>
  <h1>Latency fell 40% after the cache fix</h1>
  <p class="lede">The slow tail is gone in every region but one.</p>
</header>
<section class="tiles">
  <div class="tile"><b>212 ms</b><span>p95, down from 355 ms</span></div>
  <div class="tile"><b>5 of 6</b><span>regions under target</span></div>
  <div class="tile"><b>0</b><span>pages since Tuesday</span></div>
</section>
<!-- sections: a finding as the heading, one visual, at most two short paragraphs -->
</main></body>
</html>
```
