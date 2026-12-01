#!/usr/bin/env python3
"""Normalize registries and materialize reproducible experiment metadata."""

from __future__ import annotations

import hashlib
import gzip
import json
import os
import re
from pathlib import Path

import yaml


ROOT = Path(__file__).resolve().parents[2]
RESEARCH = ROOT / "research"


def digest(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(block)
    return h.hexdigest()


def migration_maps() -> tuple[dict[str, str], dict[str, str]]:
    data = json.loads((RESEARCH / "archive/migration-manifest.json").read_text())
    old_to_new = {
        row["old_path"]: row["new_path"]
        for row in data["entries"]
        if row.get("new_path")
    }
    new_to_old = {new: old for old, new in old_to_new.items()}
    return old_to_new, new_to_old


def normalize_record_path(value: str, old_to_new: dict[str, str]) -> str:
    old = value if value.startswith("research/") else f"research/{value}"
    new = old_to_new.get(old, old)
    return str(Path(new).relative_to("research"))


def write_route_auth_experiment() -> None:
    target = RESEARCH / "experiments/management-route-auth/results/route-auth-catalog.json"
    target.parent.mkdir(parents=True, exist_ok=True)
    contract = json.loads((ROOT / "reimplementation/contracts/manifest.json").read_text())
    evidence_json = target.parent / "rea-evidence.json"
    evidence_gzip = target.parent / "rea-evidence.json.gz"
    if evidence_json.is_file():
        evidence_bundle = json.loads(evidence_json.read_text())
    elif evidence_gzip.is_file():
        with gzip.open(evidence_gzip, "rt") as stream:
            evidence_bundle = json.load(stream)
    else:
        raise FileNotFoundError("route/auth REA evidence bundle is required")

    attribute_record = next(
        row for row in evidence_bundle["records"]
        if isinstance((row.get("normalized_result") or {}).get("item"), list)
        and sum(
            1 for item in row["normalized_result"]["item"]
            if item.get("type_name", "").startswith("Microsoft.AspNetCore.Mvc.Http")
            and item.get("type_name", "").endswith("Attribute")
        ) == 202
    )
    member_record = next(
        row for row in evidence_bundle["records"]
        if len((row.get("normalized_result") or {}).get("types", [])) == 40
        and len((row.get("normalized_result") or {}).get("methods", [])) == 286
    )
    attributes_by_parent: dict[str, list[str]] = {}
    for item in attribute_record["normalized_result"]["item"]:
        attributes_by_parent.setdefault(item["parent_token"], []).append(item["type_name"])
    verb_attributes = {
        "Microsoft.AspNetCore.Mvc.HttpGetAttribute": "GET",
        "Microsoft.AspNetCore.Mvc.HttpPostAttribute": "POST",
        "Microsoft.AspNetCore.Mvc.HttpPutAttribute": "PUT",
        "Microsoft.AspNetCore.Mvc.HttpDeleteAttribute": "DELETE",
    }
    server_actions = []
    for method in member_record["normalized_result"]["methods"]:
        attributes = attributes_by_parent.get(method["token"], [])
        verbs = [verb for attribute, verb in verb_attributes.items() if attribute in attributes]
        if not verbs:
            continue
        type_attributes = attributes_by_parent.get(method["declaring_type_token"], [])
        authorized = (
            "SpecterInsight.Server.Classes.AuthorizeAttribute" in attributes
            or "SpecterInsight.Server.Classes.AuthorizeAttribute" in type_attributes
        )
        server_actions.append(
            {
                "controller": method["declaring_type"],
                "action": method["name"],
                "method_token": method["token"],
                "http_methods": verbs,
                "authorize_attribute": authorized,
                "attribute_types": sorted(
                    attribute for attribute in attributes
                    if attribute in verb_attributes
                    or attribute.endswith("AuthorizeAttribute")
                ),
            }
        )
    server_actions.sort(key=lambda row: int(row["method_token"], 16))
    authorized_count = sum(row["authorize_attribute"] for row in server_actions)
    if (len(server_actions), authorized_count) != (202, 182):
        raise ValueError(
            f"unexpected legacy action/auth counts: {len(server_actions)}/{authorized_count}"
        )
    hub_type = next(
        row for row in member_record["normalized_result"]["types"]
        if row["full_name"] == "SpecterInsight.Server.Controllers.SpecterEventHub"
    )
    hub_attributes = attributes_by_parent.get(hub_type["token"], [])
    operations = []
    for operation in contract["operations"]:
        operations.append(
            {
                "operation_id": operation["operationId"],
                "method": operation["method"],
                "path": operation["path"],
                "client_contract_auth": operation["auth"],
                "legacy_server_authorization": "unknown",
            }
        )
    result = {
        "schema_version": 1,
        "result": "partial",
        "artifacts": [
            {
                "artifact_id": "ART-91d2f15300146c3e7783",
                "sha256": "a6c454cdfc80e5d9bd3906747d30edbe4fcf69ab2e3c2b52b301b6f4b60e46a5",
                "mvid": "1323c471-66a2-40e3-a048-50e1f9d4dcfb",
                "role": "legacy-server-static-metadata",
            },
            {
                "artifact_id": "ART-2b1454cf99d7226ab10c",
                "sha256": "5c658f03289e5804a692ee66ca7beff3883631f4a3d81b301bdade0e7fa45422",
                "role": "legacy-api-client-contract",
            },
        ],
        "rea_evidence": [
            attribute_record["evidence_id"],
            member_record["evidence_id"],
        ],
        "operation_count": len(operations),
        "operations": operations,
        "legacy_server_action_count": len(server_actions),
        "legacy_authorization_summary": {
            "authorize_attribute": authorized_count,
            "no_authorize_attribute": len(server_actions) - authorized_count,
        },
        "legacy_server_actions": server_actions,
        "legacy_signalr_hub": {
            "type": hub_type["full_name"],
            "type_token": hub_type["token"],
            "authorize_attribute": "SpecterInsight.Server.Classes.AuthorizeAttribute" in hub_attributes,
            "attribute_types": sorted(hub_attributes),
        },
        "limitations": [
            "The 202 client routes and 202 Server actions are static observations; no original binary was executed.",
            "The managed attribute decoder did not recover Route/Http* constructor strings, so client routes are not joined to Server actions by path; controller/action/token authorization is complete for the pinned artifact.",
            "client_contract_auth records the clean-room product policy and must not be represented as an observed legacy authorization attribute.",
        ],
    }
    target.write_text(json.dumps(result, indent=2) + "\n")


def normalize_observations(old_to_new: dict[str, str]) -> None:
    path = RESEARCH / "registry/observations.jsonl"
    rows = [
        json.loads(line)
        for line in path.read_text().splitlines()
        if line and json.loads(line).get("id") != "OBS-042"
    ]
    for row in rows:
        row["artifacts"] = [
            item["id"] if isinstance(item, dict) else item for item in row.get("artifacts", [])
        ]
        row["records"] = [normalize_record_path(item, old_to_new) for item in row.get("records", [])]
    rows.append(
        {
            "id": "OBS-042",
            "kind": "static",
            "observation": "Pinned ApiClient exposes 202 route contracts. The pinned Server has 202 HTTP actions: 182 carry the custom AuthorizeAttribute and 20 do not; SpecterEventHub has no such type attribute. Route strings were not decoded, so the client-route to server-action join remains unresolved.",
            "artifacts": ["ART-91d2f15300146c3e7783", "ART-2b1454cf99d7226ab10c"],
            "records": ["experiments/management-route-auth/results/route-auth-catalog.json"],
            "locator": "operation_count, operations, limitations, rea_evidence",
        }
    )
    path.write_text("".join(json.dumps(row, ensure_ascii=False) + "\n" for row in rows))


GAP_CLAIMS = {
    38: "The legacy SignalR hub is reported without an authorization boundary.",
    39: "Legacy ArtifactDelete handling is reported to permit path traversal outside the artifact root.",
    40: "A legacy AI-function definition endpoint is reported as anonymously writable.",
    41: "A legacy AI-function execution path is reported to invoke stored PowerShell in a server runspace.",
    42: "Historical payload-pipeline claim referenced by the legacy report has no preserved finding record.",
    43: "Historical management/runtime claim referenced by the legacy report has no preserved finding record.",
    44: "Legacy payload build paths are reported without containment beneath the implants root.",
    45: "Historical service-runtime claim referenced by the legacy report has no preserved finding record.",
    46: "Historical service-runtime claim referenced by the legacy report has no preserved finding record.",
    47: "Historical loader/runtime claim referenced by the legacy report has no preserved finding record.",
    48: "Historical loader/runtime claim referenced by the legacy report has no preserved finding record.",
    49: "Legacy server-service runtime behavior is only partially covered by isolated fixtures.",
    50: "MCP is reported to expose auto-approved stored PowerShell tools through the legacy AI tool host.",
    51: "Legacy Tor and platform-dependent service behavior is only partially covered.",
    52: "Legacy tunnel and remote-management behavior is only partially covered.",
    53: "Legacy update and loader installation behavior is only partially covered.",
}


def normalize_findings() -> None:
    path = RESEARCH / "registry/findings.jsonl"
    rows = [json.loads(line) for line in path.read_text().splitlines() if line]
    status_map = {
        "verified": "verified",
        "partially verified": "partially-verified",
        "partially-verified": "partially-verified",
        "inferred": "inferred",
        "unverified": "unverified",
        "contradicted": "contradicted",
        "evidence-gap": "evidence-gap",
    }
    by_id = {}
    for row in rows:
        row["status"] = status_map[row["status"].lower()]
        row["observations"] = [
            observation for observation in row.get("observations", [])
            if observation != "OBS-042"
        ]
        row.setdefault("scope", "SpecterInsight 7.0.0 local research snapshot")
        row.setdefault("limitations", [])
        row.setdefault("required_evidence", [])
        by_id[row["id"]] = row
    for number, claim in GAP_CLAIMS.items():
        finding_id = f"FND-{number:03d}"
        by_id[finding_id] = {
            "id": finding_id,
            "status": "evidence-gap",
            "claim": claim,
            "observations": [],
            "scope": "Historical claim recovered from archived final.md and gaps.md prose",
            "limitations": ["Legacy prose is a source pointer, not evidence."],
            "required_evidence": [
                "A reproducible static or runtime record tied to pinned ART identities and sufficient to test this exact claim."
            ],
            "prose_sources": [
                "archive/superseded-reports/final-legacy.md",
                "archive/superseded-reports/gaps-legacy.md",
            ],
        }
    by_id["FND-038"] = {
        "id": "FND-038",
        "status": "partially-verified",
        "claim": GAP_CLAIMS[38],
        "observations": ["OBS-042"],
        "scope": "Pinned SpecterInsight.Server.dll static metadata",
        "limitations": [
            "Static absence of the custom AuthorizeAttribute does not establish listener exposure, middleware behavior, or runtime exploitability."
        ],
        "required_evidence": [
            "Controlled anonymous/authenticated SignalR handshake with middleware and reverse-proxy logs."
        ],
        "prose_sources": ["archive/superseded-reports/gaps-legacy.md"],
    }
    ordered = [by_id[f"FND-{number:03d}"] for number in range(1, 63)]
    path.write_text("".join(json.dumps(row, ensure_ascii=False) + "\n" for row in ordered))


def rewrite_markdown_links(old_to_new: dict[str, str], new_to_old: dict[str, str]) -> None:
    pattern = re.compile(r"(?P<prefix>!?(?:\[[^\]]*\])\()(?P<target>[^)]+)(?P<suffix>\))")
    for document in RESEARCH.rglob("*.md"):
        new_doc = str(document.relative_to(ROOT))
        old_doc = new_to_old.get(new_doc, new_doc)
        text = document.read_text(errors="replace")

        def replace(match: re.Match[str]) -> str:
            raw = match.group("target")
            if raw.startswith(("http://", "https://", "mailto:", "#", "data:")):
                return match.group(0)
            target, separator, fragment = raw.partition("#")
            target = target.strip("<>")
            if not target:
                return match.group(0)
            old_abs = os.path.normpath(str(Path(old_doc).parent / target))
            new_abs = old_to_new.get(old_abs, old_abs)
            candidate = ROOT / new_abs
            if not candidate.exists():
                return match.group(0)
            relative = os.path.relpath(new_abs, start=str(Path(new_doc).parent))
            if separator:
                relative += "#" + fragment
            return match.group("prefix") + relative + match.group("suffix")

        updated = pattern.sub(replace, text)
        if updated != text:
            document.write_text(updated)


def rewrite_repository_paths(old_to_new: dict[str, str]) -> None:
    roots = [
        ROOT / "README.md",
        ROOT / "reimplementation",
        ROOT / ".github",
        RESEARCH / "specs",
        RESEARCH / "reports",
        RESEARCH / "experiments",
    ]
    directory_moves = {
        "research/examination/": "research/experiments/",
        "research/validation/": "research/experiments/",
        "research/analysis/": "research/generated/managed/",
        "research/architecture/": "research/specs/services/",
        "research/components/": "research/specs/components/",
        "research/interactions/": "research/specs/ui/",
        "research/protocols/": "research/specs/management/",
    }
    for base in roots:
        if not base.exists():
            continue
        paths = [base] if base.is_file() else base.rglob("*")
        for path in paths:
            if not path.is_file() or path.suffix in {".png", ".dll", ".pdb", ".gz"}:
                continue
            if path.suffix in {".json", ".jsonl", ".eml", ".log"}:
                continue
            if path.name == "rea-evidence.json":
                continue
            try:
                text = path.read_text()
            except UnicodeDecodeError:
                continue
            updated = text
            for old, new in old_to_new.items():
                updated = updated.replace(old, new)
            for old, new in directory_moves.items():
                updated = updated.replace(old, new)
            if updated != text:
                path.write_text(updated)


def experiment_manifests() -> None:
    code_suffixes = {".py", ".cs", ".csproj", ".sh", ".sql", ".zig"}
    for directory in sorted((RESEARCH / "experiments").iterdir()):
        if not directory.is_dir():
            continue
        outputs = []
        for path in sorted(p for p in directory.rglob("*") if p.is_file()):
            if path.name == "manifest.yaml" or path.suffix in code_suffixes:
                continue
            outputs.append({"path": str(path.relative_to(directory)), "sha256": digest(path)})
        manifest = {
            "id": directory.name,
            "purpose": f"Preserved reproducible evidence for {directory.name}.",
            "capabilities": [],
            "evidence_type": "static-or-controlled-experiment",
            "inputs": [],
            "environment": "See retained environment/result records; original binaries are not required by the corpus audit.",
            "runner": "repeat.sh when present; otherwise inspect retained machine-readable results",
            "outputs": outputs,
            "repetitions": "retained as recorded; byte-identical repetitions were not collapsed by this migration",
            "result": "preserved",
            "limitations": ["This migration does not upgrade the evidentiary status of legacy results."],
        }
        if directory.name == "management-route-auth":
            manifest.update(
                {
                    "purpose": "Rebuild the pinned management route catalog and state the unresolved legacy authorization boundary.",
                    "capabilities": ["CAP-AUTH-RBAC", "CAP-OPERATOR-UI"],
                    "evidence_type": "static",
                    "inputs": [
                        {"artifact_id": "ART-91d2f15300146c3e7783", "sha256": "a6c454cdfc80e5d9bd3906747d30edbe4fcf69ab2e3c2b52b301b6f4b60e46a5"},
                        {"artifact_id": "ART-2b1454cf99d7226ab10c", "sha256": "5c658f03289e5804a692ee66ca7beff3883631f4a3d81b301bdade0e7fa45422"},
                    ],
                    "environment": "REA static metadata decoder plus the checked-in clean-room ApiClient contract; no original binary execution.",
                    "runner": "python3 research/tools/normalize_registry.py",
                    "repetitions": 1,
                    "result": "partial: 202 client routes and 202 legacy Server actions cataloged; the route-to-action path join remains evidence-blocked",
                }
            )
        (directory / "manifest.yaml").write_text(yaml.safe_dump(manifest, sort_keys=False))


def main() -> None:
    old_to_new, new_to_old = migration_maps()
    write_route_auth_experiment()
    normalize_observations(old_to_new)
    normalize_findings()
    rewrite_markdown_links(old_to_new, new_to_old)
    rewrite_repository_paths(old_to_new)
    experiment_manifests()


if __name__ == "__main__":
    main()
