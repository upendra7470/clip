"""Generate an English, Telugu and mixed-script sanity-check corpus."""

import argparse
import json
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont, features


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--latin-font", type=Path, required=True)
    parser.add_argument("--telugu-font", type=Path, required=True)
    args = parser.parse_args()
    if not features.check_feature("raqm"):
        parser.error("Pillow must have RAQM support to render Telugu text correctly.")
    latin = ImageFont.truetype(
        str(args.latin_font), 44, layout_engine=ImageFont.Layout.RAQM
    )
    telugu = ImageFont.truetype(
        str(args.telugu_font), 44, layout_engine=ImageFont.Layout.RAQM
    )
    args.output.mkdir()
    cases = {
        "english-notes": [("Computer networks", latin), ("Packet delivery", latin)],
        "english-receipt": [("Total 250", latin), ("Paid in full", latin)],
        "telugu-notes": [("తెలుగు భాష", telugu), ("పుస్తకం చదవండి", telugu)],
        "mixed-notes": [("Computer networks", latin), ("తెలుగు భాష", telugu)],
    }
    manifest = []
    for group, lines in cases.items():
        for variant, color in (("clear", 0), ("faint", 125)):
            image = Image.new("L", (850, 230), 255)
            draw = ImageDraw.Draw(image)
            for row, (text, font) in enumerate(lines):
                draw.text((28, 32 + row * 80), text, font=font, fill=color)
            name = f"{group}-{variant}.png"
            image.save(args.output / name)
            manifest.append(
                {
                    "image": name,
                    "group": group,
                    "text": "\n".join(text for text, _ in lines),
                }
            )
    (args.output / "samples.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )


if __name__ == "__main__":
    main()
