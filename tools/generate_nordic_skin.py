#!/usr/bin/env python3
"""Generate EliverLara/Nordic-inspired 9-slice rounded-rect skin assets and skin.xml for EDOProMod."""

import os
import shutil
from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SKIN_DIR = os.path.join(ROOT, "skin", "Nordic")
TEX_DIR = os.path.join(SKIN_DIR, "textures")

# Nord Color Palette
NORD0 = (46, 52, 64, 255)      # #2E3440 Canvas / Inputs
NORD1 = (59, 66, 82, 255)      # #3B4252 Panels / Tooltips
NORD2 = (67, 76, 94, 255)      # #434C5E Hover / Active Tab
NORD3 = (76, 86, 106, 255)     # #4C566A Borders / Dividers / Scrollbar
NORD4 = (216, 222, 233, 255)   # #D8DEE9 Card Text
NORD6 = (236, 239, 244, 255)   # #ECEFF4 Primary Text
NORD8 = (136, 192, 208, 255)   # #88C0D0 Focus / Selection
NORD9 = (129, 161, 193, 255)   # #81A1C1 Frost Blue
NORD10 = (94, 129, 172, 255)   # #5E81AC Deep Frost
NORD11 = (191, 97, 106, 255)   # #BF616A Aurora Red (Forbidden)
NORD13 = (235, 203, 139, 255)  # #EBCB8B Aurora Yellow (Limited)
NORD14 = (163, 190, 140, 255)  # #A3BE8C Aurora Green (Semi-Limited)
NORD15 = (180, 142, 173, 255)  # #B48EAD Aurora Purple (Legend)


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
        # Rounded top corners, flat bottom
        draw.rounded_rectangle([0, 0, w * ss - 1, h * ss + r], radius=r, fill=fill, outline=border, width=bw if border else 0)
        if top_accent:
            draw.rounded_rectangle([bw, bw, w * ss - 1 - bw, bw + 2 * ss], radius=ss, fill=top_accent)
    else:
        draw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, fill=fill, outline=border, width=bw if border else 0)

    return img.resize((w, h), Image.Resampling.LANCZOS)


def make_window_bg(w: int = 64, h: int = 64, title_h: int = 24, radius: int = 8) -> Image.Image:
    """Create rounded window background with Polar Night header bar + nord1 body + 1px nord3 border."""
    ss = 2
    img = Image.new("RGBA", (w * ss, h * ss), (0, 0, 0, 0))
    draw = ImageDraw.Draw(img)
    r = radius * ss
    # Main rounded panel
    draw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, fill=NORD1)
    # Title bar header strip clipped to top rounded rect
    header = Image.new("RGBA", (w * ss, h * ss), (0, 0, 0, 0))
    hdraw = ImageDraw.Draw(header)
    hdraw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, fill=NORD0)
    # Mask out below title_h
    hdraw.rectangle([0, title_h * ss, w * ss, h * ss], fill=(0, 0, 0, 0))
    img = Image.alpha_composite(img, header)
    draw = ImageDraw.Draw(img)
    # Divider line under title bar
    draw.line([(ss, title_h * ss), (w * ss - ss - 1, title_h * ss)], fill=NORD3, width=ss)
    # Outer 1px nord3 border
    draw.rounded_rectangle([0, 0, w * ss - 1, h * ss - 1], radius=r, outline=NORD3, width=ss)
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
        # Drop shadow ring
        draw.ellipse([ox + pad + 2, oy + pad + 4, ox + cell - pad + 2, oy + cell - pad + 4], fill=(0, 0, 0, 110))
        # Dark polar night outer ring
        draw.ellipse([ox + pad, oy + pad, ox + cell - pad, oy + cell - pad], fill=NORD0, outline=bg_color, width=int(cell * 0.11))
        # Inner solid badge
        in_pad = int(cell * 0.17)
        draw.ellipse([ox + in_pad, oy + in_pad, ox + cell - in_pad, oy + cell - in_pad], fill=bg_color)
        # Label centered in dark nord0 for high contrast on Nord Aurora colors
        bbox = draw.textbbox((0, 0), label, font=font)
        tw = bbox[2] - bbox[0]
        th = bbox[3] - bbox[1]
        tx = ox + (cell - tw) / 2 - bbox[0]
        ty = oy + (cell - th) / 2 - bbox[1]
        draw.text((tx, ty), label, fill=NORD0, font=font)

    return img.resize((128, 128), Image.Resampling.LANCZOS)


SKIN_XML = """<?xml version="1.0"?>
<Skin>
	<Properties>
		<Name data="Nordic" />
		<Author data="EDOProMod (Nordic Palette)" />
		<Version data="1.0" />
		<Date data="2026-12-20" />
		<Desc data="Nordic Polar Night &amp; Frost flat rounded-rect theme for EDOProMod." />
		<Fallback skin="EGST_WINDOWS_CLASSIC" />
		<DirectTextureColor data="true" />
	</Properties>

	<Global guialpha="255">
		<!-- Canvas / Inputs: #2E3440 (nord0) -->
		<EGDC_APP_WORKSPACE a="255" r="46" g="52" b="64" />
		<EGDC_EDITABLE a="255" r="46" g="52" b="64" />
		<EGDC_3D_DARK_SHADOW a="255" r="46" g="52" b="64" />

		<!-- Panels / Tooltips: #3B4252 (nord1) -->
		<EGDC_WINDOW a="255" r="59" g="66" b="82" />
		<EGDC_3D_FACE a="255" r="59" g="66" b="82" />
		<EGDC_TOOLTIP_BACKGROUND a="245" r="59" g="66" b="82" />

		<!-- Hover / Active Tab surface: #434C5E (nord2) -->
		<EGDC_3D_LIGHT a="255" r="67" g="76" b="94" />
		<EGDC_3D_HIGH_LIGHT a="255" r="67" g="76" b="94" />

		<!-- Borders / Dividers / Scrollbar: #4C566A (nord3) -->
		<EGDC_3D_SHADOW a="255" r="76" g="86" b="106" />
		<EGDC_INACTIVE_BORDER a="255" r="76" g="86" b="106" />
		<EGDC_SCROLLBAR a="255" r="76" g="86" b="106" />

		<!-- Primary Text: #ECEFF4 (nord6) / #D8DEE9 (nord4) -->
		<EGDC_BUTTON_TEXT a="255" r="236" g="239" b="244" />
		<EGDC_ACTIVE_CAPTION a="255" r="236" g="239" b="244" />
		<EGDC_TOOLTIP a="255" r="236" g="239" b="244" />
		<EGDC_WINDOW_SYMBOL a="255" r="236" g="239" b="244" />
		<EGDC_ICON a="255" r="216" g="222" b="233" />

		<!-- Muted Text: #8E95A4 -->
		<EGDC_GRAY_TEXT a="255" r="142" g="149" b="164" />
		<EGDC_INACTIVE_CAPTION a="255" r="142" g="149" b="164" />
		<EGDC_GRAY_WINDOW_SYMBOL a="255" r="142" g="149" b="164" />
		<EGDC_GRAY_EDITABLE a="255" r="142" g="149" b="164" />

		<!-- Focus / Selection: #88C0D0 (nord8), Text #2E3440 (nord0) -->
		<EGDC_HIGH_LIGHT a="255" r="136" g="192" b="208" />
		<EGDC_HIGH_LIGHT_TEXT a="255" r="46" g="52" b="64" />
		<EGDC_ACTIVE_BORDER a="255" r="136" g="192" b="208" />
		<EGDC_FOCUSED_EDITABLE a="255" r="136" g="192" b="208" />
		<EGDC_ICON_HIGH_LIGHT a="255" r="136" g="192" b="208" />

		<Caption tbardistancex="8" tbardistancey="5" />
		<WindowButton width="22" />
		<CheckBoxColor a="255" r="136" g="192" b="208" />
	</Global>

	<Custom>
		<!-- Card Info Panel -->
		<CARDINFO_IMAGE_BACKGROUND a="255" r="46" g="52" b="64" />
		<CARDINFO_TYPES_COLOR a="255" r="136" g="192" b="208" />
		<CARDINFO_STATS_COLOR a="255" r="163" g="190" b="140" />
		<CARDINFO_ARCHETYPE_TEXT_COLOR a="255" r="235" g="203" b="139" />
		<CARDINFO_PASSCODE_SCOPE_TEXT_COLOR a="255" r="143" g="188" b="187" />

		<!-- Deck Builder Panels (nord0/nord1 with nord3 borders) -->
		<DECK_WINDOW_MAIN_INFO_TOP_LEFT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_MAIN_INFO_TOP_RIGHT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_MAIN_INFO_BOTTOM_LEFT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_MAIN_INFO_BOTTOM_RIGHT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_MAIN_INFO_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_MAIN_TOP_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_MAIN_TOP_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_MAIN_BOTTOM_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_MAIN_BOTTOM_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_MAIN_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_EXTRA_INFO_TOP_LEFT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_EXTRA_INFO_TOP_RIGHT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_EXTRA_INFO_BOTTOM_LEFT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_EXTRA_INFO_BOTTOM_RIGHT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_EXTRA_INFO_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_EXTRA_TOP_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_EXTRA_TOP_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_EXTRA_BOTTOM_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_EXTRA_BOTTOM_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_EXTRA_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_SIDE_INFO_TOP_LEFT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_SIDE_INFO_TOP_RIGHT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_SIDE_INFO_BOTTOM_LEFT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_SIDE_INFO_BOTTOM_RIGHT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_SIDE_INFO_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_SIDE_TOP_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SIDE_TOP_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SIDE_BOTTOM_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SIDE_BOTTOM_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SIDE_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_SEARCH_RESULT_INFO_TOP_LEFT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_TOP_RIGHT a="235" r="59" g="66" b="82" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_BOTTOM_LEFT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_BOTTOM_RIGHT a="235" r="46" g="52" b="64" />
		<DECK_WINDOW_SEARCH_RESULT_INFO_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_SEARCH_RESULT_TOP_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SEARCH_RESULT_TOP_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SEARCH_RESULT_BOTTOM_LEFT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SEARCH_RESULT_BOTTOM_RIGHT a="225" r="46" g="52" b="64" />
		<DECK_WINDOW_SEARCH_RESULT_OUTLINE a="255" r="76" g="86" b="106" />

		<DECK_WINDOW_HOVERED_CARD_RESULT a="220" r="67" g="76" b="94" />
		<DECK_WINDOW_HOVERED_CARD_OUTLINE a="255" r="136" g="192" b="208" />

		<!-- LP Bars (Nord Frost & Aurora) -->
		<LPBAR_1_TOP_LEFT a="255" r="136" g="192" b="208" />
		<LPBAR_1_TOP_RIGHT a="255" r="94" g="129" b="172" />
		<LPBAR_1_BOTTOM_LEFT a="255" r="129" g="161" b="193" />
		<LPBAR_1_BOTTOM_RIGHT a="255" r="94" g="129" b="172" />

		<LPBAR_2_TOP_LEFT a="255" r="191" g="97" b="106" />
		<LPBAR_2_TOP_RIGHT a="255" r="208" g="135" b="112" />
		<LPBAR_2_BOTTOM_LEFT a="255" r="191" g="97" b="106" />
		<LPBAR_2_BOTTOM_RIGHT a="255" r="180" g="142" b="173" />

		<!-- Duel Field Tooltips & Highlights -->
		<DUELFIELD_TOOLTIP_TEXT_COLOR a="255" r="236" g="239" b="244" />
		<DUELFIELD_TOOLTIP_TEXT_BACKGROUND_COLOR a="235" r="59" g="66" b="82" />
		<DUELFIELD_ANNOUNCE_TEXT_BACKGROUND_COLOR a="230" r="46" g="52" b="64" />
		<DUELFIELD_ANNOUNCE_TEXT_COLOR a="255" r="236" g="239" b="244" />
		<DUELFIELD_HIGHLIGHTING_CARD_OUTLINE a="255" r="136" g="192" b="208" />
		<DUELFIELD_SELECTABLE_CARD_OUTLINE a="255" r="235" g="203" b="139" />
		<DUELFIELD_CARD_SELF_WINDOW_BACKGROUND a="255" r="94" g="129" b="172" />
		<DUELFIELD_CARD_OPPONENT_WINDOW_BACKGROUND a="255" r="191" g="97" b="106" />
		<DUELFIELD_CARD_SELECT_WINDOW_SET_TEXT a="255" r="136" g="192" b="208" />
		<DUELFIELD_CARD_SELECT_WINDOW_OVERLAY_TEXT a="255" r="235" g="203" b="139" />
		<DUELFIELD_HIGHER_CARD_ATK a="255" r="163" g="190" b="140" />
		<DUELFIELD_LOWER_CARD_ATK a="255" r="191" g="97" b="106" />
		<DUELFIELD_HIGHER_CARD_DEF a="255" r="163" g="190" b="140" />
		<DUELFIELD_LOWER_CARD_DEF a="255" r="191" g="97" b="106" />
		<DUELFIELD_LP_1 a="255" r="236" g="239" b="244" />
		<DUELFIELD_LP_2 a="255" r="236" g="239" b="244" />

		<!-- Room List Semantic Badges -->
		<ROOMLIST_CUSTOM_ROOM a="120" r="191" g="97" b="106" />
		<ROOMLIST_NORMAL_ROOM a="0" r="59" g="66" b="82" />
		<ROOMLIST_STARTED_ROOM a="120" r="76" g="86" b="106" />
		<ROOMLIST_TEXTS_COLOR a="255" r="236" g="239" b="244" />

		<!-- Progress Bars -->
		<PROGRESSBAR_EMPTY_COLOR a="255" r="46" g="52" b="64" />
		<PROGRESSBAR_FILL_COLOR a="255" r="136" g="192" b="208" />
	</Custom>

	<Button texture="button.png">
		<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
		<DstBorder tlx="8" tly="8" brx="8" bry="8" />
		<Color a="255" r="255" g="255" b="255" />
		<Focused texture="ButtonFocused.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="8" tly="8" brx="8" bry="8" />
			<Color a="255" r="255" g="255" b="255" />
		</Focused>
		<Pressed texture="ButtonPressed.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="8" tly="8" brx="8" bry="8" />
			<Color a="255" r="255" g="255" b="255" />
		</Pressed>
		<ButtonDisabled texture="ButtonDisabled.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="8" tly="8" brx="8" bry="8" />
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
		<DstBorder tlx="8" tly="8" brx="8" bry="8" />
		<Color a="255" r="255" g="255" b="255" />
		<ComboBoxDisabled texture="ButtonDisabled.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="8" tly="8" brx="8" bry="8" />
			<Color a="255" r="255" g="255" b="255" />
		</ComboBoxDisabled>
	</ComboBox>

	<SunkenPane texture="sunkenpane.png">
		<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
		<DstBorder tlx="8" tly="8" brx="8" bry="8" />
		<Color a="255" r="255" g="255" b="255" />
		<Focused texture="SunkenPaneFocused.png">
			<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
			<DstBorder tlx="8" tly="8" brx="8" bry="8" />
			<Color a="255" r="255" g="255" b="255" />
		</Focused>
	</SunkenPane>

	<TabControl texture="TabControl.png">
		<SrcBorder tlx="8" tly="8" brx="8" bry="8" />
		<DstBorder tlx="8" tly="8" brx="8" bry="8" />
		<Color a="255" r="255" g="255" b="255" />
		<TabButton texture="TabButton.png">
			<SrcBorder tlx="7" tly="7" brx="7" bry="2" />
			<DstBorder tlx="7" tly="7" brx="7" bry="2" />
			<Color a="255" r="255" g="255" b="255" />
		</TabButton>
		<TabButtonPressed texture="TabButtonPressed.png">
			<SrcBorder tlx="7" tly="7" brx="7" bry="2" />
			<DstBorder tlx="7" tly="7" brx="7" bry="2" />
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

    # 9-slice rounded-rect widgets (6-8px radius, 1px nord3 border, nord8 focus ring)
    make_rounded_9slice(48, 32, 6, NORD1, NORD3, 1).save(os.path.join(SKIN_DIR, "button.png"))
    make_rounded_9slice(48, 32, 6, NORD2, NORD8, 1).save(os.path.join(SKIN_DIR, "ButtonFocused.png"))
    make_rounded_9slice(48, 32, 6, NORD2, NORD8, 1).save(os.path.join(SKIN_DIR, "ButtonPressed.png"))
    make_rounded_9slice(48, 32, 6, NORD0, NORD1, 1).save(os.path.join(SKIN_DIR, "ButtonDisabled.png"))

    make_rounded_9slice(48, 32, 6, NORD0, NORD3, 1).save(os.path.join(SKIN_DIR, "sunkenpane.png"))
    make_rounded_9slice(48, 32, 6, NORD0, NORD8, 1).save(os.path.join(SKIN_DIR, "SunkenPaneFocused.png"))

    make_rounded_9slice(48, 32, 6, NORD1, NORD3, 1).save(os.path.join(SKIN_DIR, "TabControl.png"))
    make_rounded_9slice(48, 28, 6, NORD0, NORD3, 1, top_only=True).save(os.path.join(SKIN_DIR, "TabButton.png"))
    make_rounded_9slice(48, 28, 6, NORD2, NORD3, 1, top_only=True, top_accent=NORD8).save(os.path.join(SKIN_DIR, "TabButtonPressed.png"))

    make_rounded_9slice(32, 24, 0, NORD0, NORD3, 1).save(os.path.join(SKIN_DIR, "MenuBar.png"))
    make_rounded_9slice(48, 32, 6, NORD1, NORD3, 1).save(os.path.join(SKIN_DIR, "MenuPane.png"))
    make_rounded_9slice(48, 24, 4, NORD2, NORD8, 1).save(os.path.join(SKIN_DIR, "MenuPressed.png"))

    make_rounded_9slice(24, 24, 4, NORD0, NORD3, 1).save(os.path.join(SKIN_DIR, "CheckBox.png"))
    make_rounded_9slice(24, 24, 4, NORD0, NORD1, 1).save(os.path.join(SKIN_DIR, "CheckBoxDisabled.png"))

    make_rounded_9slice(48, 20, 6, NORD0, NORD3, 1).save(os.path.join(SKIN_DIR, "gauge1.png"))
    make_rounded_9slice(48, 20, 6, NORD8, None, 0).save(os.path.join(SKIN_DIR, "gauge2.png"))

    make_window_bg(64, 64, 24, 8).save(os.path.join(SKIN_DIR, "windowbg.png"))

    # Nord Aurora banlist status badges
    make_lim_sheet().save(os.path.join(TEX_DIR, "lim.png"))

    with open(os.path.join(SKIN_DIR, "skin.xml"), "w", encoding="utf-8") as f:
        f.write(SKIN_XML.lstrip())

    # Mirror into runtime/skin/Nordic if runtime exists
    rt_skin = os.path.join(ROOT, "runtime", "skin", "Nordic")
    if os.path.isdir(os.path.join(ROOT, "runtime", "skin")):
        if os.path.exists(rt_skin):
            shutil.rmtree(rt_skin)
        shutil.copytree(SKIN_DIR, rt_skin)
        print(f"Mirrored Nordic skin to {rt_skin}")

    print(f"Generated Nordic skin in {SKIN_DIR}")


if __name__ == "__main__":
    main()
