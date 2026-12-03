# Math

Typeset formulas with KaTeX, loaded over HTTPS with an exact version.

```html
<link rel="stylesheet" href="https://cdn.jsdelivr.net/npm/katex@0.16.11/dist/katex.min.css">
<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.11/dist/katex.min.js"></script>
<script defer src="https://cdn.jsdelivr.net/npm/katex@0.16.11/dist/contrib/auto-render.min.js"
  onload="renderMathInElement(document.body,{delimiters:[{left:'\\[',right:'\\]',display:true},{left:'\\(',right:'\\)',display:false}]})"></script>

<p>Each spin \(s_i \in \{-1,+1\}\) feels the couplings \(J_{ij}\):</p>
<div class="eq">\[ E(s) = -\tfrac12 \sum_{i,j} J_{ij}\, s_i s_j \]</div>
```

- Inline `\( … \)`, display `\[ … \]`. Do not use single `$`: prices
  break.
- One backslash per command in the published file. Read the file back
  after writing it: tools that escape strings double them, and `\\frac`
  prints as a line break and "frac".
- In JavaScript strings a lone backslash is eaten (`"\frac"` is a form
  feed). Use ``String.raw`\frac{1}{2}` `` and call
  `renderMathInElement(el, …)` on what you inserted.
- Write `<` as `\lt` inside math; a bare `a<b` opens a tag.
- A wide equation scrolls in its own box: `.eq{overflow-x:auto}`. Do not
  shrink it or break it for phones.
- Define every symbol in words next to its first use.
- For one or two simple expressions, skip KaTeX: `<var>`, `<sup>`, `<sub>`
  and the characters × − ≤ ≈ are enough.
