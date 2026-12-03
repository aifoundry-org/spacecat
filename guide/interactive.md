# Interactive pages

Explorers, clickable diagrams, simulations, small tools.

## Shape

- **Works at rest.** The first screen shows a meaningful state with no
  input. Start on the most interesting setting, not an empty one.
- **Says what to do** in one line near the controls: "Click a part for
  details; double-click to go inside."
- **Fits the window.** The stage and its controls are on screen together,
  on a phone held upright and on a laptop.

  ```css
  #stage{display:grid;grid-template-rows:auto minmax(0,1fr) auto;height:100dvh;min-height:520px;overflow:hidden}
  ```

  The viewer places the page below its own bar, so `100dvh` is the space
  you really have.
- **Explanation below the fold.** After the stage, ordinary document
  sections say what the reader is looking at and where the numbers come
  from.

## Controls

- Real `<button>`, `<input>`, `<select>` elements, at least 44 px tall.
- Toggles carry `aria-pressed`. The pressed state differs by more than
  colour.
- Keyboard: keys for the main actions, listed in one line on the page.
  Ignore keys while focus is in a field. Do not use `c` or `Escape`: the
  viewer uses them for comments.
- Every hover effect also works on tap. Details appear in a fixed panel,
  not a tooltip that a finger covers.
- State goes in `location.hash`. The viewer mirrors it into the page's
  address, so a copied link opens the same view. Read it on load and on
  `hashchange`.
- Respect `prefers-reduced-motion`: no autoplay, shorter transitions.

## Diagrams

- Inline SVG with a `viewBox`. Group each part in a `<g>`.
- Lines that mean flow have arrowheads; lines that mean containment do not.
- A legend for every colour and line style used.
- Zoom levels: a breadcrumb showing where the reader is, and one obvious
  way back out.
- For a sequence, draw the whole path dimmed and light the current stage;
  give Play, a step button and a speed.
- Measured and inferred parts look different, and the legend says which is
  which.

## Name the parts people will talk about

Readers pin comments to blocks. On a page that redraws, give each part a
stable name and the comment stays with the part:

```html
<g data-part="chip/shire-3" data-part-label="Shire 3">…</g>
<section data-part="controls" data-part-label="Playback controls">…</section>
```

Use the same name every time you draw the part. Names are paths, broad to
narrow. `shelley share comments` then shows `part:chip/shire-3` and the
label, which tells you exactly what the reader meant.

## Code

- Plain JavaScript in one `<script>` at the end. No build step.
- Data in an inline `<script type="application/json" id="data">` block,
  read with `JSON.parse`. Escape `<` as `\u003c` inside it.
- Render the first state as HTML or SVG in the source where you can, so a
  script error does not leave a blank page.
- A large library (three.js, d3) may be loaded from a CDN over HTTPS with
  an exact version in the address. Small helpers are written inline.
- WebGL: test for it and show a sentence instead when it is missing.
- Animate with `requestAnimationFrame`, and stop when the tab is hidden.
- The page runs in a sandbox with an origin of its own. `localStorage`
  and cookies throw there, and it cannot call this machine's services.
  Keep state in memory and in `location.hash`.

## Before you show it

Click through every control with your browser tool, at both widths. Watch
the console for errors. A control that does nothing is worse than no
control.
