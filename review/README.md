# Optional offline review sidecar

Apply the patch from an empty directory or an independent checkout where review/ is unused. Python 3.11+ standard library only. From that directory run:

~~~sh
python -m unittest review.test_summary
python -m review.summary < review/example.json
~~~

In PowerShell use Get-Content -Raw review/example.json | python -m review.summary. The digest covers stdin bytes including any newline added by a shell. Use binary input redirection to preserve exact source bytes.

[Public event contract](https://github.com/core-aitu/reverse-c2-research/blob/main/reimplementation/docs/lab-telemetry-audit.md) and [workflow](https://github.com/core-aitu/reverse-c2-research/blob/main/reimplementation/docs/offline-research-workflow.md). Strict UTF-8 JSON object with exactly schema lab-telemetry/v1 and events (1–20000, total ≤4 MiB). Each event requires unique id, session (both ASCII letters, digits, underscore, hyphen or period, 1–128), at (uppercase RFC3339 subset with numeric offset or Z, up to six fractional digits), kind (opened, observed, closed). Reject extra or duplicate keys. Exit 2 on invalid data.

Output spectra-lab-summary/v1 contains SHA-256 hex, unique session and event totals, counts by kind, null network_score and reason. No raw IDs, ordering inference, lifecycle validation or flow modeling. Keep beside the upstream audit report as an independent inventory. Never feed this summary to their report parser. No compatibility claim for lab-telemetry-audit/v1, no runtime integration. Original contribution by the SPECTRA project of Bakdaulet Sotsial. Bakdaulet Sotsial licenses only the files in this review/ contribution under the [GNU Affero General Public License v3.0](https://www.gnu.org/licenses/agpl-3.0.html) (AGPL-3.0-only). This grant excludes the independent SPECTRA project.
