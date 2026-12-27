#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Hermetic unit tests for scripts/verify_c38_parity.py."""

from __future__ import annotations

import json
import shutil
import tempfile
import unittest
from pathlib import Path

from verify_c38_parity import (
    DEFAULT_MANIFEST,
    DEFAULT_PARITY_DIR,
    count_multiset_mismatches,
    sha256_hex,
    verify_c38_parity,
)


def _copy_fixture_tree(tmp: Path) -> tuple[Path, Path, Path]:
    local_dir = tmp / "local"
    upstream_dir = tmp / "upstream"
    shutil.copytree(DEFAULT_PARITY_DIR, local_dir)
    shutil.copytree(DEFAULT_PARITY_DIR, upstream_dir)
    manifest_path = tmp / "c38_parity_manifest.json"
    shutil.copy2(DEFAULT_MANIFEST, manifest_path)
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    prov = {
        "schema_version": 1,
        "parser_repo": "https://github.com/eshu-hq/eshu-parser.git",
        "parser_commit": manifest["parser_oracle_commit"],
        "languages": [
            {
                "language": item["language"],
                "raw_sha256": "0" * 64,
                "golden_sha256": item["golden_sha256"],
            }
            for item in manifest["languages"]
        ],
    }
    (upstream_dir / "oracle_provenance.json").write_text(json.dumps(prov, indent=2) + "\n", encoding="utf-8")
    return manifest_path, local_dir, upstream_dir


class TestVerifyC38Parity(unittest.TestCase):
    def test_committed_local_passes(self) -> None:
        errors = verify_c38_parity(DEFAULT_MANIFEST, DEFAULT_PARITY_DIR)
        self.assertEqual(errors, [])

    def test_upstream_dir_passes_when_matching(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            manifest_path, local_dir, upstream_dir = _copy_fixture_tree(Path(td))
            errors = verify_c38_parity(manifest_path, local_dir, upstream_dir=upstream_dir)
            self.assertEqual(errors, [])

    def test_mut_b_fabricated_local_golden_fails_against_upstream(self) -> None:
        """Renaming a symbol in both declarations and parser_declarations and updating
        only the local manifest must fail closed against the independent upstream golden."""
        with tempfile.TemporaryDirectory() as td:
            manifest_path, local_dir, upstream_dir = _copy_fixture_tree(Path(td))
            c_path = local_dir / "c.golden.json"
            c_doc = json.loads(c_path.read_text(encoding="utf-8"))
            for row in c_doc["declarations"]:
                if row["name"] == "Point":
                    row["name"] = "FabricatedPoint"
            for row in c_doc["parser_declarations"]:
                if row["name"] == "Point":
                    row["name"] = "FabricatedPoint"
            new_bytes = (json.dumps(c_doc, indent=2) + "\n").encode("utf-8")
            c_path.write_bytes(new_bytes)

            manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
            for item in manifest["languages"]:
                if item["language"] == "c":
                    item["golden_sha256"] = sha256_hex(new_bytes)
            manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")

            errors = verify_c38_parity(manifest_path, local_dir, upstream_dir=upstream_dir)
            self.assertTrue(any("upstream golden sha256" in e for e in errors), errors)

    def test_forbidden_name_leak_fails_closed(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            manifest_path, local_dir, _ = _copy_fixture_tree(Path(td))
            c_path = local_dir / "c.golden.json"
            c_doc = json.loads(c_path.read_text(encoding="utf-8"))
            leaked = c_doc["forbidden_names"][0]
            c_doc["declarations"][0]["name"] = leaked
            c_doc["parser_declarations"][0]["name"] = leaked
            new_bytes = (json.dumps(c_doc, indent=2) + "\n").encode("utf-8")
            c_path.write_bytes(new_bytes)

            manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
            for item in manifest["languages"]:
                if item["language"] == "c":
                    item["golden_sha256"] = sha256_hex(new_bytes)
            manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")

            errors = verify_c38_parity(manifest_path, local_dir)
            self.assertTrue(any("forbidden_names leaked" in e for e in errors), errors)

    def test_mismatched_upstream_parser_commit_fails_closed(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            manifest_path, local_dir, upstream_dir = _copy_fixture_tree(Path(td))
            prov_path = upstream_dir / "oracle_provenance.json"
            prov = json.loads(prov_path.read_text(encoding="utf-8"))
            prov["parser_commit"] = "f" * 40
            prov_path.write_text(json.dumps(prov, indent=2) + "\n", encoding="utf-8")

            errors = verify_c38_parity(manifest_path, local_dir, upstream_dir=upstream_dir)
            self.assertTrue(any("parser_commit" in e for e in errors), errors)

    def test_empty_forbidden_names_fails_closed(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            manifest_path, local_dir, _ = _copy_fixture_tree(Path(td))
            c_path = local_dir / "c.golden.json"
            c_doc = json.loads(c_path.read_text(encoding="utf-8"))
            c_doc["forbidden_names"] = []
            new_bytes = (json.dumps(c_doc, indent=2) + "\n").encode("utf-8")
            c_path.write_bytes(new_bytes)

            manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
            for item in manifest["languages"]:
                if item["language"] == "c":
                    item["golden_sha256"] = sha256_hex(new_bytes)
            manifest_path.write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")

            errors = verify_c38_parity(manifest_path, local_dir)
            self.assertTrue(any("empty forbidden_names" in e for e in errors), errors)

    def test_wrong_parser_test_content_fails_closed(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            manifest_path, local_dir, upstream_dir = _copy_fixture_tree(Path(td))
            fake_parser_test = Path(td) / "c38_seven_language_parity_test.go"
            fake_parser_test.write_text("package parser\n// stub missing parity tests\n", encoding="utf-8")

            errors = verify_c38_parity(
                manifest_path,
                local_dir,
                upstream_dir=upstream_dir,
                upstream_parser_test=fake_parser_test,
            )
            self.assertTrue(any("parser_oracle_test_sha256" in e for e in errors), errors)
            self.assertTrue(any("missing 7-language parity tests" in e for e in errors), errors)

    def test_multiset_mismatch_counts_shared_divergent_key_once(self) -> None:
        a = {"file": "a.c", "name": "Foo", "kind": "function", "receiver": "", "start_line": 1, "end_line": 2}
        self.assertEqual(count_multiset_mismatches([a, a], [a]), 1)


if __name__ == "__main__":
    unittest.main()
