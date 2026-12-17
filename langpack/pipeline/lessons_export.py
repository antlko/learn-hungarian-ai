"""Export the grammar lesson prose to the committed catalogue the Go binary embeds.

ADR-103: lesson text is NOT read from the pack at runtime; `backend/internal/curriculum`
overlays `lessons.json` onto the pack's grammar_topic rows, so a new build is enough
to update every install. Flow: edit pipeline/lessons.py -> `make lessons` -> commit.

    python -m pipeline.lessons_export            # write the catalogue
    python -m pipeline.lessons_export --check    # exit 1 if the committed file is stale
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from pipeline.lessons import LESSONS

FORMAT = 1
CATALOG_PATH = Path(__file__).resolve().parents[2] / "backend" / "internal" / "curriculum" / "lessons.json"


def catalog_text(lessons=None) -> str:
    lessons = LESSONS if lessons is None else lessons
    body = {"version": FORMAT,
            "lessons": {code: {"ru": ru, "en": en} for code, (ru, en) in sorted(lessons.items())}}
    return json.dumps(body, ensure_ascii=False, indent=1, sort_keys=True) + "\n"


def check_export(path: Path = CATALOG_PATH) -> bool:
    return path.exists() and path.read_text(encoding="utf-8") == catalog_text()


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--out", type=Path, default=CATALOG_PATH)
    a = ap.parse_args(argv)
    if a.check:
        if check_export(a.out):
            print("lessons catalogue is in sync")
            return 0
        print("lessons catalogue is stale — run: make lessons", file=sys.stderr)
        return 1
    a.out.write_text(catalog_text(), encoding="utf-8")
    print(f"wrote {a.out} ({len(LESSONS)} lessons)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
