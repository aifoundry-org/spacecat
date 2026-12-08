#!/usr/bin/env python3
"""Makes web/cat.png (the cat) and web/logo.png (the cat on a tile, for the
favicon) from art/cat.png, the hand-made pixel cat. Needs pillow."""
from PIL import Image, ImageChops, ImageDraw, ImageFilter

FUR, TILE = (245, 230, 220), (255, 250, 243)
art = Image.open("art/cat.png").convert("RGBA")
art = art.crop(art.getchannel("A").point(lambda a: 255 * (a > 127)).getbbox())
# A pale edge keeps the black outline readable on a dark bar.
pad = 12
cat = Image.new("RGBA", (art.width + 2 * pad, art.height + 2 * pad))
cat.paste(art, (pad, pad))
edge = cat.getchannel("A").filter(ImageFilter.MaxFilter(2 * pad - 1))
cat = Image.alpha_composite(Image.merge("RGBA", [Image.new("L", cat.size, v) for v in FUR] + [edge]), cat)


def save(im, width, path):
    im = im.resize((width, round(im.height * width / im.width)), Image.LANCZOS)
    alpha = im.getchannel("A")
    im = im.convert("RGB").quantize(31).convert("RGBA")
    im.putalpha(alpha)
    im.save(path, optimize=True)


save(cat, 240, "web/cat.png")
side = cat.width + 80
tile = Image.new("RGBA", (side, side))
ImageDraw.Draw(tile).rounded_rectangle((0, 0, side - 1, side - 1), side // 5, TILE)
tile.alpha_composite(cat, (40, (side - cat.height) // 2))
save(tile, 192, "web/logo.png")
