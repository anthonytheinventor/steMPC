# Draws the screen's pictures: rows, the divider, progress bars and scroll bars. Needs Pillow.
from PIL import Image, ImageDraw


def svg(name, w, h, body):
    open(name, "w").write(f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}">{body}</svg>\n')


def box(w, h, fill, r=6):
    return f'<rect width="{w}" height="{h}" rx="{r}" fill="{fill}"/>'


for name, w, h in (("row1", 666, 66), ("row2", 1206, 64), ("opt", 255, 66)):
    svg(name + ".svg", w, h, f'<rect y="{h - 1}" width="{w}" height="1" fill="#4a4b53"/>')
    svg(name + "_on.svg", w, h, box(w, h, "#464a5e") + f'<rect y="8" width="6" height="{h - 16}" rx="3" fill="#c7cce0"/>')
for name, w in (("line1", 516), ("line2", 1232)):
    svg(name + ".svg", w, 2, f'<rect width="{w}" height="2" fill="#35363d"/>')
svg("selected.svg", 376, 104, box(376, 104, "#c7cce0", 8))
N = 61
for name, W in (("strip.png", 516), ("strip2.png", 376)):
    H = 14
    im = Image.new("RGBA", (W, H * N), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    for i in range(N):
        y = i * H
        d.rounded_rectangle((0, y, W - 1, y + H - 1), 7, fill="#35363d")
        w = (W - 1) * i // (N - 1)
        if w > 13:
            d.rounded_rectangle((0, y, w, y + H - 1), 7, fill="#c7cce0")
    im.save(name)
W, H, N, T = 8, 436, 28, 90  # frame 0 is empty: the list fits
im = Image.new("RGBA", (W, H * N), (0, 0, 0, 0))
d = ImageDraw.Draw(im)
for i in range(1, N):
    y = i * H
    d.rounded_rectangle((0, y, W - 1, y + H - 1), 4, fill="#27282d")
    t = y + (H - T) * (i - 1) // (N - 2)
    d.rounded_rectangle((0, t, W - 1, t + T - 1), 4, fill="#8d91a3")
im.save("bar.png")
