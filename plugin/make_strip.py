# Draws strip.png, the progress bar's frames. Needs Pillow.
from PIL import Image, ImageDraw
W, H, N = 480, 24, 61
im = Image.new("RGBA", (W, H * N), (0, 0, 0, 0)); d = ImageDraw.Draw(im)
for i in range(N):
    y = i * H; d.rounded_rectangle((0, y + 2, W - 1, y + H - 3), 6, fill="#2a2d31"); w = int((W - 4) * i / (N - 1))
    if w > 8: d.rounded_rectangle((2, y + 4, 2 + w, y + H - 5), 4, fill="#e0563f")
im.save("strip.png")
