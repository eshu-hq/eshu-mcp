#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Verify committed C3.8 12-language parity manifest and goldens.

Local mode (default) checks:
- internal/localquery/testdata/c38_parity_manifest.json schema & provenance pins
- SHA-256 digest of every committed internal/localquery/testdata/parity/<lang>.golden.json
- Exact union-key multiset equality between declarations and parser_declarations
- Negative controls: every forbidden_names entry is absent from both declarations
  and parser_declarations, and declarations carry valid line bounds and metadata.

Upstream mode (--fetch-upstream or --upstream-dir <path>) additionally verifies
every committed golden byte-for-byte against eshu-hq/eshu at core_parity_commit
and verifies upstream oracle_provenance.json pins the same parser_oracle_commit
in eshu-hq/eshu-parser (defeating self-attested golden fabrication).
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
import urllib.error
import urllib.request
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_MANIFEST = ROOT / "internal" / "localquery" / "testdata" / "c38_parity_manifest.json"
DEFAULT_PARITY_DIR = ROOT / "internal" / "localquery" / "testdata" / "parity"
ESHU_RAW_BASE = "https://raw.githubusercontent.com/eshu-hq/eshu"
PARSER_RAW_BASE = "https://raw.githubusercontent.com/eshu-hq/eshu-parser"
REQUIRED_PARSER_TESTS = (
    "func TestCAndCPPBodylessTypeReferencesOmittedFromDeclarations(",
    "func TestCSharpLocalFunctionOmitsClassContext(",
    "func TestPHPEnumDeclarationEmitsEnumsAndMethodsAndPreScanParity(",
    "func TestSwiftTypeAliasEmitsAndPreScans(",
    "func TestRustAndKotlinDeclarationKindMetadataPreservesClassesBucket(",
)


def sha256_hex(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def decl_key(row: dict) -> tuple[str, str, str, str, int, int]:
    return (
        str(row.get("file", "")),
        str(row.get("name", "")),
        str(row.get("kind", "")),
        str(row.get("receiver", "")),
        int(row.get("start_line", 0)),
        int(row.get("end_line", 0)),
    )


def count_multiset_mismatches(local_decls: list[dict], parser_decls: list[dict]) -> int:
    local_counts = Counter(decl_key(d) for d in local_decls)
    parser_counts = Counter(decl_key(d) for d in parser_decls)
    return sum(1 for key in (set(local_counts) | set(parser_counts)) if local_counts[key] != parser_counts[key])


def fetch_url_bytes(url: str) -> bytes:
    req = urllib.request.Request(url, headers={"User-Agent": "eshu-mcp-c38-parity-verifier/1"})
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            if resp.status != 200:
                raise RuntimeError(f"GET {url}: unexpected status {resp.status}")
            return resp.read()
    except urllib.error.URLError as exc:
        raise RuntimeError(f"GET {url}: {exc}") from exc


def verify_parser_test_bytes(data: bytes, expected_sha256: str, label: str) -> list[str]:
    errs: list[str] = []
    got_sha = sha256_hex(data)
    if got_sha != expected_sha256:
        errs.append(f"{label}: sha256={got_sha} != manifest parser_oracle_test_sha256={expected_sha256}")
    text = data.decode("utf-8", errors="replace")
    missing = [sig for sig in REQUIRED_PARSER_TESTS if sig not in text]
    if missing:
        errs.append(f"{label}: missing 7-language parity tests: {missing}")
    return errs


def verify_c38_parity(
    manifest_path: Path,
    parity_dir: Path,
    *,
    upstream_dir: Path | None = None,
    upstream_parser_test: Path | None = None,
    fetch_upstream: bool = False,
    fetcher=fetch_url_bytes,
) -> list[str]:
    errors: list[str] = []
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))

    if manifest.get("schema_version") != 1:
        errors.append(f"schema_version={manifest.get('schema_version')!r}, want 1")

    parser_commit = str(manifest.get("parser_oracle_commit", ""))
    parser_test_sha = str(manifest.get("parser_oracle_test_sha256", ""))
    core_commit = str(manifest.get("core_parity_commit", ""))
    if len(parser_commit) != 40:
        errors.append(f"parser_oracle_commit={parser_commit!r}, want 40-char SHA")
    if len(parser_test_sha) != 64:
        errors.append(f"parser_oracle_test_sha256={parser_test_sha!r}, want 64-char SHA-256")
    if len(core_commit) != 40:
        errors.append(f"core_parity_commit={core_commit!r}, want 40-char SHA")

    if upstream_parser_test is not None:
        if not upstream_parser_test.is_file():
            errors.append(f"missing upstream parser test file at {upstream_parser_test}")
        else:
            errors.extend(
                verify_parser_test_bytes(upstream_parser_test.read_bytes(), parser_test_sha, str(upstream_parser_test))
            )

    upstream_prov_by_lang: dict[str, dict] = {}
    if upstream_dir is not None:
        prov_path = upstream_dir / "oracle_provenance.json"
        if not prov_path.is_file():
            errors.append(f"missing upstream oracle_provenance.json at {prov_path}")
        else:
            prov = json.loads(prov_path.read_text(encoding="utf-8"))
            if prov.get("parser_commit") != parser_commit:
                errors.append(
                    f"upstream oracle_provenance parser_commit={prov.get('parser_commit')!r} "
                    f"!= manifest parser_oracle_commit={parser_commit!r}"
                )
            for item in prov.get("languages", []):
                upstream_prov_by_lang[str(item.get("language", ""))] = item
    elif fetch_upstream:
        parser_test_url = f"{PARSER_RAW_BASE}/{parser_commit}/c38_seven_language_parity_test.go"
        try:
            parser_test_bytes = fetcher(parser_test_url)
            errors.extend(verify_parser_test_bytes(parser_test_bytes, parser_test_sha, parser_test_url))
        except Exception as exc:  # noqa: BLE001
            errors.append(f"verify eshu-parser commit {parser_commit}: {exc}")

        prov_url = f"{ESHU_RAW_BASE}/{core_commit}/go/internal/storage/localgraph/testdata/parity/oracle_provenance.json"
        try:
            prov = json.loads(fetcher(prov_url).decode("utf-8"))
            if prov.get("parser_commit") != parser_commit:
                errors.append(
                    f"upstream oracle_provenance parser_commit={prov.get('parser_commit')!r} "
                    f"!= manifest parser_oracle_commit={parser_commit!r}"
                )
            for item in prov.get("languages", []):
                upstream_prov_by_lang[str(item.get("language", ""))] = item
        except Exception as exc:  # noqa: BLE001
            errors.append(f"fetch upstream oracle_provenance.json: {exc}")

    languages = manifest.get("languages", [])
    if len(languages) != 12:
        errors.append(f"manifest languages count={len(languages)}, want 12")

    for entry in languages:
        lang = str(entry.get("language", ""))
        golden_path = parity_dir / f"{lang}.golden.json"
        if not golden_path.is_file():
            errors.append(f"{lang}: missing local golden {golden_path}")
            continue

        raw_bytes = golden_path.read_bytes()
        got_sha = sha256_hex(raw_bytes)
        want_sha = str(entry.get("golden_sha256", ""))
        if got_sha != want_sha:
            errors.append(f"{lang}: local golden_sha256={got_sha}, manifest={want_sha}")

        golden = json.loads(raw_bytes.decode("utf-8"))
        if golden.get("language") != lang or golden.get("parity_proven") is not True:
            errors.append(f"{lang}: golden metadata mismatch")
        if golden.get("fixtures") != entry.get("fixtures"):
            errors.append(f"{lang}: golden fixtures mismatch")

        local_decls = golden.get("declarations", [])
        parser_decls = golden.get("parser_declarations", [])
        if len(local_decls) != entry.get("declaration_count"):
            errors.append(f"{lang}: declaration_count={len(local_decls)}, manifest={entry.get('declaration_count')}")
        if len(parser_decls) != entry.get("parser_declaration_count"):
            errors.append(
                f"{lang}: parser_declaration_count={len(parser_decls)}, manifest={entry.get('parser_declaration_count')}"
            )

        mismatches = count_multiset_mismatches(local_decls, parser_decls)
        if mismatches != entry.get("mismatch_count") or mismatches != 0:
            errors.append(f"{lang}: recomputed mismatch_count={mismatches}, manifest={entry.get('mismatch_count')}")

        forbidden = set(golden.get("forbidden_names", []))
        if not forbidden:
            errors.append(f"{lang}: empty forbidden_names; non-empty negative controls required")
        else:
            for label, rows in (("declarations", local_decls), ("parser_declarations", parser_decls)):
                leaked = sorted({str(r.get("name", "")) for r in rows if str(r.get("name", "")) in forbidden})
                if leaked:
                    errors.append(f"{lang}: forbidden_names leaked into {label}: {leaked}")

        for idx, d in enumerate(local_decls):
            if not isinstance(d.get("exported"), bool) or not isinstance(d.get("is_test"), bool):
                errors.append(f"{lang}: declarations[{idx}] missing boolean exported/is_test")
            start_line = int(d.get("start_line", 0))
            end_line = int(d.get("end_line", 0))
            if start_line <= 0 or end_line < start_line:
                errors.append(f"{lang}: declarations[{idx}] invalid line range {start_line}..{end_line}")

        if upstream_dir is not None or fetch_upstream:
            prov_entry = upstream_prov_by_lang.get(lang)
            if prov_entry is None:
                errors.append(f"{lang}: missing from upstream oracle_provenance.json")
            elif prov_entry.get("golden_sha256") != got_sha:
                errors.append(
                    f"{lang}: upstream oracle_provenance golden_sha256={prov_entry.get('golden_sha256')} "
                    f"!= local {got_sha}"
                )

            try:
                if upstream_dir is not None:
                    up_bytes = (upstream_dir / f"{lang}.golden.json").read_bytes()
                else:
                    up_url = (
                        f"{ESHU_RAW_BASE}/{core_commit}/go/internal/storage/localgraph/"
                        f"testdata/parity/{lang}.golden.json"
                    )
                    up_bytes = fetcher(up_url)
                up_sha = sha256_hex(up_bytes)
                if up_sha != got_sha:
                    errors.append(f"{lang}: upstream golden sha256={up_sha} != local {got_sha}")
            except Exception as exc:  # noqa: BLE001
                errors.append(f"{lang}: upstream golden fetch failed: {exc}")

    return errors


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify C3.8 12-language parity goldens.")
    parser.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    parser.add_argument("--parity-dir", type=Path, default=DEFAULT_PARITY_DIR)
    parser.add_argument("--upstream-dir", type=Path, default=None)
    parser.add_argument("--fetch-upstream", action="store_true")
    args = parser.parse_args(argv)

    errors = verify_c38_parity(
        args.manifest,
        args.parity_dir,
        upstream_dir=args.upstream_dir,
        fetch_upstream=args.fetch_upstream,
    )
    if errors:
        for err in errors:
            print(f"FAIL: {err}", file=sys.stderr)
        return 1
    mode = "upstream-verified" if (args.fetch_upstream or args.upstream_dir) else "local"
    print(f"PASS: verify_c38_parity ({mode}, 12 languages)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
