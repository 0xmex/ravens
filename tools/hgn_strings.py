#!/usr/bin/env python3
"""Build the runtime string tables of Huginn from translations/hgn_strings.csv (copied from Quartermaster).

The CSV is the source of truth (CLAUDE.md rule 11). The game reads one runtime table per language,
Huginn/Language/hgn_localization.<lang>.conf, in the format Workbench's String Editor writes:

    StringTableRuntime {
     Ids {
      "HGN_Settings_Tab"
     }
     Texts {
      "Huginn"
     }
    }

(format as in the ACE Core pak, Language/ACE_localization.de_de.conf). Lookups use the key with a leading '#'
(layouts and the options tab).

The script only overwrites tables that exist: Workbench creates them with their .meta files when the string
table is set up (String Editor, File > New), and Claude never creates resources or .meta files (CLAUDE.md rule 2).

Usage:
    tools/hgn_strings.py            check the CSV, then write the runtime tables
    tools/hgn_strings.py --check    check the CSV and whether the tables are up to date; write nothing
"""

import csv
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CSV_PATH = ROOT / "translations" / "hgn_strings.csv"
LANGUAGE_DIR = ROOT / "Huginn" / "Language"
TABLE_NAME = "hgn_localization"
LANGUAGES = ["en_us", "fr_fr", "it_it", "de_de", "es_es", "cs_cz", "pl_pl", "ru_ru", "ja_jp", "ko_kr", "pt_br",
             "zh_cn", "uk_ua"]
KEY_PATTERN = re.compile(r"^HGN_[A-Za-z]+_[A-Za-z0-9_]+$")
PLACEHOLDER = re.compile(r"%\d")


def read_csv():
    """Rows as (key, {language: text}); exits with the list of problems if the CSV is invalid."""
    problems = []
    rows = []
    with CSV_PATH.open(encoding="utf-8", newline="") as handle:
        reader = csv.reader(handle)
        header = next(reader)
        if header != ["key"] + LANGUAGES:
            sys.exit(f"{CSV_PATH.name}: header must be key,{','.join(LANGUAGES)}")

        seen = set()
        for line, row in enumerate(reader, start=2):
            if not row:
                continue

            if len(row) != len(header):
                problems.append(f"line {line}: {len(row)} columns, expected {len(header)}")
                continue

            key = row[0]
            if not KEY_PATTERN.match(key):
                problems.append(f"line {line}: key '{key}' does not follow HGN_<Area>_<Name>")
            if key in seen:
                problems.append(f"line {line}: key '{key}' appears twice")
            seen.add(key)

            texts = dict(zip(LANGUAGES, row[1:]))
            english = sorted(PLACEHOLDER.findall(texts["en_us"]))
            for language, text in texts.items():
                if not text.strip():
                    problems.append(f"line {line}: {key} has no {language} text")
                elif sorted(PLACEHOLDER.findall(text)) != english:
                    problems.append(f"line {line}: {key} {language} placeholders differ from English")
                if '"' in text or "\\" in text or "\n" in text:
                    problems.append(f"line {line}: {key} {language} contains a quote, backslash or line break")

            rows.append((key, texts))

    if problems:
        sys.exit("\n".join(problems))

    return rows


def render(rows, language):
    lines = ["StringTableRuntime {", " Ids {"]
    lines += [f'  "{key}"' for key, _ in rows]
    lines += [" }", " Texts {"]
    lines += [f'  "{texts[language]}"' for _, texts in rows]
    lines += [" }", "}", ""]
    return "\n".join(lines)


def main():
    check_only = "--check" in sys.argv[1:]
    rows = read_csv()

    missing = []
    stale = []
    for language in LANGUAGES:
        path = LANGUAGE_DIR / f"{TABLE_NAME}.{language}.conf"
        if not path.exists():
            missing.append(path.relative_to(ROOT).as_posix())
            continue

        content = render(rows, language)
        if path.read_bytes() == content.encode("utf-8"):
            continue

        if check_only:
            stale.append(path.relative_to(ROOT).as_posix())
        else:
            path.write_bytes(content.encode("utf-8"))

    print(f"{len(rows)} strings, {len(LANGUAGES)} languages")
    if missing:
        print("Missing (create the string table in Workbench first):\n  " + "\n  ".join(missing))
    if stale:
        print("Out of date (run tools/hgn_strings.py):\n  " + "\n  ".join(stale))

    sys.exit(1 if missing or stale else 0)


if __name__ == "__main__":
    main()
