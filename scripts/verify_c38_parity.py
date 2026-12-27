#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
# Copyright (c) 2025-2026 eshu-hq
"""Verify committed C3.8 12-language parity manifest and goldens.

Local mode (default) checks:
- internal/localquery/testdata/c38_parity_manifest.json schema & provenance pins
- SHA-256 digest of every committed internal/localquery/testdata/parity/<lang>.golden.json
- Exact union-key multiset equality between declarations and parser_declarations
- Negative controls: every language carries non-empty forbidden_names, none leak
  into declarations or parser_declarations, and declarations carry valid
  boolean exported/is_test flags and line spans.

Upstream mode (--fetch-upstream) uses blobless git clones of eshu-hq/eshu and
eshu-hq/eshu-parser (with retry, avoiding raw.githubusercontent.com 503 limits)
to prove:
- Both core_parity_commit (eshu) and parser_oracle_commit (eshu-parser) are
  merged ancestors of origin/main (`git merge-base --is-ancestor`).
- Every committed golden is byte-for-byte identical (SHA-256) to upstream
  eshu@core_parity_commit and matches upstream oracle_provenance.json.
- Upstream oracle_provenance.json pins the same parser_oracle_commit.
- Upstream eshu-parser@parser_oracle_commit c38_seven_language_parity_test.go
  matches parser_oracle_test_sha256 and contains all 5 7-language parity tests.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import subprocess
import sys
import tempfile
import time
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_MANIFEST = ROOT / "internal" / "localquery" / "testdata" / "c38_parity_manifest.json"
DEFAULT_PARITY_DIR = ROOT / "internal" / "localquery" / "testdata" / "parity"
DEFAULT_ESHU_REPO = "https://github.com/eshu-hq/eshu.git"
DEFAULT_PARSER_REPO = "https://github.com/eshu-hq/eshu-parser.git"
ESHU_PARITY_REL = "go/internal/storage/localgraph/testdata/parity"
PARSER_TEST_REL = "c38_seven_language_parity_test.go"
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


def _run_git(args: list[str], *, cwd: Path | None = None, attempts: int = 3) -> subprocess.CompletedProcess[str]:
    last_exc: Exception | None = None
    for attempt in range(1, attempts + 1):
        proc = subprocess.run(
            ["git", *args],
            cwd=cwd,
            text=True,
            capture_output=True,
            check=False,
        )
        if proc.returncode == 0:
            return proc
        last_exc = RuntimeError(f"git {' '.join(args)} failed (rc={proc.returncode}): {proc.stderr.strip()}")
        if attempt < attempts:
            time.sleep(attempt)
    assert last_exc is not None
    raise last_exc


def _clone_and_verify_on_main(
    repo_url: str,
    commit: str,
    checkout_paths: list[str],
    dest: Path,
    *,
    initial_depth: int = 200,
) -> Path:
    clone_args = [
        "clone",
        "--quiet",
        "--no-checkout",
        "--single-branch",
        "--branch",
        "main",
    ]
    if not repo_url.startswith("/") and not repo_url.startswith("file://"):
        clone_args.extend(["--filter=blob:none", f"--depth={initial_depth}"])
    clone_args.extend([repo_url, str(dest)])
    _run_git(clone_args)

    def is_ancestor_of_main() -> bool:
        proc = subprocess.run(
            ["git", "merge-base", "--is-ancestor", commit, "origin/main"],
            cwd=dest,
            capture_output=True,
            check=False,
        )
        return proc.returncode == 0

    if not is_ancestor_of_main():
        # If shallow history did not reach an older merged main commit, unshallow
        # (still blobless for remote clones) and re-check ancestry on origin/main.
        shallow_file = dest / ".git" / "shallow"
        if shallow_file.is_file():
            _run_git(["fetch", "--quiet", "--unshallow", "origin", "main"], cwd=dest)
        if not is_ancestor_of_main():
            raise RuntimeError(f"{repo_url}: commit {commit} is not an ancestor of origin/main")

    _run_git(["checkout", "--quiet", commit, "--", *checkout_paths], cwd=dest)
    return dest


def verify_c38_parity(
    manifest_path: Path,
    parity_dir: Path,
    *,
    upstream_dir: Path | None = None,
    upstream_parser_test: Path | None = None,
    fetch_upstream: bool = False,
    eshu_repo: str = DEFAULT_ESHU_REPO,
    parser_repo: str = DEFAULT_PARSER_REPO,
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

    languages = manifest.get("languages", [])
    if len(languages) != 12:
        errors.append(f"manifest languages count={len(languages)}, want 12")

    with tempfile.TemporaryDirectory(prefix="c38-parity-") as tmp:
        tmp_path = Path(tmp)
        effective_upstream_dir = upstream_dir
        effective_parser_test = upstream_parser_test

        if fetch_upstream and not errors:
            eshu_paths = [f"{ESHU_PARITY_REL}/oracle_provenance.json"] + [
                f"{ESHU_PARITY_REL}/{entry['language']}.golden.json"
                for entry in languages
                if entry.get("language")
            ]
            try:
                eshu_checkout = _clone_and_verify_on_main(
                    eshu_repo,
                    core_commit,
                    eshu_paths,
                    tmp_path / "eshu",
                    initial_depth=200,
                )
                effective_upstream_dir = eshu_checkout / ESHU_PARITY_REL
            except Exception as exc:  # noqa: BLE001
                errors.append(f"verify eshu main ancestry & goldens ({core_commit}): {exc}")

            try:
                parser_checkout = _clone_and_verify_on_main(
                    parser_repo,
                    parser_commit,
                    [PARSER_TEST_REL],
                    tmp_path / "eshu-parser",
                    initial_depth=50,
                )
                effective_parser_test = parser_checkout / PARSER_TEST_REL
            except Exception as exc:  # noqa: BLE001
                errors.append(f"verify eshu-parser main ancestry & test ({parser_commit}): {exc}")

        if effective_parser_test is not None:
            if not effective_parser_test.is_file():
                errors.append(f"missing upstream parser test file at {effective_parser_test}")
            else:
                errors.extend(
                    verify_parser_test_bytes(
                        effective_parser_test.read_bytes(),
                        parser_test_sha,
                        str(effective_parser_test),
                    )
                )

        upstream_prov_by_lang: dict[str, dict] = {}
        if effective_upstream_dir is not None:
            prov_path = effective_upstream_dir / "oracle_provenance.json"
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
                    f"{lang}: parser_declaration_count={len(parser_decls)}, "
                    f"manifest={entry.get('parser_declaration_count')}"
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

            if effective_upstream_dir is not None:
                prov_entry = upstream_prov_by_lang.get(lang)
                if prov_entry is None:
                    errors.append(f"{lang}: missing from upstream oracle_provenance.json")
                elif prov_entry.get("golden_sha256") != got_sha:
                    errors.append(
                        f"{lang}: upstream oracle_provenance golden_sha256={prov_entry.get('golden_sha256')} "
                        f"!= local {got_sha}"
                    )

                up_golden_path = effective_upstream_dir / f"{lang}.golden.json"
                if not up_golden_path.is_file():
                    errors.append(f"{lang}: missing upstream golden {up_golden_path}")
                else:
                    up_sha = sha256_hex(up_golden_path.read_bytes())
                    if up_sha != got_sha:
                        errors.append(f"{lang}: upstream golden sha256={up_sha} != local {got_sha}")

    return errors


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify C3.8 12-language parity goldens.")
    parser.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    parser.add_argument("--parity-dir", type=Path, default=DEFAULT_PARITY_DIR)
    parser.add_argument("--upstream-dir", type=Path, default=None)
    parser.add_argument("--upstream-parser-test", type=Path, default=None)
    parser.add_argument("--fetch-upstream", action="store_true")
    parser.add_argument("--eshu-repo", default=DEFAULT_ESHU_REPO)
    parser.add_argument("--parser-repo", default=DEFAULT_PARSER_REPO)
    args = parser.parse_args(argv)

    errors = verify_c38_parity(
        args.manifest,
        args.parity_dir,
        upstream_dir=args.upstream_dir,
        upstream_parser_test=args.upstream_parser_test,
        fetch_upstream=args.fetch_upstream,
        eshu_repo=args.eshu_repo,
        parser_repo=args.parser_repo,
    )
    if errors:
        for err in errors:
            print(f"FAIL: {err}", file=sys.stderr)
        return 1
    mode = "upstream-main-verified" if (args.fetch_upstream or args.upstream_dir) else "local"
    print(f"PASS: verify_c38_parity ({mode}, 12 languages)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
