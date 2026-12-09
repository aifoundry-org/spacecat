# Data a reader explores

Research turns up sets: forty products, sixty companies in five layers,
nine cost lines, three analysts who disagree. A long table of them is the
worst way to show them; cutting the table down to six rows is the second
worst, because the data is gone. The answer is a form the reader explores:
the whole set visible as a shape, each item one click from everything known
about it, without leaving the page.

**Nothing is dropped.** If the research found 43 items the page holds 43.
You shorten the words, never the data.

## The kit

You write a plain table. The kit draws the form. Put the kit beside the
page once and load it:

    spacecat kit DIR          # writes DIR/kit.js
    <script src="kit.js"></script>     <!-- in <head> -->

Then wrap a table and say what it is:

    <figure>
      <h3>Which autonomy kits can be bought today, and from where?</h3>
      <div data-kit="gallery" id="kits" data-facets="Country,Autopilot">
        <table>
          <thead><tr><th>Kit<th>Maker<th>Price<th>Country<th>Autopilot
                     <th data-detail>What it does<th data-detail>Source</tr></thead>
          <tbody>
            <tr><td>Skynode X<td>Auterion<td>$1,490<td>US<td>PX4
                <td>Flight controller and mission computer on one board…
                <td><a href="https://…">product page</a></tr>
            …
          </tbody>
        </table>
      </div>
      <figcaption>43 kits found on sale in May 2026. Prices are list prices
        <span class="ev ev-source">from the source</span>.</figcaption>
    </figure>

A card shows the name and up to three short columns (a price, a country,
a yes or no); long columns wait for the click. So give every set a few
short columns to sort and filter by, beside the sentences: split "US (San
Diego), ships PX4" into Country `US` and Autopilot `PX4`.

The table is the data and the fallback: with scripts off it still shows,
and "Show as table" brings it back, sortable. The first column names the
item. Every item gets an address (`#kits--skynode-x`) that opens it, and a
part name (`kits/skynode-x`) so a comment can be pinned to it.

## Pick the form by what the data is

| The data is | Form | Mark-up |
|---|---|---|
| Many like things, each with attributes (products, vendors, cases) | **gallery**: cards, filter chips, search; a card opens its full record | `data-kit="gallery" data-facets="Col,Col"`; optional `data-group="Col"`. Columns marked `<th data-detail>` show only when opened. A cell may list several values: `US, Ukraine`. |
| Things in layers or stages (a supply chain, a stack, a pipeline) | **layers**: one band per layer, names as chips; a chip opens the record | `data-kit="layers" data-group="Layer"`. Rows in the order the bands should stack. |
| What feeds or depends on what (a supply chain, a pipeline, who sells to whom) | **flow**: boxes in columns by how far down the chain they are, joined by lines; a box lights up what it feeds and what feeds it | `data-kit="flow"` with a `Feeds` column naming the rows each row feeds, comma separated. Up to about 25 rows. |
| Two things crossed (products × requirements, players × layers) | **matrix**: a heat grid; a cell opens what is behind it | `data-kit="matrix"`, first column `<th>`. `data-scale="yes,partly,no"` tones words; numbers tone themselves. Put the explanation in the cell: `yes<span data-more> because…</span>`. |
| Numbers that disagree or carry a range (market sizes, prices from several sources) | **ranges**: one line per thing, a dot per source, a bar from lowest to highest | `data-kit="ranges" data-unit="$bn"`; one row per estimate, same first cell for the same thing; `data-log` when they span 100×. |
| Parts of a whole, with parts inside (a bill of materials, a budget, a market split) | **breakdown**: a split bar; a part opens, and opens again into its own parts | `data-kit="breakdown" data-unit="USD"` with a `Parent` column naming the row a part belongs to (empty at the top). |
| Every number the page states | **facts**: one table; numbers elsewhere are printed from it | `data-kit="facts"` with columns Id, Value, Kind, Source. In the text: `<span data-fact="bom-total"></span>`. |

Not in the kit, and drawn by hand (`spacecat guide diagrams`,
`spacecat guide charts`): change over time (a timeline or a line chart),
two measures against each other (a scatter).

**A report about a chain or a market opens with its map.** If the subject
has stages or layers (chip, module, kit, aircraft), the first figure is a
`flow` or `layers` explorer of the whole of it, before any finding: the
reader needs the map to place everything else. Use the form the data is,
not the one you used last: stages are not a gallery, scores are not
ranges.

**Every set in the report is an explorer, the largest first.** Before
writing, list the sets the research produced (count the rows of the big
tables in the studies) and give each one over eight rows its explorer in
the section that discusses it, with all its rows. Long tables in attached
Markdown studies become galleries by themselves at publish; that does not
excuse the report from showing the important ones where the argument is. Six items or fewer need no explorer: a plain table or cards.

## One figure, one question

- **The heading over each explorer is the question it answers**: "Which
  layers have a non-Chinese supplier?" not "Supplier overview". If you
  cannot write the question, you do not know what the figure is for.
- **Write the design note first**, as an HTML comment above the figure,
  four lines: the question; the data (what, how many, from where); the form
  and why this one; what a reader should be able to find in ten seconds.
  A figure whose note you cannot write is not ready to build.
- **Under it, one line**: how many items, when collected, what the numbers
  are (measured, from the source, inferred, assumed), what is missing.
- **Three depths, in place.** The shape at a glance; an item's record on a
  click; the source one more click away, as a link in the record. A reader
  never has to leave the page or lose their place to go deeper.
- **The text beside it says what to notice**, in a sentence or two, and
  links to the items it names: `<a href="#kits--skynode-x">Skynode X</a>`.

## Numbers come from the facts table

A number typed twice will one day differ from itself. A research page
keeps one facts table near the end (`data-part="facts"`), one row per
number, and prints from it:

    The airframe is <span data-fact="airframe-share"></span> of the cost.

    <tr><td>airframe-share<td>38%<td>inferred<td>Teardown BOM, row 4 ÷ total</tr>

The reader selects the number and sees its kind and source. A number that
names no fact shows as a red `?id`, and the check refuses the page.
Do this for every number a reader might quote; a count in passing ("three
vendors") need not.

## Check before you publish

    spacecat check DIR -shots /tmp/shots

opens the page in a real browser at 1280 px and at 390 px, opens every
item of every explorer, and prints what is wrong: script errors, sideways
scrolling, links to anchors that are not there, pictures that did not
load, kit mistakes, missing facts, text under 12 px, plain tables over 15
rows. It saves screenshots cut into screen-sized pieces. **Look at them**:
the check finds what is broken, not what is ugly or confusing. Fix, run it
again, publish when it prints `ok` for both widths.

## The standard an explorer meets

1. Its heading is the question it answers.
2. It holds every item the research found.
3. Its numbers are printed from the facts table or sit in its own table.
4. It works at 390 px, by keyboard, and in a dark colour scheme.
5. With scripts off, the table shows.
6. Measured and assumed look different (`ev` labels in the cells).
7. Every item opens to its source.
8. `spacecat check` prints `ok`.

## A visual pass, when asked

When the owner asks to make a page more visual, do not start drawing.
First survey: list every table and every paragraph that holds a set or a
comparison, name one to three forms each could take, rank them by how much
a reader gains, and post the top five as a comment for the owner to pick
from. Build what they pick, one figure at a time, checking each.
