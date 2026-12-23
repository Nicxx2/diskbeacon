import tempfile
import unittest
from pathlib import Path
from scripts.release import check, rank, validate, next_version

BASE = "# Changelog\n\n## [Unreleased]\n"


def notes(version):
    return f"\n## [{version}] - 2026-01-15\n\n### Added\n\n- Example change\n"


class ReleaseTests(unittest.TestCase):
    def test_development(self):
        self.assertEqual(validate("0.1.0-dev", BASE), "0.1.0-dev")
        with self.assertRaises(ValueError):
            validate("0.1.0-dev", BASE, "v0.1.0-dev")

    def test_stable_and_candidate(self):
        for version in ("0.1.0-rc.1", "0.1.0", "1.3.8"):
            with self.subTest(version=version):
                self.assertEqual(validate(version, BASE + notes(version) + notes("0.0.9"),
                                          "v" + version, "v0.0.9"), version)

    def test_precedence_is_numeric(self):
        ordered = ["0.9.9", "0.10.0-dev", "0.10.0-rc.2", "0.10.0-rc.10",
                   "0.10.0", "0.10.1-dev", "1.0.0"]
        self.assertEqual(sorted(reversed(ordered), key=rank), ordered)

    def test_invalid_versions(self):
        for value in ("v1.0.0", "01.2.3", "1.02.3", "1.0.00", "1.2", "1.2.3-rc.0",
                      "1.2.3-rc.01", "latest", "1.2.3+build", "1.0.0 ", "1.0.0\n"):
            with self.subTest(value=value), self.assertRaises(ValueError):
                rank(value)

    def test_bad_tags_and_rollback(self):
        for tag, prev in [("1.0.0", None), ("vv1.0.0", None), ("V1.0.0", None),
                          ("v1.0.1", None), ("v1.0.0", "v1.0.0"),
                          ("v1.0.0", "v1.0.1"), (None, "v0.9.0")]:
            with self.subTest(tag=tag, previous=prev), self.assertRaises(ValueError):
                validate("1.0.0", BASE + notes("1.0.0"), tag, prev)

    def test_changelog_mismatch_empty_duplicate_or_wrong_order(self):
        one = notes("1.0.0")
        for log in (BASE, one, BASE + BASE + one, BASE + notes("1.0.1"), BASE + one + one,
                    BASE + one + notes("1.1.0"), BASE + one.replace("01-15", "02-31"),
                    BASE + one.split("- Example")[0], BASE + "## v1.0.0\n"):
            with self.subTest(log=log), self.assertRaises(ValueError):
                validate("1.0.0", log)

    def test_future_development_after_release(self):
        validate("1.0.1-dev", BASE + notes("1.0.0"))
        with self.assertRaises(ValueError):
            validate("0.9.0-dev", BASE + notes("1.0.0"))

    def test_extra_version_lines_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            path = Path(name)
            (path / "VERSION").write_text("1.0.0\n1.0.1\n")
            (path / "CHANGELOG.md").write_text(BASE + notes("1.0.0"))
            with self.assertRaises(ValueError):
                check(path)

class ProgressionTests(unittest.TestCase):
    def test_patch_minor_major_boundaries(self):
        for old, impact, result in [
            ("0.1.0", "patch", "0.1.1"),
            ("0.1.9", "feature", "0.2.0"),
            ("0.4.2", "breaking", "0.5.0"),
            ("1.4.2", "breaking", "2.0.0"),
            ("1.0.0-rc.2", "candidate", "1.0.0-rc.3"),
            ("0.1.0-dev", "candidate", "0.1.0-rc.1"),
            ("0.1.0-rc.3", "final", "0.1.0"),
        ]:
            with self.subTest(old=old):
                self.assertEqual(next_version(old, impact), result)
        for old, impact in [("0.1.0", "final"), ("0.2.0-dev", "patch"), ("v1.0.0", "feature")]:
            with self.assertRaises(ValueError):
                next_version(old, impact)

class RehearsalTests(unittest.TestCase):
    def test_previous_matches_changelog(self):
        log = BASE + notes("1.2.0") + notes("1.2.0-rc.2") + notes("1.1.0")
        validate("1.2.0", log, "v1.2.0", "v1.2.0-rc.2")
        with self.assertRaises(ValueError):
            validate("1.2.0", BASE + notes("1.2.0"), "v1.2.0", "v1.1.0")
        for prior in ("v1.1.0", "v1.2.0-rc.3"):
            with self.subTest(previous=prior), self.assertRaises(ValueError):
                validate("1.2.0", log, "v1.2.0", prior)

    def test_release_chronology(self):
        with self.assertRaises(ValueError):
            validate("1.0.0", BASE + notes("1.0.0") + notes("0.9.9").replace("01-15", "01-16"))

    def test_hidden_release_headings(self):
        for heading in ("  ## [Unreleased]", "##\t[1.0.0] - 2026-01-15", "   ## [0.9.0]"):
            with self.subTest(heading=heading), self.assertRaises(ValueError):
                validate("1.0.0", BASE + notes("1.0.0") + heading + "\n")

    def test_docker_version_length(self):
        rank("1." + "9" * 124 + ".2")
        with self.assertRaises(ValueError):
            rank("1." + "9" * 125 + ".2")

    def test_suggestion_length(self):
        for value, impact in (("1."+"9"*120+".2-dev", "candidate"),
                              ("1.2."+"9"*124, "patch"),
                              ("1."+"9"*119+".2-rc.9", "candidate")):
            rank(value)
            with self.subTest(impact=impact), self.assertRaises(ValueError):
                next_version(value, impact)
        self.assertEqual(len(next_version("1."+"9"*119+".2-dev","candidate")), 128)
