#!/usr/bin/env python3
"""Generate high-readability Nordic Polar Night & Frost 9-slice skin, backgrounds, and skin.xml for EDOProMod."""

import math
import os
import shutil
import numpy as np
from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SKIN_DIR = os.path.join(ROOT, "skin", "Nordic")
TEX_DIR = os.path.join(SKIN_DIR, "textures")

# High-Contrast Nordic Dark Palette (WCAG AAA text legibility on deep Polar Night surfaces)
NORD_DEEP = (24, 28, 37, 255)      # #181C25 Sunken inputs, window titlebars, card frame
NORD_PANEL = (35, 41, 53, 255)     # #232935 Window body, Card Info panel, tooltips
NORD_BTN = (47, 55, 71, 255)       # #2F3747 Interactive buttons (distinct lift above panel)
NORD_HOVER = (60, 71, 91, 255)     # #3C475B Hover / pressed / active tab
NORD_BORDER = (78, 90, 114, 255)   # #4E5A72 Clean 1px dividers & borders
NORD_DISABLED = (30, 35, 46, 255)  # #1E232E Disabled widget fill
NORD4 = (216, 222, 233, 255)       # #D8DEE9 Secondary bright text
NORD6 = (242, 245, 250, 255)       # #F2F5FA Primary text (>13:1 contrast on NORD_PANEL)
NORD8 = (136, 192, 208, 255)       # #88C0D0 Focus / selection ring
NORD9 = (129, 161, 193, 255)       # #81A1C1 Frost Blue
NORD10 = (94, 129, 172, 255)       # #5E81AC Deep Frost
NORD11 = (191, 97, 106, 255)       # #BF616A Aurora Red (Forbidden)
NORD13 = (235, 203, 139, 255)      # #EBCB8B Aurora Yellow (Limited)
NORD14 = (163, 190, 140, 255)      # #A3BE8C Aurora Green (Semi-Limited)
NORD15 = (180, 142, 173, 255)      # #B48EAD Aurora Purple (Legend)


def make_rounded_9slice(
    w: int,
    h: int,
    radius: int,
    fill: tuple,
    border: tuple | None = None,
    border_width: int = 1,
    top_only: bool = False,
    top_accent: tuple | None = None,
) -> Image.Image:
    """Create a crisp supersampled (2x) 9-slice rounded-rect PNG."""
    ss = 2
    img = Image.new("RGBA", (w * ss, h * ss), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    r = radius * ss
    bw = border_width * ss

    if top_only:
        draw.rounded_rectangle([0, 0, w * ss - 1, h * ss + r], radius=r, fill=fill, outline=border, width=bw if border else 0)
        if top_accent:
            draw.rounded_rectangle([bw, bw, w * ss - 1 - bw, bw + 2 * ss], radius=ss, fill=top_accent)
    else:
        draw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, fill=fill, outline=border, width=bw if border else 0)

    return img.resize((w, h), Image.Resampling.LANCZOS)


def make_window_bg(w: int = 64, h: int = 64, title_h: int = 24, radius: int = 8) -> Image.Image:
    """Create rounded window background with deep Polar Night header bar + panel body + crisp border."""
    ss = 2
    img = Image.new("RGBA", (w * ss, h * ss), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    r = radius * ss
    draw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, fill=NORD_PANEL)

    header = Image.new("RGBA", (w * ss, h * ss), (0, 0, 0, 0))
    hdraw = ImageDraw.Draw(header)
    hdraw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, fill=NORD_DEEP)
    hdraw.rectangle([0, title_h * ss, w * ss, h * ss], fill=(0, 0, 0, 0))
    img = Image.alpha_composite(img, header)

    draw = ImageDraw.Draw(img)
    draw.line([(ss, title_h * ss), (w * ss - ss - 1, title_h * ss)], fill=NORD_BORDER, width=ss)
    draw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, outline=NORD_BORDER, width=ss)
    return img.resize((w, h), Image.Resampling.LANCZOS)


def make_lp_frame() -> Image.Image:
    """Create sleek 200x20 Nordic dark frame for LP bars (replaces harsh red default lpf.png)."""
    ss = 2
    w, h = 200, 20
    img = Image.new("RGBA", (w * ss, h * ss), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    # Dark slate backing track so missing LP portion reads cleanly
    draw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=4 * ss, fill=(20, 24, 33, 235), outline=(88, 102, 128, 255), width=ss)
    # Subtle inner inset highlight
    draw.rounded_rectangle([ss, ss, w * ss - 1 - ss, h * ss - 1 - ss], radius=3 * ss, outline=(46, 54, 70, 200), width=ss)
    return img.resize((w, h), Image.Resampling.LANCZOS)


def make_lim_sheet() -> Image.Image:
    """Create 128x128 2x2 banlist badge sprite sheet (0=Forbidden, 1=Limited, 2=Semi, L=Legend)."""
    ss = 2
    cell = 64 * ss
    img = Image.new("RGBA", (cell * 2, cell * 2), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)

    specs = [
        (0, 0, NORD11, "0"),   # Forbidden (nord11 red)
        (1, 0, NORD13, "1"),   # Limited (nord13 yellow)
        (0, 1, NORD14, "2"),   # Semi-limited (nord14 green)
        (1, 1, NORD15, "L"),   # Legend (nord15 purple)
    ]

    try:
        font = ImageFont.truetype("arialbd.ttf", int(cell * 0.56))
    except Exception:
        font = ImageFont.load_default()

    for col, row, bg_color, label in specs:
        ox = col * cell
        oy = row * cell
        pad = int(cell * 0.08)
        draw.ellipse([ox + pad + 2, oy + pad + 4, ox + cell - pad + 2, oy + cell - pad + 4], fill=(0, 0, 0, 110))
        draw.ellipse([ox + pad, oy + pad, ox + cell - pad, oy + cell - pad], fill=NORD_DEEP, outline=bg_color, width=int(cell * 0.11))
        in_pad = int(cell * 0.17)
        draw.ellipse([ox + in_pad, oy + in_pad, ox + cell - in_pad, oy + cell - in_pad], fill=bg_color)
        bbox = draw.textbbox((0, 0), label, font=font)
        tw = bbox[2] - bbox[0]
        th = bbox[3] - bbox[1]
        tx = ox + (cell - tw) / 2 - bbox[0]
        ty = oy + (cell - th) / 2 - bbox[1]
        draw.text((tx, ty), label, fill=NORD_DEEP, font=font)

    return img.resize((128, 128), Image.Resampling.LANCZOS)


def _dithered_rgb(arr: np.ndarray, seed: int = 0) -> Image.Image:
    """Apply 4x4 Bayer ordered dithering for band-free gradients with tiny PNG size."""
    _ = seed
    bayer4 = (np.array([
        [ 0,  8,  2, 10],
        [12,  4, 14,  6],
        [ 3, 11,  1,  9],
        [15,  7, 13,  5],
    ], dtype=np.float32) / 16.0) - 0.5
    h, w = arr.shape[:2]
    tiled = np.tile(bayer4, ((h + 3) // 4, (w + 3) // 4))[:h, :w]
    out = np.clip(arr + tiled[:, :, None] * 0.9, 0.0, 255.0).astype(np.uint8)
    return Image.fromarray(out, mode="RGB")


def _draw_subtle_hex_grid(base: Image.Image, radius: float, line_rgba: tuple, center_x: float, center_y: float, fade_radius: float) -> Image.Image:
    """Overlay a crisp, ultra-subtle low-glare geometric hex lattice fading cleanly toward the edges."""
    w, h = base.size
    overlay = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(overlay)

    dx = radius * 1.5
    dy = radius * math.sqrt(3.0)
    cols = int(w / dx) + 3
    rows = int(h / dy) + 3

    for col in range(-1, cols):
        cx = col * dx
        y_off = (dy * 0.5) if (col & 1) else 0.0
        for row in range(-1, rows):
            cy = row * dy + y_off
            dist = math.hypot((cx - center_x) / w, (cy - center_y) / h)
            falloff = max(0.0, 1.0 - dist / fade_radius)
            alpha = int(line_rgba[3] * (0.28 + 0.72 * falloff * falloff))
            if alpha <= 1:
                continue
            pts = [
                (cx + radius * math.cos(math.radians(60 * k)), cy + radius * math.sin(math.radians(60 * k)))
                for k in range(6)
            ]
            draw.polygon(pts, outline=(line_rgba[0], line_rgba[1], line_rgba[2], alpha))

    return Image.alpha_composite(base.convert("RGBA"), overlay).convert("RGB")


def make_bg_duel(w: int = 1920, h: int = 1080) -> Image.Image:
    """Calm, anti-glare Nordic midnight-slate duel background for effortless field/text readability."""
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx = (xx / w - 0.62) / 0.55   # Slightly right-of-center where the 3D duel board sits
    ny = (yy / h - 0.50) / 0.60
    r2 = nx * nx + ny * ny

    # Deep Polar Night base (#10141C edges -> #1D2535 soft center behind duel board)
    glow = np.exp(-r2 * 1.35)
    vignette = np.clip(1.0 - 0.35 * ((xx / w - 0.5) ** 2 + (yy / h - 0.5) ** 2), 0.65, 1.0)

    r = (17.0 + 14.0 * glow) * vignette
    g = (22.0 + 19.0 * glow) * vignette
    b = (31.0 + 27.0 * glow) * vignette

    # Very soft Frost atmospheric accent near upper-right horizon
    gx = (xx / w - 0.66) / 0.42
    gy = (yy / h - 0.28) / 0.38
    frost = np.exp(-(gx * gx + gy * gy) * 1.6)
    r += 4.0 * frost
    g += 9.0 * frost
    b += 13.0 * frost

    arr = np.stack([r, g, b], axis=-1)
    img = _dithered_rgb(arr, seed=101)
    img = _draw_subtle_hex_grid(img, radius=56.0, line_rgba=(136, 192, 208, 17), center_x=w * 0.62, center_y=h * 0.50, fade_radius=0.68)
    return img


def make_bg_menu(w: int = 1920, h: int = 1080) -> Image.Image:
    """Clean Nordic Polar Night background for Main Menu & Room Browser (no distracting bright logos)."""
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    u = xx / w
    v = yy / h

    # Smooth diagonal Polar Night gradient (#11151E -> #1C2332 -> #141924)
    diag = 0.55 * u + 0.45 * (1.0 - v)
    cx = (u - 0.50) / 0.50
    cy = (v - 0.42) / 0.52
    halo = np.exp(-(cx * cx + cy * cy) * 1.45)

    r = 16.0 + 9.0 * diag + 11.0 * halo
    g = 21.0 + 13.0 * diag + 17.0 * halo
    b = 30.0 + 19.0 * diag + 24.0 * halo

    arr = np.stack([r, g, b], axis=-1)
    img = _dithered_rgb(arr, seed=202)
    img = _draw_subtle_hex_grid(img, radius=68.0, line_rgba=(136, 192, 208, 15), center_x=w * 0.50, center_y=h * 0.45, fade_radius=0.72)

    # Subtle framing horizon hairlines (clean architectural touch, zero glare)
    overlay = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(overlay)
    draw.line([(0, int(h * 0.16)), (w, int(h * 0.16))], fill=(136, 192, 208, 10), width=1)
    draw.line([(0, int(h * 0.84)), (w, int(h * 0.84))], fill=(136, 192, 208, 10), width=1)
    return Image.alpha_composite(img.convert("RGBA"), overlay).convert("RGB")


def make_bg_deck(w: int = 1920, h: int = 1080) -> Image.Image:
    """Ultra-clean dark neutral slate background for Deck Editor so card art & search results pop."""
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    u = xx / w
    v = yy / h

    cx = (u - 0.55) / 0.65
    cy = (v - 0.50) / 0.65
    glow = np.exp(-(cx * cx + cy * cy) * 1.1)

    r = 18.0 + 10.0 * glow
    g = 22.0 + 13.0 * glow
    b = 30.0 + 17.0 * glow

    arr = np.stack([r, g, b], axis=-1)
    img = _dithered_rgb(arr, seed=303)

    # Very subtle dark engineering grid (zero visual clutter)
    overlay = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    draw = ImageDraw.Draw(overlay)
    step = 48
    for x in range(0, w, step):
        draw.line([(x, 0), (x, h)], fill=(136, 192, 208, 7), width=1)
    for y in range(0, h, step):
        draw.line([(0, y), (w, y)], fill=(136, 192, 208, 7), width=1)
    return Image.alpha_composite(img.convert("RGBA"), overlay).convert("RGB")


SKIN_XML = """<?xml version="1.0"?>
<Skin>
	<Properties>
		<Name data="Nordic" />
		<Author data="EDOProMod (Nordic Palette)" />
		<Version data="1.1" />
		<Date data="2026-12-20" />
		<Desc data="High-readability Nordic Polar Night &amp; Frost flat rounded-rect theme for EDOProMod." />
		<Fallback skin="EGST_WINDOWS_CLASSIC" />
		<DirectTextureColor data="true" />
	</Properties>

	<Global guialpha="255">
		<!-- Canvas / Inputs / Titlebars: #181C25 -->
		<EGDC_APP_WORKSPACE a="255" r="24" g="28" b="37" />
		<EGDC_EDITABLE a="255" r="24" g="28" b="37" />
		<EGDC_3D_DARK_SHADOW a="255" r="24" g="28" b="37" />

		<!-- Panels / Tooltips / Window Body: #232935 -->
		<EGDC_WINDOW a="255" r="35" g="41" b="53" />
		<EGDC_3D_FACE a="255" r="35" g="41" b="53" />
		<EGDC_TOOLTIP_BACKGROUND a="248" r="35" g="41" b="53" />

		<!-- Hover / Active Tab surface: #3C475B -->
		<EGDC_3D_LIGHT a="255" r="60" g="71" b="91" />
		<EGDC_3D_HIGH_LIGHT a="255" r="60" g="71" b="91" />

		<!-- Borders / Dividers / Scrollbar: #4E5A72 -->
		<EGDC_3D_SHADOW a="255" r="78" g="90" b="114" />
		<EGDC_INACTIVE_BORDER a="255" r="78" g="90" b="114" />
		<EGDC_SCROLLBAR a="255" r="78" g="90" b="114" />

		<!-- Primary Text: #F2F5FA (WCAG AAA contrast on #232935) -->
		<EGDC_BUTTON_TEXT a="255" r="242" g="245" b="250" />
		<EGDC_ACTIVE_CAPTION a="255" r="242" g="245" b="250" />
		<EGDC_TOOLTIP a="255" r="242" g="245" b="250" />
		<EGDC_WINDOW_SYMBOL a="255" r="242" g="245" b="250" />
		<EGDC_ICON a="255" r="224" g="230" b="240" />

		<!-- Muted / Disabled Text: #9EAABE -->
		<EGDC_GRAY_TEXT a="255" r="158" g="170" b="190" />
		<EGDC_INACTIVE_CAPTION a="255" r="158" g="170" b="190" />
		<EGDC_GRAY_WINDOW_SYMBOL a="255" r="158" g="170" b="190" />
		<EGDC_GRAY_EDITABLE a="255" r="158" g="170" b="190" />

		<!-- Focus / Selection: #88C0D0 (nord8), Selected Text #181C25 -->
		<EGDC_HIGH_LIGHT a="255" r="136" g="192" b="208" />
		<EGDC_HIGH_LIGHT_TEXT a="255" r="24" g="28" b="37" />
		<EGDC_ACTIVE_BORDER a="255" r="136" g="192" b="208" />
		<EGDC_FOCUSED_EDITABLE a="255" r="136" g="192" b="208" />
		<EGDC_ICON_HIGH_LIGHT a="255" r="136" g="192" b="208" />

		<Caption tbardistancex="8" tbardistancey="5" />
		<WindowButton width="22" />
		<CheckBoxColor a="255" r="136" g="192" b="208" />
	</Global>

	<Custom>
		<!-- Card Info Panel (High-contrast accents over #232935) -->
		<CARDINFO_IMAGE_BACKGROUND a="255" r="24" g="28" b="37" />
		<CARDINFO_TYPES_COLOR a="255" r="148" g="216" b="238" />
		<CARDINFO_STATS_COLOR a="255" r="189" g="230" b="163" />
		<CARDINFO_ARCHETYPE_TEXT_COLOR a="255" r="247" g="218" b="148" />
		<CARDINFO_PASSCODE_SCOPE_TEXT_COLOR a="255" r="176" g="196" b="222" />

		<!-- Deck Builder Panels (deep opaque slate for card art clarity) -->
		<DECK_WINDOW_MAIN_INFO_TOP_LEFT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_MAIN_INFO_TOP_RIGHT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_MAIN_INFO_BOTTOM_LEFT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_MAIN_INFO_BOTTOM_RIGHT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_MAIN_INFO_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_MAIN_TOP_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_MAIN_TOP_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_MAIN_BOTTOM_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_MAIN_BOTTOM_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_MAIN_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_EXTRA_INFO_TOP_LEFT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_EXTRA_INFO_TOP_RIGHT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_EXTRA_INFO_BOTTOM_LEFT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_EXTRA_INFO_BOTTOM_RIGHT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_EXTRA_INFO_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_EXTRA_TOP_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_EXTRA_TOP_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_EXTRA_BOTTOM_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_EXTRA_BOTTOM_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_EXTRA_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_SIDE_INFO_TOP_LEFT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_SIDE_INFO_TOP_RIGHT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_SIDE_INFO_BOTTOM_LEFT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_SIDE_INFO_BOTTOM_RIGHT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_SIDE_INFO_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_SIDE_TOP_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SIDE_TOP_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SIDE_BOTTOM_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SIDE_BOTTOM_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SIDE_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_SEARCH_RESULT_INFO_TOP_LEFT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_TOP_RIGHT a="245" r="37" g="44" b="58" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_BOTTOM_LEFT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_BOTTOM_RIGHT a="245" r="27" g="32" b="43" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_SEARCH_RESULT_TOP_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SEARCH_RESULT_TOP_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SEARCH_RESULT_BOTTOM_LEFT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SEARCH_RESULT_BOTTOM_RIGHT a="238" r="24" g="29" b="39" />
		<DECK_WINDOW_SEARCH_RESULT_OUTLINE a="255" r="78" g="90" b="114" />

		<DECK_WINDOW_HOVERED_CARD_RESULT a="235" r="54" g="64" b="82" />
		<DECK_WINDOW_HOVERED_CARD_OUTLINE a="255" r="136" g="192" b="208" />

		<!-- LP & Time Bars (Rich deeper fills so pure white LP numbers read effortlessly) -->
		<LPBAR_1_TOP_LEFT a="255" r="64" g="132" b="168" />
		<LPBAR_1_TOP_RIGHT a="255" r="46" g="102" b="138" />
		<LPBAR_1_BOTTOM_LEFT a="255" r="50" g="108" b="144" />
		<LPBAR_1_BOTTOM_RIGHT a="255" r="38" g="84" b="118" />

		<LPBAR_2_TOP_LEFT a="255" r="172" g="72" b="86" />
		<LPBAR_2_TOP_RIGHT a="255" r="142" g="56" b="70" />
		<LPBAR_2_BOTTOM_LEFT a="255" r="150" g="60" b="74" />
		<LPBAR_2_BOTTOM_RIGHT a="255" r="122" g="46" b="58" />

		<TIMEBAR_1_TOP_LEFT a="230" r="110" g="162" b="186" />
		<TIMEBAR_1_TOP_RIGHT a="230" r="88" g="136" b="164" />
		<TIMEBAR_1_BOTTOM_LEFT a="230" r="92" g="140" b="166" />
		<TIMEBAR_1_BOTTOM_RIGHT a="230" r="74" g="118" b="146" />
		<TIMEBAR_1_OUTLINE a="255" r="136" g="192" b="208" />

		<TIMEBAR_2_TOP_LEFT a="230" r="186" g="106" b="116" />
		<TIMEBAR_2_TOP_RIGHT a="230" r="158" g="84" b="94" />
		<TIMEBAR_2_BOTTOM_LEFT a="230" r="164" g="90" b="100" />
		<TIMEBAR_2_BOTTOM_RIGHT a="230" r="138" g="70" b="80" />
		<TIMEBAR_2_OUTLINE a="255" r="208" g="135" b="112" />

		<!-- Duel Field Tooltips, Counters & Highlights -->
		<DUELFIELD_TOOLTIP_TEXT_COLOR a="255" r="242" g="245" b="250" />
		<DUELFIELD_TOOLTIP_TEXT_BACKGROUND_COLOR a="242" r="35" g="41" b="53" />
		<DUELFIELD_ANNOUNCE_TEXT_BACKGROUND_COLOR a="240" r="24" g="28" b="37" />
		<DUELFIELD_ANNOUNCE_TEXT_COLOR a="255" r="242" g="245" b="250" />
		<DUELFIELD_HIGHLIGHTING_CARD_OUTLINE a="255" r="136" g="192" b="208" />
		<DUELFIELD_SELECTABLE_CARD_OUTLINE a="255" r="247" g="218" b="148" />
		<DUELFIELD_SELECTABLE_FIELD_OUTLINE a="255" r="148" g="216" b="238" />
		<DUELFIELD_TURNPLAYER_COLOR a="215" r="22" g="27" b="36" />
		<DUELFIELD_TURNPLAYER_OUTLINE_COLOR a="255" r="136" g="192" b="208" />
		<DUELFIELD_TURN_COUNT a="255" r="242" g="245" b="250" />
		<DUELFIELD_STACK a="255" r="247" g="218" b="148" />
		<DUELFIELD_CARD_SELF_WINDOW_BACKGROUND a="255" r="64" g="102" b="138" />
		<DUELFIELD_CARD_OPPONENT_WINDOW_BACKGROUND a="255" r="158" g="68" b="80" />
		<DUELFIELD_CARD_SELECT_WINDOW_SET_TEXT a="255" r="148" g="216" b="238" />
		<DUELFIELD_CARD_SELECT_WINDOW_OVERLAY_TEXT a="255" r="247" g="218" b="148" />
		<DUELFIELD_UNCHANGED_CARD_ATK a="255" r="242" g="245" b="250" />
		<DUELFIELD_HIGHER_CARD_ATK a="255" r="172" g="230" b="148" />
		<DUELFIELD_LOWER_CARD_ATK a="255" r="245" g="142" b="152" />
		<DUELFIELD_UNCHANGED_CARD_DEF a="255" r="242" g="245" b="250" />
		<DUELFIELD_HIGHER_CARD_DEF a="255" r="172" g="230" b="148" />
		<DUELFIELD_LOWER_CARD_DEF a="255" r="245" g="142" b="152" />
		<DUELFIELD_CARD_LEVEL a="255" r="247" g="218" b="148" />
		<DUELFIELD_CARD_TUNER_LEVEL a="255" r="148" g="216" b="238" />
		<DUELFIELD_CARD_RANK a="255" r="226" g="180" b="234" />
		<DUELFIELD_CARD_LINK a="255" r="148" g="216" b="238" />
		<DUELFIELD_CARD_PSCALE a="255" r="242" g="245" b="250" />
		<DUELFIELD_LP_1 a="255" r="255" g="255" b="255" />
		<DUELFIELD_LP_2 a="255" r="255" g="255" b="255" />
		<FPS_TEXT_COLOR a="255" r="216" g="222" b="233" />

		<!-- Room List Semantic Badges -->
		<ROOMLIST_CUSTOM_ROOM a="120" r="191" g="97" b="106" />
		<ROOMLIST_NORMAL_ROOM a="0" r="35" g="41" b="53" />
		<ROOMLIST_STARTED_ROOM a="120" r="78" g="90" b="114" />
		<ROOMLIST_TEXTS_COLOR a="255" r="242" g="245" b="250" />

		<!-- Progress Bars -->
		<PROGRESSBAR_EMPTY_COLOR a="255" r="24" g="28" b="37" />
		<PROGRESSBAR_FILL_COLOR a="255" r="136" g="192" b="208" />
	</Custom>

	<Button texture="button.png">
		<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
		<DstBorder tlx="6" tly="6" brx="6" bry="6" />
		<Color a="255" r="255" g="255" b="255" />
		<Focused texture="ButtonFocused.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="6" tly="6" brx="6" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</Focused>
		<Pressed texture="ButtonPressed.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="6" tly="6" brx="6" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</Pressed>
		<ButtonDisabled texture="ButtonDisabled.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="6" tly="6" brx="6" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</ButtonDisabled>
	</Button>

	<MenuBar texture="MenuBar.png">
		<SrcBorder tlx="4" tly="4" brx="4" bry="4" />
		<DstBorder tlx="4" tly="4" brx="4" bry="4" />
		<Color a="255" r="255" g="255" b="255" />
		<MenuPane texture="MenuPane.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="8" tly="8" brx="8" bry="8" />
			<Color a="255" r="255" g="255" b="255" />
		</MenuPane>
		<MenuPressed texture="MenuPressed.png">
			<SrcBorder tlx="6" tly="6" brx="6" bry="6" />
			<DstBorder tlx="6" tly="6" brx="6" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</MenuPressed>
	</MenuBar>

	<CheckBox texture="CheckBox.png">
		<SrcBorder tlx="5" tly="5" brx="5" bry="5" />
		<DstBorder tlx="5" tly="5" brx="5" bry="5" />
		<Color a="255" r="255" g="255" b="255" />
		<CheckBoxDisabled texture="CheckBoxDisabled.png">
			<SrcBorder tlx="5" tly="5" brx="5" bry="5" />
			<DstBorder tlx="5" tly="5" brx="5" bry="5" />
			<Color a="255" r="255" g="255" b="255" />
		</CheckBoxDisabled>
	</CheckBox>

	<ComboBox texture="sunkenpane.png">
		<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
		<DstBorder tlx="6" tly="6" brx="6" bry="6" />
		<Color a="255" r="255" g="255" b="255" />
		<ComboBoxDisabled texture="ButtonDisabled.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="6" tly="6" brx="6" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</ComboBoxDisabled>
	</ComboBox>

	<SunkenPane texture="sunkenpane.png">
		<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
		<DstBorder tlx="6" tly="6" brx="6" bry="6" />
		<Color a="255" r="255" g="255" b="255" />
		<Focused texture="SunkenPaneFocused.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="6" tly="6" brx="6" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</Focused>
	</SunkenPane>

	<TabControl texture="TabControl.png">
		<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
		<DstBorder tlx="6" tly="6" brx="6" bry="6" />
		<Color a="255" r="255" g="255" b="255" />
		<TabButton texture="TabButton.png">
			<SrcBorder tlx="7" tly="7" brx="2" bry="7" />
			<DstBorder tlx="6" tly="6" brx="2" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</TabButton>
		<TabButtonPressed texture="TabButtonPressed.png">
			<SrcBorder tlx="7" tly="7" brx="2" bry="7" />
			<DstBorder tlx="6" tly="6" brx="2" bry="6" />
			<Color a="255" r="255" g="255" b="255" />
		</TabButtonPressed>
	</TabControl>

	<Window texture="windowbg.png">
		<Color a="255" r="255" g="255" b="255" />
		<SrcBorder tlx="24" tly="10" brx="10" bry="10" />
		<DstBorder tlx="24" tly="10" brx="10" bry="10" />
	</Window>

	<ProgressBar texture="gauge1.png">
		<SrcBorder tlx="7" tly="7" brx="7" bry="7" />
		<DstBorder tlx="7" tly="7" brx="7" bry="7" />
		<Color a="255" r="255" g="255" b="255" />
		<Filled texture="gauge2.png">
			<SrcBorder tlx="7" tly="7" brx="7" bry="7" />
			<DstBorder tlx="7" tly="7" brx="7" bry="7" />
			<Color a="255" r="255" g="255" b="255" />
		</Filled>
	</ProgressBar>
</Skin>
"""


def main() -> None:
    os.makedirs(TEX_DIR, exist_ok=True)

    # 9-slice rounded-rect widgets (6-8px radius, crisp 1px border, nord8 focus ring)
    make_rounded_9slice(48, 32, 6, NORD_BTN, NORD_BORDER, 1).save(os.path.join(SKIN_DIR, "button.png"))
    make_rounded_9slice(48, 32, 6, NORD_HOVER, NORD8, 1).save(os.path.join(SKIN_DIR, "ButtonFocused.png"))
    make_rounded_9slice(48, 32, 6, NORD_HOVER, NORD8, 1).save(os.path.join(SKIN_DIR, "ButtonPressed.png"))
    make_rounded_9slice(48, 32, 6, NORD_DISABLED, NORD_PANEL, 1).save(os.path.join(SKIN_DIR, "ButtonDisabled.png"))

    make_rounded_9slice(48, 32, 6, NORD_DEEP, NORD_BORDER, 1).save(os.path.join(SKIN_DIR, "sunkenpane.png"))
    make_rounded_9slice(48, 32, 6, NORD_DEEP, NORD8, 1).save(os.path.join(SKIN_DIR, "SunkenPaneFocused.png"))

    make_rounded_9slice(48, 32, 6, NORD_PANEL, NORD_BORDER, 1).save(os.path.join(SKIN_DIR, "TabControl.png"))
    make_rounded_9slice(48, 28, 6, NORD_DEEP, NORD_BORDER, 1, top_only=True).save(os.path.join(SKIN_DIR, "TabButton.png"))
    make_rounded_9slice(48, 28, 6, NORD_HOVER, NORD_BORDER, 1, top_only=True, top_accent=NORD8).save(os.path.join(SKIN_DIR, "TabButtonPressed.png"))

    make_rounded_9slice(32, 24, 0, NORD_DEEP, NORD_BORDER, 1).save(os.path.join(SKIN_DIR, "MenuBar.png"))
    make_rounded_9slice(48, 32, 6, NORD_PANEL, NORD_BORDER, 1).save(os.path.join(SKIN_DIR, "MenuPane.png"))
    make_rounded_9slice(48, 24, 4, NORD_HOVER, NORD8, 1).save(os.path.join(SKIN_DIR, "MenuPressed.png"))

    make_rounded_9slice(24, 24, 4, NORD_DEEP, NORD_BORDER, 1).save(os.path.join(SKIN_DIR, "CheckBox.png"))
    make_rounded_9slice(24, 24, 4, NORD_DISABLED, NORD_PANEL, 1).save(os.path.join(SKIN_DIR, "CheckBoxDisabled.png"))

    make_rounded_9slice(48, 20, 6, NORD_DEEP, NORD_BORDER, 1).save(os.path.join(SKIN_DIR, "gauge1.png"))
    make_rounded_9slice(48, 20, 6, NORD8, None, 0).save(os.path.join(SKIN_DIR, "gauge2.png"))

    make_window_bg(64, 64, 24, 8).save(os.path.join(SKIN_DIR, "windowbg.png"))

    # Custom Nordic textures (loaded automatically by ImageManager::ChangeTextures)
    make_lim_sheet().save(os.path.join(TEX_DIR, "lim.png"))
    make_lp_frame().save(os.path.join(TEX_DIR, "lpf.png"))
    make_bg_duel().save(os.path.join(TEX_DIR, "bg.png"), optimize=True)
    make_bg_menu().save(os.path.join(TEX_DIR, "bg_menu.png"), optimize=True)
    make_bg_deck().save(os.path.join(TEX_DIR, "bg_deck.png"), optimize=True)

    with open(os.path.join(SKIN_DIR, "skin.xml"), "w", encoding="utf-8") as f:
        f.write(SKIN_XML.lstrip())

    # Mirror into runtime/skin/Nordic and build/gframe/skin/Nordic if present
    for dst_root in (os.path.join(ROOT, "runtime", "skin"), os.path.join(ROOT, "build", "gframe", "skin")):
        if os.path.isdir(dst_root):
            dst_skin = os.path.join(dst_root, "Nordic")
            if os.path.exists(dst_skin):
                shutil.rmtree(dst_skin)
            shutil.copytree(SKIN_DIR, dst_skin)
            print(f"Mirrored Nordic skin to {dst_skin}")

    print(f"Generated Nordic skin & backgrounds in {SKIN_DIR}")


if __name__ == "__main__":
    main()
