# A site: one page with many sections

Some work is too large to read top to bottom: two subjects compared along
a dozen lines, a study with source reports worth reading in full. A page of
40,000 px is not read; it is searched. Make it a **site**: the reader still
opens one page at one address, and finds a sidebar, an overview that
answers on one screen, and a section per topic, each with its own link.

Use it when the page would pass about 3,000 words, or has several subjects
each with the same set of topics, or has long source material to attach.
Below that, one page is better.

## You write a folder; publishing makes the page

    PAGE_DIR/
      head.html                    what goes in <head>: <title>, description, share-kind, your <style>
      pages/
        01-overview.html           first file = what opens first
        02-minion/01-lineage.html  a directory is a group in the sidebar
        02-minion/02-pipeline.html
        03-maxion/01-lineage.html
        08-method.html
        09-source-reports/audit.md Markdown works too: attach long reports whole
      img/…                        anything else is published beside it

    spacecat publish PAGE_DIR -slug PAGE -m "Adds the pipeline section"

- Each file is a **fragment**: start with one `<h1>`, no `<html>`,
  `<head>` or `<body>`. Its `<h1>` is its name in the sidebar. Where the
  sidebar wants a shorter name, say it: `<h1 data-nav="Overview">The
  report's full title</h1>`. The overview's `<h1>` is the report's title.
- The number prefix orders files and groups and is dropped from addresses:
  `pages/02-minion/01-lineage.html` is `#/minion/lineage`. A directory
  `02-minion` shows as the group "Minion".
- Link to a section with `<a href="#/minion/lineage">`, to a spot inside
  one by its id: `<a href="#stage-table">`. Images and files: paths from
  the folder's top (`img/a.svg`).
- Do not write an `index.html`: it is made from `pages/` every time.
- Styles and scripts in `head.html` apply to every section. A script in a
  fragment runs once, at load, even when its section is not showing.
- One version is the whole site. Change one small file, publish again.

Small files are the point: write and fix one section at a time, and never
hold the whole site in your head or in one edit.

## What goes where

| Section | Holds |
|---|---|
| Overview (first file) | the answer on one screen: the key findings with their evidence labels, tiles for the main numbers, one card per subject saying in a sentence what was found, each linking to its section. Then the question in a few lines, and "New to this? Start here" |
| One group per subject, or per theme | sections of one screen or two, each stating one finding in its `<h1>` and showing it: a diagram or chart first, then the table, then prose |
| Across subjects | comparisons that need both sides in view: the same diagram twice, a table with a column each |
| Disagreements, unknowns, to settle | as in a research report, one section each or one together |
| Method, history | how it was researched, who did what |
| Checked | examples and hypotheses, checked, last before the sources |
| Source reports (a group of `.md` files) | the long material the findings rest on, whole, so a reader can check without leaving the page. Link to them from the findings |

Everything in `spacecat guide research` still holds: the same `data-part`
names (lint looks for them across all sections), key findings first,
evidence labels, headings that state findings, no recommendation.

- **Overview first, detail on demand.** The overview must stand alone: a
  reader who never clicks leaves with the findings. Every card and number
  on it links to the section that shows the evidence.
- **Each section stands alone too.** People arrive by a link to it. Say in
  its first line what it shows; do not rely on the section before.
- **The same layout for the same thing.** If two subjects are each
  examined along the same topics, give them the same sections in the same
  order with the same diagrams, so they can be compared by flipping.
- **A section is short.** One finding, shown. If it scrolls past three
  screens, split it.
- **Draw.** A site has room: every section that has a shape gets its
  picture (`spacecat guide diagrams`).

Comments work as on any page: a reader pins one to a block, and opening it
from the list brings up the section it is in. Give the blocks worth
discussing a `data-part` name that says where they are
(`data-part="minion/pipeline/stages"`).

## Look at it

Open the overview and at least three sections at desktop width and at
390 px (the sidebar becomes a menu button). Click through the sidebar once.
Follow every link from the overview.
