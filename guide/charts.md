# Charts

Draw charts yourself, as inline SVG or as HTML bars. No chart library is
needed for the charts a report uses, and hand-drawn ones are smaller and
label better.

## Rules

- **One chart answers one question.** Its title is the answer.
- **Position beats length beats angle beats area.** Bars and dots on a
  shared axis are read accurately. Pies and bubbles are not.
- **Never two y-axes.** Use two charts, one above the other.
- **Label directly.** Values at bar ends and line ends. A legend only when
  there are two or more series, and then prefer labels at the line ends.
- **One series is the story.** Give it the accent colour; draw the rest
  grey.
- **Bars start at zero.** Lines may not, if the axis says so.
- **Sort** bars by value unless the categories have a natural order.
- **Few gridlines**, pale. No borders round the plot. No 3D, no gradients.
- **Round numbers** to what the reader needs: 1.2 M, not 1,203,948.
- **Say where the data is from** in one line under the chart.

## Bars in plain HTML

Fluid on any screen, and readable with scripts off.

```html
<style>
.bars{display:grid;grid-template-columns:max-content 1fr max-content;gap:6px 10px;align-items:center;font-size:.95rem}
.bars i{display:block;height:14px;background:#c9ccd3;border-radius:2px}
.bars .hot i{background:var(--accent)}
.bars span:last-child{font-variant-numeric:tabular-nums}
</style>
<div class="bars" role="img" aria-label="p95 latency by region, in milliseconds">
  <span>Frankfurt</span><span class="hot"><i style="width:100%"></i></span><span>410</span>
  <span>Virginia</span><span><i style="width:52%"></i></span><span>212</span>
  <span>Tokyo</span><span><i style="width:47%"></i></span><span>193</span>
</div>
```

## SVG that fits any width

Give the SVG a `viewBox` and let CSS size it. Never set only pixel
`width` and `height` attributes.

```html
<svg viewBox="0 0 640 260" style="width:100%;height:auto" role="img" aria-label="p95 latency by day">
  <g stroke="#e5e5ea"><path d="M40 40H620M40 110H620M40 180H620"/></g>
  <g font-size="12" fill="#52514a"><text x="34" y="44" text-anchor="end">400</text><text x="34" y="184" text-anchor="end">200</text></g>
  <polyline fill="none" stroke="#2a62d6" stroke-width="2.5" points="40,60 185,58 330,150 475,172 620,176"/>
  <text x="620" y="166" text-anchor="end" font-size="13" font-weight="600" fill="#2a62d6">212 ms</text>
</svg>
```

Compute the points in a script from an inline data array when there are
more than a handful. Keep text in the SVG at 12 px or more at phone
width: with a 640-unit viewBox on a 390 px screen, a 12-unit label is
7 px. For dense charts, draw a second, simpler layout under 640 px, or
let the chart scroll inside a wrapper.

## Many points

- Show every value on tap as well as on hover: a click selects the point
  and writes its details into a fixed line under the chart.
- Log axes need the word "log" on them.
- Filters are real buttons with `aria-pressed`. The chart title changes
  with the filter, so a screenshot is never ambiguous.

## Tables

- Numbers right-aligned, tabular figures, units in the header.
- Sorted by the column that matters.
- A thin bar in a cell when rows are compared.
- More than three columns: wrap in `overflow-x:auto`, or restack each row
  as a card under 640 px.
