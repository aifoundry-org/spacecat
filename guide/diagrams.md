# Diagrams: drawing what was found

A picture earns its place when the finding has a shape. Then one diagram
tells in seconds what four paragraphs tell badly. Without a finding behind
it a picture is decoration: leave it out.

## Pick the picture by the shape of the finding

| The finding is about | Draw | Not |
|---|---|---|
| change over time, a history, milestones | a timeline: one axis, events as marks with a date and three words | a paragraph of dates |
| parts and how they connect (a chip, a system, an organisation) | a block diagram: boxes inside boxes, lines only where something flows | a bulleted list of components |
| before and after, or two designs | the same diagram twice, side by side, same layout, with what changed in the accent colour | two separate descriptions |
| what moved where (code reused, money, people) | a flow: sources left, destinations right, band width by amount | a table of pairs |
| the same measure across several things | bars, or small multiples: one small chart per thing, same scale | one crowded chart, or a table |
| a share of a whole | one bar split in two or three, each part labelled with its figure | a pie |
| steps in order | numbered boxes left to right, wrapping on a phone | prose with "then" |
| evidence against explanations | a matrix: fits, does not fit, says nothing | a paragraph per explanation |
| a range or an uncertainty | a bar from low to high with the best estimate marked | "between X and Y" |
| a trend inside a table row | a sparkline in the cell (inline SVG, 80 by 20) | a column of twelve numbers |

## Rules for every picture

- **One message.** Above the picture, as its heading or first line of the
  caption, one sentence saying what the reader should see: "v2 keeps the
  libraries and replaces the core". If you cannot write that sentence, the
  picture is not ready.
- **Wrap it:** `<figure class="diagram">` … `<figcaption>`. The caption
  says what it shows, then in grey what the numbers are (their evidence
  label) and what the picture leaves out.
- **Labels on the thing.** Names sit on or beside the boxes, bars and
  lines. No legend to look up when a direct label fits.
- **Numbers on the picture.** Print the value at the end of each bar and
  beside each band. A reader must not have to estimate from an axis.
- **Same thing, same place, same colour** across every picture on the page.
  One accent colour marks what the picture is about; everything else is
  grey.
- **No label touches another.** Text set along one line collides as soon
  as two marks are close: alternate labels above and below, step their
  heights, or number the marks and list them under the picture. Check it
  in the screenshot; this is the commonest fault in a drawn timeline.
- **No ornament:** no shadows, gradients, 3D, icons for their own sake, or
  grid lines the reader does not need.
- **Readable at 390 px.** Give the SVG a `viewBox` and `width:100%`; text
  in it no smaller than 12 px at phone width. A wide diagram gets a second,
  stacked layout or scrolls inside its own `overflow-x:auto` box.
- **It names its parts.** Give each box or group `data-part="diagram/NAME"`
  so a reader can pin a comment to it.
- **Clickable when there is more to say:** a box may reveal its detail
  below the diagram (`spacecat guide interactive`), never only on hover.

## How to build them

Use HTML and CSS grid for boxes in boxes: it wraps on a phone, text is
selectable, and each box can carry a `data-part`. Use inline SVG for
timelines, flows, bars and anything with lines between things. No images of
diagrams, no chart library for a handful of bars.

```html
<figure class="diagram" data-part="diagram/pipeline">
  <h3>The v2 front end drops four stages</h3>
  <div class="stages">
    <div class="row"><b>v1</b><span>F1</span><span>F2</span><span class="gone">F3</span><span>D1</span><span class="gone">D2</span>…</div>
    <div class="row"><b>v2</b><span>F1</span><span>F2</span><span>D1</span>…</div>
  </div>
  <figcaption>Stage names from the RTL of both trees. <span class="ev ev-source">from the source</span>
    Struck-out stages exist only in v1. Timing was not measured.</figcaption>
</figure>
<style>
.diagram{margin:24px 0;padding:16px;border:1px solid #d5d8de;border-radius:8px}
.diagram h3{margin:0 0 12px;font-size:1rem}
.diagram figcaption{margin-top:12px;font-size:.85rem;color:#5b6472}
.stages .row{display:flex;flex-wrap:wrap;gap:4px;align-items:center;margin:6px 0}
.stages span{border:1px solid #9aa1ad;border-radius:4px;padding:4px 10px;font-size:.85rem}
.stages .gone{border-style:dashed;color:#9aa1ad;text-decoration:line-through}
</style>
```

A timeline in SVG: one horizontal line, a circle per event, the date above
and the label below, alternating heights when they crowd; on a phone turn
it vertical (the history starter in `spacecat guide research` is one).

## Before you publish

Look at each picture alone, at both widths, and ask: does the sentence
above it say what I see? Could a number be read without guessing? Is
anything drawn that the research did not find? Never draw a box, a link or
a value the sources do not support; mark what is inferred with its label.
