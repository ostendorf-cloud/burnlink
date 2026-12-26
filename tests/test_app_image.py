# SPDX-License-Identifier: Apache-2.0
"""The app image gets only some folders of the repository. It needs every file the app imports."""

import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
APP = ROOT / "apps" / "app" / "app"
# A relative import that climbs up, such as "../../../../internal/payload/format.json".
IMPORT = re.compile(r"""\bfrom\s+['"](\.\./[^'"]+)['"]""")


def copied_sources() -> list[Path]:
    """The sources of the COPY lines that take files from the build context."""
    text = (ROOT / "build" / "app" / "Containerfile").read_text(encoding="utf-8")
    return [
        ROOT / source
        for line in text.splitlines()
        if line.startswith("COPY ") and "--from=" not in line
        for source in line.split()[1:-1]
    ]


class AppImageTest(unittest.TestCase):
    def test_every_imported_file_is_copied(self) -> None:
        sources = copied_sources()
        imported = {
            (file.parent / match).resolve()
            for file in [*APP.rglob("*.ts"), *APP.rglob("*.vue")]
            for match in IMPORT.findall(file.read_text(encoding="utf-8"))
        }
        outside = {path for path in imported if not path.is_relative_to(APP)}
        self.assertTrue(outside, "the app imports the format constants")
        missing = sorted(
            str(path.relative_to(ROOT))
            for path in outside
            if not any(path.is_relative_to(source) for source in sources)
        )
        self.assertEqual(missing, [], "add a COPY line to build/app/Containerfile")


if __name__ == "__main__":
    unittest.main()
