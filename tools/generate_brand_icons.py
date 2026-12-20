#!/usr/bin/env python3
"""Generate custom Nordic-styled EDOProMod app icons (ICO, ICNS, and iOS PNGs)."""

import io
import math
import os
import struct
from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# Nord palette
NORD0 = (46, 52, 64, 255)      # #2E3440 Polar Night darkest
NORD1 = (59, 66, 82, 255)      # #3B4252
NORD2 = (67, 76, 94, 255)      # #434C5E
NORD3 = (76, 86, 106, 255)     # #4C566A
NORD6 = (236, 239, 244, 255)   # #ECEFF4 Snow Storm
NORD7 = (143, 188, 187, 255)   # #8FBCBB Frost teal
NORD8 = (136, 192, 208, 255)   # #88C0D0 Frost cyan
NORD9 = (129, 161, 193, 255)   # #81A1C1 Frost blue
NORD10 = (94, 129, 172, 255)   # #5E81AC Frost deep blue


def render_master_icon(size: int = 1024, opaque: bool = False) -> Image.Image:
    """Render a crisp supersampled geometric Nordic card-crest emblem."""
    img = Image.new("RGBA", (size, size), NORD0 if opaque else (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)

    pad = int(size * 0.05) if not opaque else 0
    radius = int(size * 0.21) if not opaque else 0

    # Outer badge background
    if opaque:
        draw.rectangle([0, 0, size, size], fill=NORD0)
    else:
        draw.rounded_rectangle([pad, pad, size - pad, size - pad], radius=radius, fill=NORD0)

    # Subtle inner border highlight
    inner_pad = int(size * 0.085)
    inner_r = int(size * 0.18)
    draw.rounded_rectangle(
        [inner_pad, inner_pad, size - inner_pad, size - inner_pad],
        radius=inner_r,
        fill=NORD1,
        outline=NORD3,
        width=max(2, int(size * 0.016)),
    )

    cx, cy = size * 0.5, size * 0.5

    def rotated_rect(center_x, center_y, w, h, angle_deg):
        rad = math.radians(angle_deg)
        ca, sa = math.cos(rad), math.sin(rad)
        hw, hh = w / 2.0, h / 2.0
        pts = [(-hw, -hh), (hw, -hh), (hw, hh), (-hw, hh)]
        return [(center_x + x * ca - y * sa, center_y + x * sa + y * ca) for x, y in pts]

    # Back duel card silhouette (angled left)
    back_card = rotated_rect(cx - size * 0.08, cy + size * 0.02, size * 0.42, size * 0.58, -14)
    draw.polygon(back_card, fill=NORD2, outline=NORD10)
    # Thicker outline on back card
    bw = max(2, int(size * 0.018))
    for i in range(4):
        draw.line([back_card[i], back_card[(i + 1) % 4]], fill=NORD10, width=bw)

    # Front duel card silhouette (angled right)
    front_card = rotated_rect(cx + size * 0.06, cy - size * 0.01, size * 0.44, size * 0.60, 8)
    draw.polygon(front_card, fill=NORD0)
    fw = max(2, int(size * 0.022))
    for i in range(4):
        draw.line([front_card[i], front_card[(i + 1) % 4]], fill=NORD8, width=fw)

    # Inner card art window on front card
    art_box = rotated_rect(cx + size * 0.075, cy - size * 0.075, size * 0.32, size * 0.32, 8)
    draw.polygon(art_box, fill=NORD1)
    aw = max(1, int(size * 0.012))
    for i in range(4):
        draw.line([art_box[i], art_box[(i + 1) % 4]], fill=NORD7, width=aw)

    # Card text bar lines at bottom of front card
    bar1 = rotated_rect(cx + size * 0.045, cy + size * 0.16, size * 0.28, size * 0.032, 8)
    bar2 = rotated_rect(cx + size * 0.032, cy + size * 0.215, size * 0.20, size * 0.028, 8)
    draw.polygon(bar1, fill=NORD9)
    draw.polygon(bar2, fill=NORD3)

    # Central Nordic Frost crystal diamond emblem inside the card art window
    ex, ey = cx + size * 0.075, cy - size * 0.075
    r_out = size * 0.125
    r_mid = size * 0.078
    r_in = size * 0.036

    outer_d = [(ex, ey - r_out), (ex + r_out * 0.78, ey), (ex, ey + r_out), (ex - r_out * 0.78, ey)]
    mid_d = [(ex, ey - r_mid), (ex + r_mid * 0.78, ey), (ex, ey + r_mid), (ex - r_mid * 0.78, ey)]
    in_d = [(ex, ey - r_in), (ex + r_in * 0.78, ey), (ex, ey + r_in), (ex - r_in * 0.78, ey)]

    draw.polygon(outer_d, fill=NORD8)
    draw.polygon(mid_d, fill=NORD7)
    draw.polygon(in_d, fill=NORD6)

    return img


def write_icns(master: Image.Image, out_path: str) -> None:
    """Write standard PNG-compressed macOS .icns archive."""
    chunks = []
    entries = [
        (b"icp4", 16),
        (b"icp5", 32),
        (b"icp6", 64),
        (b"ic07", 128),
        (b"ic08", 256),
        (b"ic09", 512),
        (b"ic10", 1024),
    ]
    for tag, sz in entries:
        resized = master.resize((sz, sz), Image.Resampling.LANCZOS)
        buf = io.BytesIO()
        resized.save(buf, format="PNG")
        data = buf.getvalue()
        chunks.append(tag + struct.pack(">I", len(data) + 8) + data)
    body = b"".join(chunks)
    with open(out_path, "wb") as f:
        f.write(b"icns" + struct.pack(">I", len(body) + 8) + body)


def main() -> None:
    master_alpha = render_master_icon(1024, opaque=False)
    master_opaque = render_master_icon(1024, opaque=True).convert("RGB")

    # 1. Windows .ico
    ico_path = os.path.join(ROOT, "gframe", "ygopro.ico")
    ico_sizes = [(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]
    master_alpha.save(ico_path, format="ICO", sizes=ico_sizes)
    print(f"Wrote {ico_path}")

    # 2. macOS .icns
    icns_path = os.path.join(ROOT, "gframe", "ygopro.icns")
    write_icns(master_alpha, icns_path)
    print(f"Wrote {icns_path}")

    # 3. iOS AppIcon*.png (opaque RGB, matching exact existing dimensions)
    ios_dir = os.path.join(ROOT, "ios-assets")
    ios_specs = {
        "AppIcon20x20@2x.png": 40,
        "AppIcon20x20@2x~ipad.png": 40,
        "AppIcon20x20@3x.png": 60,
        "AppIcon20x20~ipad.png": 20,
        "AppIcon29x29@2x.png": 58,
        "AppIcon29x29@2x~ipad.png": 58,
        "AppIcon29x29@3x.png": 87,
        "AppIcon29x29~ipad.png": 29,
        "AppIcon40x40@2x.png": 80,
        "AppIcon40x40@2x~ipad.png": 80,
        "AppIcon40x40@3x.png": 120,
        "AppIcon40x40~ipad.png": 40,
        "AppIcon60x60@2x.png": 120,
        "AppIcon60x60@3x.png": 180,
        "AppIcon76x76@2x~ipad.png": 152,
        "AppIcon76x76~ipad.png": 76,
        "AppIcon83.5x83.5@2x~ipad.png": 167,
    }
    for fname, sz in ios_specs.items():
        p = os.path.join(ios_dir, fname)
        master_opaque.resize((sz, sz), Image.Resampling.LANCZOS).save(p, format="PNG")
    print(f"Wrote {len(ios_specs)} iOS AppIcon PNGs")


if __name__ == "__main__":
    main()
