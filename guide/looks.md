# Looks

A look is a short Markdown note that says how someone's pages should
appear. Every user of this machine can read every look, so a team can keep
one.

```bash
shelley share look list
shelley share look show acme            # yours
shelley share look show @tanya/acme     # someone else's
shelley share look save acme look.md
```

## Following one

Its colours, fonts, corners and tone replace the defaults in `design`.
Where it is silent, the defaults stand. The rules on phones, contrast and
structure always hold: if a look's colours fail contrast, keep the hue and
darken it, and tell the user.

## Writing one

When the user says "save this as our look" or describes a house style,
write the note in plain words, one heading per part, with exact values:

```markdown
# Acme: calm, dense, engineering reports

## Colour
- Ground #ffffff, text #14161a, secondary text #4a4f57
- Accent #0b6e4f (links, the highlighted series)
- Lines #e3e6ea

## Type
- Inter from Google Fonts, weights 400 and 650; system-ui as fallback
- Body 17px/1.6; headings 650 weight, tight tracking

## Shape
- Corners 4px. Thin borders, no shadows.

## Tone
- British spelling. No exclamation marks. Findings as headings.

## Always
- A "Sources" block at the end. Dates as 3 Dec 2026.
```

Keep it under a page. A look is rules to follow, not a stylesheet to
paste.
