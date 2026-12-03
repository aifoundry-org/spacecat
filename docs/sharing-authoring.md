# Sharing: why spacesheep pages look good, and how ours can

A study of the 49 public pages at `spacesheep.dev by one prolific author` and of the
180 KB skill file spacesheep gives to agents (`sheep.md`).

## Finding

The look is the agent's work, steered by the skill. It is not a rendering
feature of the service. Each page is one self-contained HTML file with inline
CSS, inline SVG and plain JavaScript, 70 KB to 1.5 MB, served as written.

Check: the ET-SoC-1 chip diagram, copied to our service with spacesheep's
injected scripts removed, renders and runs the same.

## What the pages are

| Kind | Example | Built from |
|---|---|---|
| Clickable schematic with zoom levels, played flows, a tour and a present mode | et-soc1-chip-diagram (1.5 MB) | inline SVG, vanilla JS |
| 3D scene | et-soc1-in-3d (630 KB) | WebGL, three.js pasted inline |
| Maths toy | orbifold-showcase | SVG, canvas, WebGL, KaTeX |
| Data explorer | 55 years of microprocessor data | SVG scatter, stat tiles, filter buttons |
| Illustrated essay | quantum computers still can't factor 21 | hero and section images in `img/`, 28 small SVGs, 22 collapsed details |
| Illustrated list | top 50 sandwiches | 101 images, one `<details>` per entry |
| Slide deck | gradient-dissent slides | sections marked as a deck |
| Session record | et-soc1-session-timeline | exported agent session |

Shared traits: finding-first headings, stat tiles, direct labels on charts,
keyboard shortcuts, phone layout, print styles, sources in a collapsed
block, a long precise description.

## Where the quality comes from

1. **A long, opinionated skill.** Design rules with reasons: show instead
   of tell (a table mapping content shape to chart form), a prose budget of
   about 500 words, contrast ratios, phone first, no fixed widths, no hover
   only content, no accent stripes, corner radius at most 8px, never
   invent data for a chart.
2. **Topic packs.** The skill is cut into parts (design, math,
   presentations, photography, forms, moving parts, paper…) so an agent
   loads only what the page needs.
3. **A look-at-it gate.** The agent must screenshot the published page at
   1280 and 390 px wide, apply a "squint test", and fix before telling the
   person.
4. **Lint at publish.** The service answers a publish with warnings:
   missing viewport tag, missing description, prose only, card radius,
   missing comment anchors. It refuses invalid inline JavaScript.
5. **Saved looks.** A "design system" is a short Markdown note of colours,
   fonts and tone that the agent reads before building.
6. **Platform parts.** Marked-up HTML gets behaviour for free: KaTeX for
   TeX, decks (`data-ss-deck`), carousels, forms, a chart element.
7. **Named parts.** `data-ss-thing="chip/shire-3"` lets a comment stay on a
   part of a diagram that redraws.
8. **Self-hosted images.** The agent finds licensed photos, downscales
   them and publishes them beside the page; no hotlinks.
9. **Iteration.** The chip page carries twelve flows and an 18-slide tour.
   That is many sessions of comment, fix, republish.

## What we built

| Need | Where |
|---|---|
| Design standards for the model | `shelley share guide [TOPIC]`, from `share/guide/*.md`: index, design, charts, interactive, decks, math, images, looks. The `sharing` skill sends the model there |
| Verify before showing | a step in the guide: screenshot at 1280 and 390 px with the browser tool |
| Lint at publish | `share/lint.go`; `publish` prints the warnings |
| Saved looks | `shelley share look list\|show\|save\|delete`; readable by every user |
| Named parts | `data-part` and `data-part-label`, honoured by `anchor.js`, which also follows pages that redraw |
| Full-window pages | the page sits below the viewer's bar; the pin button moved into the bar |
| Links to a view | the page's `location.hash` is mirrored into the viewer's address |

Not built: maths and decks as service features (the guide gives
self-contained patterns instead), image generation, and an MCP server.
Shelley's agents reach the service with `shelley share`; MCP would matter
only for other agents.
