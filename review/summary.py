"""Standalone offline summary for a strict subset of lab-telemetry/v1."""

import hashlib
import json
import re
import sys
from collections import Counter
from datetime import datetime
from typing import Any

LIMIT = 4 * 1024 * 1024
KINDS = ("opened", "observed", "closed")


def unique(items: list[tuple[str, Any]]) -> dict[str, Any]:
    d = dict(items)
    if len(d) != len(items):
        raise ValueError
    return d


def summarize(raw: bytes) -> dict[str, Any]:
    if len(raw) > LIMIT:
        raise ValueError
    data = json.loads(raw.decode("utf8"), object_pairs_hook=unique)
    if (
        type(data) is not dict
        or set(data) != {"schema", "events"}
        or data["schema"] != "lab-telemetry/v1"
    ):
        raise ValueError
    events = data["events"]
    if type(events) is not list or not 1 <= len(events) <= 20000:
        raise ValueError
    ids: set[str] = set()
    sessions: set[str] = set()
    counts: Counter[str] = Counter()
    for e in events:
        if (
            type(e) is not dict
            or set(e) != {"id", "session", "at", "kind"}
            or any(type(v) is not str for v in e.values())
        ):
            raise ValueError
        if any(
            not re.fullmatch(r"[A-Za-z0-9_.-]{1,128}", e[k]) for k in ("id", "session")
        ):
            raise ValueError
        if e["id"] in ids or e["kind"] not in KINDS:
            raise ValueError
        if not re.fullmatch(
            r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,6})?(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])",
            e["at"],
        ):
            raise ValueError
        datetime.fromisoformat(e["at"])
        ids.add(e["id"])
        sessions.add(e["session"])
        counts[e["kind"]] += 1
    return {
        "schema": "spectra-lab-summary/v1",
        "sha256": hashlib.sha256(raw).hexdigest(),
        "sessions": len(sessions),
        "events": len(events),
        "counts": {k: counts[k] for k in KINDS},
        "network_score": None,
        "reason": "No flow observations",
    }


if __name__ == "__main__":
    try:
        print(json.dumps(summarize(sys.stdin.buffer.read(LIMIT + 1)), sort_keys=True))
    except (ValueError, RecursionError, OverflowError):
        sys.exit(2)
