#!/usr/bin/env python3
"""One-shot, hash-preserving migration from the legacy research layout."""

from __future__ import annotations

import hashlib
import json
import shutil
import subprocess
from datetime import datetime, timezone
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]
RESEARCH = ROOT / "research"
MANIFEST = RESEARCH / "archive" / "migration-manifest.json"


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def tracked_files() -> list[str]:
    output = subprocess.check_output(
        ["git", "ls-files", "research"], cwd=ROOT, text=True
    )
    return [line for line in output.splitlines() if line]


def destination(old: str) -> tuple[str, str | None]:
    path = Path(old)
    parts = path.parts
    if any(part in {"obj", "bin", "__pycache__", ".pytest_cache"} for part in parts):
        return "delete", None
    exact = {
        "research/evidence/observations.jsonl": "research/registry/observations.jsonl",
        "research/validation/findings.jsonl": "research/registry/findings.jsonl",
        "research/validation/gaps.md": "research/archive/superseded-reports/gaps-legacy.md",
        "research/reverse-plan.md": "research/archive/legacy-plans/reverse-plan.md",
        "research/reports/final.md": "research/archive/superseded-reports/final-legacy.md",
        "research/templates/records.md": "research/registry/schemas/records.md",
        "research/analysis/payload-builder.md": "research/specs/payloads/payload-builder.md",
        "research/analysis/pipeline-runtime.md": "research/specs/payloads/pipeline-runtime.md",
        "research/analysis/storage.md": "research/specs/storage/storage.md",
        "research/architecture/distribution-integrity.json": "research/generated/indexes/distribution-integrity.json",
        "research/architecture/package-graphs.json": "research/generated/indexes/package-graphs.json",
        "research/protocols/management.md": "research/specs/management/protocol.md",
        "research/protocols/specter-observations.md": "research/specs/gateway/protocol-observations.md",
        "research/interactions/audit-event.md": "research/specs/services/audit-event.md",
        "research/interactions/documentation.md": "research/specs/ui/documentation.md",
    }
    if old in exact:
        return ("archive" if "/archive/" in exact[old] else "move"), exact[old]
    if old == "research/README.md" or old.startswith("research/evidence/") or old.startswith("research/tools/"):
        return "move", old
    if old.startswith("research/analysis/"):
        rel = path.relative_to("research/analysis")
        if path.suffix == ".md":
            return "move", str(Path("research/specs/management") / rel)
        return "move", str(Path("research/generated/managed") / rel)
    if old.startswith("research/architecture/"):
        rel = path.relative_to("research/architecture")
        return "move", str(Path("research/specs/services") / rel)
    if old.startswith("research/components/"):
        rel = path.relative_to("research/components")
        return "move", str(Path("research/specs/components") / rel)
    if old.startswith("research/reports/"):
        rel = path.relative_to("research/reports")
        if rel.name == "reproducibility.md":
            return "move", "research/reports/reproducibility.md"
        return "move", str(Path("research/reports/topics") / rel)
    if old.startswith("research/validation/continuation/"):
        rel = path.relative_to("research/validation/continuation")
        return "archive", str(Path("research/archive/legacy-plans/continuation") / rel)
    if old.startswith("research/examination/service-runtime/"):
        rel = path.relative_to("research/examination/service-runtime")
        return "move", str(Path("research/experiments/service-runtime/src") / rel)
    if old.startswith("research/validation/service-runtime/"):
        rel = path.relative_to("research/validation/service-runtime")
        return "move", str(Path("research/experiments/service-runtime/results") / rel)
    if old.startswith("research/examination/pipeline-runtime/"):
        rel = path.relative_to("research/examination/pipeline-runtime")
        return "move", str(Path("research/experiments/pipeline-runtime/src") / rel)
    if old.startswith("research/validation/pipeline-runtime/"):
        rel = path.relative_to("research/validation/pipeline-runtime")
        return "move", str(Path("research/experiments/pipeline-runtime/results") / rel)
    for base in ("research/examination/", "research/validation/"):
        if old.startswith(base):
            rel = path.relative_to(base)
            if len(rel.parts) == 1:
                target = Path("research/generated/indexes") / rel
            else:
                target = Path("research/experiments") / rel.parts[0] / Path(*rel.parts[1:])
            return "move", str(target)
    return "move", old


def main() -> None:
    if MANIFEST.exists():
        raise SystemExit(f"migration already recorded: {MANIFEST}")
    entries: list[dict[str, object]] = []
    for old in tracked_files():
        source = ROOT / old
        if not source.is_file():
            continue
        decision, new_path = destination(old)
        entries.append(
            {
                "old_path": old,
                "sha256": sha256(source),
                "size": source.stat().st_size,
                "decision": decision,
                "new_path": new_path,
            }
        )

    local_roots = [
        RESEARCH / "examination/stage8-archives/input",
        RESEARCH / "examination/stage8-archives/extracted",
        RESEARCH / "examination/stage8-archives/office-parts",
    ]
    for base in local_roots:
        if base.exists():
            for source in sorted(p for p in base.rglob("*") if p.is_file()):
                rel = source.relative_to(RESEARCH / "examination/stage8-archives")
                entries.append(
                    {
                        "old_path": str(source.relative_to(ROOT)),
                        "sha256": sha256(source),
                        "size": source.stat().st_size,
                        "decision": "archive",
                        "new_path": str(Path("local-archive/research-work/stage8") / rel),
                        "tracked": False,
                    }
                )

    payload = {
        "schema_version": 1,
        "created_at": datetime.now(timezone.utc).isoformat(),
        "source_revision": subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=ROOT, text=True
        ).strip(),
        "entries": entries,
    }
    MANIFEST.parent.mkdir(parents=True, exist_ok=True)
    MANIFEST.write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")

    for item in entries:
        old = ROOT / str(item["old_path"])
        new_value = item.get("new_path")
        if item["decision"] == "delete":
            old.unlink(missing_ok=True)
        elif new_value and str(old.relative_to(ROOT)) != new_value:
            new = ROOT / str(new_value)
            new.parent.mkdir(parents=True, exist_ok=True)
            if new.exists():
                raise FileExistsError(new)
            shutil.move(str(old), str(new))

    for directory in sorted(RESEARCH.rglob("*"), reverse=True):
        if directory.is_dir():
            try:
                directory.rmdir()
            except OSError:
                pass


if __name__ == "__main__":
    main()
