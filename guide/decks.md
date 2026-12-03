# Decks

A deck is one HTML file whose sections are slides. It reads as a document
when scrolled and presents one slide per screen.

## Slides

- One point per slide, stated in the heading as a sentence.
- At most about 30 words besides the heading, or one visual.
- Type scales with the window: `font-size:clamp(18px,2.4vw,34px)` on the
  slide, headings in `em`.
- First slide: title, who, date. Last slide: what you want from the room.
- Speaker notes in `<aside class="notes">`, hidden while presenting.

## Pattern

```html
<style>
.deck{height:100dvh;overflow-y:auto;scroll-snap-type:y mandatory}
.deck>section{min-height:100dvh;scroll-snap-align:start;display:grid;align-content:center;gap:1.2em;
  padding:6vmin 8vmin;font-size:clamp(18px,2.4vw,34px)}
.deck h1,.deck h2{font-size:1.9em;line-height:1.1;margin:0;text-wrap:balance}
.deck .notes{display:none}
.deck nav{position:fixed;bottom:12px;right:16px;font-size:14px;color:#52514a}
@media print{.deck{height:auto;overflow:visible}.deck>section{break-after:page}.deck .notes{display:block;font-size:.5em}}
</style>
<main class="deck" id="deck" tabindex="0">
  <section><h1>Churn halved after onboarding calls</h1><p>Q3 review · Sales</p></section>
  <section><h2>Churn fell from 8% to 4% in one quarter</h2><!-- one chart --></section>
  <nav id="count"></nav>
</main>
<script>
const deck = document.getElementById("deck"), slides = [...deck.querySelectorAll(":scope>section")];
const at = () => Math.round(deck.scrollTop / deck.clientHeight);
const go = (i) => slides[Math.max(0, Math.min(slides.length - 1, i))].scrollIntoView();
addEventListener("keydown", (e) => {
  if (["ArrowRight", "PageDown", " "].includes(e.key)) { e.preventDefault(); go(at() + 1); }
  if (["ArrowLeft", "PageUp"].includes(e.key)) { e.preventDefault(); go(at() - 1); }
  if (e.key === "f") document.documentElement.requestFullscreen();
});
deck.addEventListener("scroll", () => { count.textContent = at() + 1 + " / " + slides.length; location.hash = at() + 1; });
go((parseInt(location.hash.slice(1)) || 1) - 1); deck.focus();
</script>
```

Tell the user the keys: arrows to move, `f` for full screen. The slide
number is in the address, so a link opens on that slide.
