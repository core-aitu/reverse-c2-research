#!/usr/bin/env python3
"""Read-only integrity audit for the normalized research corpus."""

from __future__ import annotations

import argparse
import gzip
import hashlib
import json
import os
import re
import subprocess
import sys
from pathlib import Path

import yaml


ROOT = Path(__file__).resolve().parents[2]
RESEARCH = ROOT / "research"
FINDING_STATUSES = {
    "verified", "partially-verified", "inferred", "unverified", "contradicted", "evidence-gap"
}
EXPERIMENT_FIELDS = {
    "id", "purpose", "capabilities", "evidence_type", "inputs", "environment",
    "runner", "outputs", "repetitions", "result", "limitations",
}


class Audit:
    def __init__(self) -> None:
        self.errors: list[str] = []
        self.warnings: list[str] = []

    def error(self, message: str) -> None:
        self.errors.append(message)

    def warning(self, message: str) -> None:
        self.warnings.append(message)


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def jsonl(path: Path) -> list[dict]:
    return [json.loads(line) for line in path.read_text().splitlines() if line.strip()]


def load_artifacts(audit: Audit) -> dict[str, dict]:
    artifacts: dict[str, dict] = {}
    paths: set[str] = set()
    with gzip.open(RESEARCH / "evidence/manifest.jsonl.gz", "rt") as stream:
        for number, line in enumerate(stream, 1):
            row = json.loads(line)
            artifact_id = row.get("id")
            path = row.get("path")
            if not artifact_id or not re.fullmatch(r"ART-[0-9a-f]{20}", artifact_id):
                audit.error(f"artifact line {number}: invalid id {artifact_id!r}")
            elif path and artifact_id != "ART-" + hashlib.sha256(path.encode()).hexdigest()[:20]:
                audit.error(f"artifact line {number}: id/path mismatch for {path}")
            if row.get("kind") == "file" and not re.fullmatch(r"[0-9a-f]{64}", str(row.get("sha256"))):
                audit.error(f"artifact line {number}: invalid file sha256 for {path}")
            if artifact_id in artifacts:
                audit.error(f"duplicate artifact id: {artifact_id}")
            if path in paths:
                audit.error(f"duplicate artifact path: {path}")
            artifacts[artifact_id] = row
            paths.add(path)
    return artifacts


def audit_registries(audit: Audit, artifacts: dict[str, dict]) -> tuple[dict[str, dict], dict[str, dict]]:
    observations = jsonl(RESEARCH / "registry/observations.jsonl")
    findings = jsonl(RESEARCH / "registry/findings.jsonl")
    obs_by_id: dict[str, dict] = {}
    for row in observations:
        obs_id = row.get("id")
        if not re.fullmatch(r"OBS-\d{3}", str(obs_id)):
            audit.error(f"invalid observation id: {obs_id!r}")
        if obs_id in obs_by_id:
            audit.error(f"duplicate observation id: {obs_id}")
        obs_by_id[obs_id] = row
        if not isinstance(row.get("artifacts"), list) or any(not isinstance(v, str) for v in row["artifacts"]):
            audit.error(f"{obs_id}: artifacts must be a string-id list")
        for artifact_id in row.get("artifacts", []):
            if artifact_id not in artifacts:
                audit.error(f"{obs_id}: missing artifact {artifact_id}")
        for record in row.get("records", []):
            if record.startswith("/") or ".." in Path(record).parts:
                audit.error(f"{obs_id}: record must be research-relative: {record}")
            elif not (RESEARCH / record).is_file():
                audit.error(f"{obs_id}: missing record {record}")

    finding_by_id: dict[str, dict] = {}
    for row in findings:
        finding_id = row.get("id")
        if not re.fullmatch(r"FND-\d{3}", str(finding_id)):
            audit.error(f"invalid finding id: {finding_id!r}")
        if finding_id in finding_by_id:
            audit.error(f"duplicate finding id: {finding_id}")
        finding_by_id[finding_id] = row
        missing = {"id", "status", "claim", "observations", "scope", "limitations", "required_evidence"} - row.keys()
        if missing:
            audit.error(f"{finding_id}: missing fields {sorted(missing)}")
        if row.get("status") not in FINDING_STATUSES:
            audit.error(f"{finding_id}: invalid status {row.get('status')!r}")
        for obs_id in row.get("observations", []):
            if obs_id not in obs_by_id:
                audit.error(f"{finding_id}: missing observation {obs_id}")
        if row.get("status") in {"verified", "partially-verified"} and not row.get("observations"):
            audit.error(f"{finding_id}: {row['status']} requires an observation")
        if row.get("status") == "evidence-gap":
            if row.get("observations"):
                audit.error(f"{finding_id}: evidence-gap must not pretend to have observations")
            if not row.get("required_evidence"):
                audit.error(f"{finding_id}: evidence-gap requires required_evidence")
    expected = {f"FND-{number:03d}" for number in range(1, 63)}
    if expected != set(finding_by_id):
        audit.error(f"finding range mismatch: missing={sorted(expected-set(finding_by_id))}, extra={sorted(set(finding_by_id)-expected)}")
    return obs_by_id, finding_by_id


def audit_capabilities(audit: Audit, findings: dict[str, dict]) -> set[str]:
    payload = yaml.safe_load((RESEARCH / "registry/capabilities.yaml").read_text())
    capabilities = payload.get("capabilities", [])
    ids: set[str] = set()
    required = {
        "id", "title", "product_decision", "compatibility", "evidence", "current_state",
        "target", "acceptance", "known_deviations", "security_corrections", "implementation_refs",
    }
    for row in capabilities:
        capability_id = row.get("id")
        if capability_id in ids:
            audit.error(f"duplicate capability id: {capability_id}")
        ids.add(capability_id)
        missing = required - row.keys()
        if missing:
            audit.error(f"{capability_id}: missing capability fields {sorted(missing)}")
        if row.get("product_decision") not in {"now", "next", "later", "wont", "evidence-blocked"}:
            audit.error(f"{capability_id}: invalid product_decision")
        if row.get("compatibility") not in {"behavioral", "contract", "none", "exact-blocked"}:
            audit.error(f"{capability_id}: invalid compatibility")
        if row.get("current_state") not in {"none", "fixture", "partial", "implemented", "verified"}:
            audit.error(f"{capability_id}: invalid current_state")
        for finding_id in row.get("evidence", []):
            if finding_id not in findings:
                audit.error(f"{capability_id}: missing finding {finding_id}")
        for reference in row.get("implementation_refs", []):
            if Path(reference).is_absolute() or ".." in Path(reference).parts:
                audit.error(f"{capability_id}: unsafe implementation ref {reference}")
            elif not (ROOT / reference).exists():
                audit.error(f"{capability_id}: missing implementation ref {reference}")
        if row.get("product_decision") == "now":
            for field in ("evidence", "target", "acceptance", "known_deviations", "security_corrections"):
                if not row.get(field):
                    audit.error(f"{capability_id}: NOW requires non-empty {field}")
    return ids


def audit_operations(audit: Audit, capability_ids: set[str]) -> None:
    path = RESEARCH / "registry/operations.yaml"
    payload = yaml.safe_load(path.read_text())
    if payload.get("schema_version") != 1:
        audit.error("operations registry: unsupported schema_version")
    operations = payload.get("operations", [])
    expected = {"listeners", "implants", "sessions"}
    ids = {row.get("id") for row in operations}
    if len(operations) != 3 or ids != expected:
        audit.error(f"operations registry: base scope must be exactly {sorted(expected)}")
    extension_keys: set[str] = set()
    for row in operations:
        operation_id = row.get("id")
        operation_required = {
            "id", "title", "capability", "extension_key", "base", "permissions",
            "api_routes", "ui_routes", "owns",
        }
        missing = operation_required - row.keys()
        if missing:
            audit.error(f"operation {operation_id}: missing fields {sorted(missing)}")
        if row.get("base") is not True:
            audit.error(f"operation {operation_id}: base operation must set base=true")
        if row.get("capability") not in capability_ids:
            audit.error(f"operation {operation_id}: missing capability {row.get('capability')}")
        key = row.get("extension_key")
        if not isinstance(key, str) or not re.fullmatch(r"operations\.[a-z][a-z0-9-]*", key):
            audit.error(f"operation {operation_id}: invalid extension_key {key!r}")
        elif key in extension_keys:
            audit.error(f"operation {operation_id}: duplicate extension_key {key}")
        extension_keys.add(key)
        if not row.get("owns"):
            audit.error(f"operation {operation_id}: owns must be non-empty")
        for field in ("permissions", "api_routes", "ui_routes"):
            if not row.get(field) or len(row[field]) != len(set(row[field])):
                audit.error(f"operation {operation_id}: {field} must be non-empty and unique")
    contract = payload.get("extension_contract", {})
    required_contract = {
        "version", "rule", "required_metadata", "backend_hooks", "frontend_hooks", "constraints"
    }
    missing_contract = required_contract - contract.keys()
    if missing_contract:
        audit.error(f"operations registry: incomplete extension contract {sorted(missing_contract)}")
    for field in ("required_metadata", "backend_hooks", "frontend_hooks", "constraints"):
        if not contract.get(field):
            audit.error(f"operations registry: extension contract requires non-empty {field}")
    required_metadata = set(contract.get("required_metadata", []))
    for row in operations:
        missing_metadata = required_metadata - row.keys()
        if missing_metadata:
            audit.error(f"operation {row.get('id')}: descriptor misses {sorted(missing_metadata)}")


def audit_experiments(audit: Audit, artifacts: dict[str, dict], capability_ids: set[str]) -> None:
    for directory in sorted((RESEARCH / "experiments").iterdir()):
        if not directory.is_dir():
            continue
        manifest_path = directory / "manifest.yaml"
        if not manifest_path.is_file():
            audit.error(f"{directory.relative_to(ROOT)}: missing manifest.yaml")
            continue
        manifest = yaml.safe_load(manifest_path.read_text())
        missing = EXPERIMENT_FIELDS - manifest.keys()
        if missing:
            audit.error(f"{manifest_path.relative_to(ROOT)}: missing fields {sorted(missing)}")
        if manifest.get("id") != directory.name:
            audit.error(f"{manifest_path.relative_to(ROOT)}: id must equal directory name")
        for capability_id in manifest.get("capabilities", []):
            if capability_id not in capability_ids:
                audit.error(f"{manifest_path.relative_to(ROOT)}: missing capability {capability_id}")
        for item in manifest.get("inputs", []):
            artifact = artifacts.get(item.get("artifact_id"))
            if not artifact:
                audit.error(f"{manifest_path.relative_to(ROOT)}: missing input artifact {item.get('artifact_id')}")
            elif artifact.get("sha256") != item.get("sha256"):
                audit.error(f"{manifest_path.relative_to(ROOT)}: input hash mismatch for {item.get('artifact_id')}")
        seen_outputs: set[str] = set()
        for item in manifest.get("outputs", []):
            output = directory / item.get("path", "")
            if item.get("path") in seen_outputs:
                audit.error(f"{manifest_path.relative_to(ROOT)}: duplicate output {item.get('path')}")
            seen_outputs.add(item.get("path"))
            if not output.is_file():
                audit.error(f"{manifest_path.relative_to(ROOT)}: missing output {item.get('path')}")
            elif sha256(output) != item.get("sha256"):
                audit.error(f"{manifest_path.relative_to(ROOT)}: output hash mismatch {item.get('path')}")


def audit_route_auth_result(audit: Audit) -> None:
    path = RESEARCH / "experiments/management-route-auth/results/route-auth-catalog.json"
    payload = json.loads(path.read_text())
    operations = payload.get("operations", [])
    actions = payload.get("legacy_server_actions", [])
    if payload.get("operation_count") != 202 or len(operations) != 202:
        audit.error("management-route-auth: expected 202 client operations")
    if len({(row.get("method"), row.get("path")) for row in operations}) != 202:
        audit.error("management-route-auth: client route identities are not unique")
    if payload.get("legacy_server_action_count") != 202 or len(actions) != 202:
        audit.error("management-route-auth: expected 202 legacy Server actions")
    if len({row.get("method_token") for row in actions}) != 202:
        audit.error("management-route-auth: legacy method tokens are not unique")
    authorized = sum(row.get("authorize_attribute") is True for row in actions)
    summary = payload.get("legacy_authorization_summary", {})
    if authorized != 182 or summary != {"authorize_attribute": 182, "no_authorize_attribute": 20}:
        audit.error("management-route-auth: expected static authorization split 182/20")
    hub = payload.get("legacy_signalr_hub", {})
    if hub.get("authorize_attribute") is not False:
        audit.error("management-route-auth: unexpected SpecterEventHub authorization result")


def audit_markdown(audit: Audit) -> None:
    link_pattern = re.compile(r"!?\[[^\]]*\]\(([^)]+)\)")
    for document in RESEARCH.rglob("*.md"):
        for raw in link_pattern.findall(document.read_text(errors="replace")):
            if raw.startswith(("http://", "https://", "mailto:", "#", "data:")):
                continue
            target = raw.partition("#")[0].strip("<>")
            if target and not (document.parent / target).exists():
                audit.error(f"broken markdown link: {document.relative_to(ROOT)} -> {raw}")


def audit_tracked_build_trash(audit: Audit) -> None:
    tracked = subprocess.check_output(["git", "ls-files", "research"], cwd=ROOT, text=True).splitlines()
    forbidden_parts = {"obj", "bin", "__pycache__", ".pytest_cache", ".nuget"}
    forbidden_suffixes = {".pdb"}
    for value in tracked:
        path = Path(value)
        if not (ROOT / value).exists():
            continue
        if forbidden_parts.intersection(path.parts) or path.suffix.lower() in forbidden_suffixes or path.name == "apphost":
            audit.error(f"tracked build/cache artifact: {value}")


def audit_migration(audit: Audit) -> None:
    path = RESEARCH / "archive/migration-manifest.json"
    payload = json.loads(path.read_text())
    entries = payload.get("entries", [])
    old_paths = [row.get("old_path") for row in entries if row.get("tracked", True)]
    if len(old_paths) != len(set(old_paths)):
        audit.error("migration manifest has duplicate old_path entries")
    source_revision = payload.get("source_revision")
    revision_check = subprocess.run(
        ["git", "cat-file", "-e", f"{source_revision}^{{commit}}"], cwd=ROOT, capture_output=True, text=True
    )
    if revision_check.returncode != 0:
        audit.warning(f"migration source revision {source_revision} not in shallow clone; skipping tree diff")
        return
    original = subprocess.check_output(
        ["git", "ls-tree", "-r", "--name-only", source_revision, "research"], cwd=ROOT, text=True
    ).splitlines()
    if set(original) != set(old_paths):
        audit.error(f"migration accounting mismatch: missing={sorted(set(original)-set(old_paths))}, extra={sorted(set(old_paths)-set(original))}")
    local_archive_present = (ROOT / "local-archive/research-work").is_dir()
    if not local_archive_present:
        audit.warning("local-archive/research-work is absent; skipping untracked archive verification")
    for row in entries:
        old = ROOT / row["old_path"]
        new_value = row.get("new_path")
        if row.get("decision") == "delete":
            if not any(part in {"obj", "bin", "__pycache__", ".pytest_cache"} for part in Path(row["old_path"]).parts):
                audit.error(f"non-allowlisted deletion: {row['old_path']}")
        elif new_value and row.get("tracked", True):
            new = ROOT / new_value
            if not new.is_file():
                audit.error(f"migration target missing: {new_value}")
            elif sha256(new) != row.get("sha256") and new_value not in {
                "research/README.md", "research/registry/observations.jsonl", "research/registry/findings.jsonl"
            } and Path(new_value).suffix not in {".md", ".py", ".sh", ".cs", ".go", ".sql", ".txt"}:
                audit.error(f"migration target hash changed unexpectedly: {new_value}")
        elif new_value and local_archive_present:
            new = ROOT / new_value
            if not new.is_file():
                audit.error(f"local archive target missing: {new_value}")
            elif sha256(new) != row.get("sha256"):
                audit.error(f"local archive hash mismatch: {new_value}")
        if old.is_file() and new_value and row["old_path"] != new_value:
            audit.error(f"legacy path still exists after move: {row['old_path']}")


def run() -> Audit:
    audit = Audit()
    try:
        artifacts = load_artifacts(audit)
        _, findings = audit_registries(audit, artifacts)
        capabilities = audit_capabilities(audit, findings)
        audit_operations(audit, capabilities)
        audit_experiments(audit, artifacts, capabilities)
        audit_route_auth_result(audit)
        audit_markdown(audit)
        audit_tracked_build_trash(audit)
        audit_migration(audit)
    except Exception as exc:
        audit.error(f"audit crashed: {type(exc).__name__}: {exc}")
    return audit


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--quiet", action="store_true")
    args = parser.parse_args()
    audit = run()
    if not args.quiet:
        for message in audit.errors:
            print(f"ERROR: {message}")
        for message in audit.warnings:
            print(f"WARNING: {message}")
        print(f"research audit: {len(audit.errors)} error(s), {len(audit.warnings)} warning(s)")
    return 1 if audit.errors else 0


if __name__ == "__main__":
    sys.exit(main())

