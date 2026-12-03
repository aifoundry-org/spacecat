# Images

Use a photograph to show what something looks like: a place, an object, a
person, a dish. Never as decoration, and never where a chart belongs.

## Getting them

- Use only images whose licence allows it. Openverse and Wikimedia
  Commons have search APIs that return the file address, the creator and
  the licence:

  ```bash
  curl -s "https://api.openverse.org/v1/images/?q=vada+pav&license_type=commercial&page_size=5"
  ```

- Write down creator, licence and source page for each one you use.
- Do not present a generated image as a photograph of a real thing.

## Publish them with the page

Do not link to another site's file: it disappears, it is slow, and it
tells that site who read your page. Download, shrink, and publish the
folder.

```bash
mkdir -p page/img
curl -sL "$FILE_URL" -o /tmp/raw.jpg
# ImageMagick, if installed; any tool that resizes will do.
# 1600 px wide is enough for a full-width picture, 800 px for one in the text. Never enlarge.
convert /tmp/raw.jpg -resize '1600x>' -strip -quality 82 page/img/hero.jpg
shelley share publish ./page
```

Aim for under 300 KB each. Many pictures: `loading="lazy"` on all but the
first.

## On the page

```html
<figure>
  <img src="img/hero.jpg" alt="A vada pav on a steel plate, split to show the potato fritter" width="1600" height="900"
       style="width:100%;height:auto;border-radius:6px">
  <figcaption>Vada pav, Mumbai. Photo: A. Person, CC BY 4.0.</figcaption>
</figure>
```

- `alt` says what is in the picture, for someone who cannot see it.
- `width` and `height` attributes give the shape, so the page does not
  jump as pictures load.
- Crop to one shape across a set (`aspect-ratio:3/2;object-fit:cover`).
- Text never sits on a picture without a solid or strongly dimmed ground
  under it.
- Credits: in the caption, or in one "Picture credits" block at the end.
