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

## What we need

| Need | Form | Size |
|---|---|---|
| Design standards for the model | grow the `sharing` skill; split into files the skill points to, read on demand | the main lever |
| Verify before showing | a skill rule: screenshot at 1280 and 390 with Shelley's browser tool | words only |
| Lint at publish | checks in `share/`, printed by `shelley share publish` | small |
| Saved looks | `shelley share look` storing a Markdown note per user | small |
| Named parts | `data-part` honoured by `anchor.js` | small |
| Maths, decks | optional scripts the service adds when the page marks itself | medium |
| Full-window pages | drop the top spacer and move the pin button when a page fills the window | small; a bug today |
| Images | a search-and-download recipe in the skill; generated art needs an image model | words, plus a model |

Not needed: an MCP server. Shelley's agents already reach the service with
`shelley share`. MCP would matter only for agents other than Shelley.
Not `AGENTS.md` either: that is per project and always loaded; a skill is
loaded when the task calls for it.
