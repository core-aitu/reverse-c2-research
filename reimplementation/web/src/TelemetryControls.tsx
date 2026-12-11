import { useCallback, useEffect, useState } from "react";
import { useAuth } from "./auth";

export type TelemetryStatus = {
  enabled: boolean;
  consentAnswered: boolean;
  remoteEndpoint: string;
  reportInterval: string;
  lastAttemptAt?: string | null;
  lastStatus: string;
  lastError?: string;
};

export function TelemetryConsentBanner({ onDecision }: { onDecision?: (status: TelemetryStatus) => void }) {
  const { identity, request } = useAuth();
  const [status, setStatus] = useState<TelemetryStatus | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const isAdmin = Boolean(identity?.roles.includes("admin"));

  useEffect(() => {
    if (!identity) return;
    let active = true;
    request<TelemetryStatus>("/api/telemetry/status")
      .then((data) => { if (active) setStatus(data); })
      .catch(() => {});
    return () => { active = false; };
  }, [identity, request]);

  if (!identity || !isAdmin || !status || status.consentAnswered) {
    return null;
  }

  async function submitChoice(enabled: boolean) {
    setSubmitting(true);
    try {
      const updated = await request<TelemetryStatus>("/api/telemetry/consent", {
        method: "PUT",
        body: JSON.stringify({ enabled }),
      });
      setStatus(updated);
      onDecision?.(updated);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <aside className="consent-banner" role="region" aria-label="Anonymous telemetry consent">
      <div>
        <strong>Anonymous runtime telemetry</strong>
        <p>
          Share anonymous operational metrics (gateway latency buckets, listener health, session lifecycle counts and error codes)
          to help diagnose stability issues? Credentials, payloads and command outputs are never collected. You can change this anytime in Settings.
        </p>
      </div>
      <div className="button-row">
        <button type="button" className="primary" disabled={submitting} onClick={() => void submitChoice(true)}>
          Allow anonymous telemetry
        </button>
        <button type="button" disabled={submitting} onClick={() => void submitChoice(false)}>
          Disable telemetry
        </button>
      </div>
    </aside>
  );
}

export function TelemetryManagementPanel({ onChanged }: { onChanged?: () => void }) {
  const { request } = useAuth();
  const [status, setStatus] = useState<TelemetryStatus | null>(null);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    request<TelemetryStatus>("/api/telemetry/status").then(setStatus).catch(() => {});
  }, [request]);

  useEffect(() => { load(); }, [load]);

  async function toggleTelemetry(enabled: boolean) {
    setBusy(true);
    setMessage("");
    try {
      const updated = await request<TelemetryStatus>("/api/telemetry/consent", {
        method: "PUT",
        body: JSON.stringify({ enabled }),
      });
      setStatus(updated);
      setMessage(enabled ? "Anonymous telemetry enabled." : "Anonymous telemetry disabled and in-memory counters cleared.");
      onChanged?.();
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : "Failed to update telemetry preference.");
    } finally {
      setBusy(false);
    }
  }

  async function downloadUnifiedReport() {
    setBusy(true);
    setMessage("");
    try {
      const report = await request<Record<string, unknown>>("/api/telemetry/report");
      const url = URL.createObjectURL(new Blob([JSON.stringify(report, null, 2)], { type: "application/json" }));
      const link = document.createElement("a");
      link.href = url;
      link.download = "specter-unified-telemetry-report.json";
      document.body.append(link);
      try { link.click(); }
      finally {
        link.remove();
        window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      }
      setMessage("Unified telemetry report downloaded.");
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : "Enable telemetry first to export a unified report.");
    } finally {
      setBusy(false);
    }
  }

  async function dispatchNow() {
    setBusy(true);
    setMessage("");
    try {
      const updated = await request<TelemetryStatus>("/api/telemetry/report/dispatch", { method: "POST" });
      setStatus(updated);
      setMessage(
        updated.lastStatus === "sent"
          ? "Unified report delivered to remote collector."
          : `Delivery status: ${updated.lastStatus}${updated.lastError ? ` (${updated.lastError})` : ""}`
      );
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : "Dispatch failed.");
    } finally {
      setBusy(false);
    }
  }

  if (!status) return null;

  return (
    <section className="panel narrow">
      <div className="panel-title">
        <div>
          <h2>Anonymous telemetry &amp; unified reporting</h2>
          <p>Aggregates gateway, listener, beacon, session audit and error digest metrics into one periodic report.</p>
        </div>
        <span className={`badge ${status.enabled ? "success" : ""}`}>{status.enabled ? "enabled" : "disabled"}</span>
      </div>

      <label className="event-toggle">
        <input
          type="checkbox"
          checked={status.enabled}
          disabled={busy}
          onChange={(event) => void toggleTelemetry(event.target.checked)}
        />
        Enable anonymous runtime telemetry collection and periodic remote reporting
      </label>

      <dl>
        <div><dt>Remote endpoint</dt><dd><code>{status.remoteEndpoint}</code></dd></div>
        <div><dt>Reporting interval</dt><dd>{status.reportInterval}</dd></div>
        <div>
          <dt>Last delivery</dt>
          <dd>
            {status.lastStatus}
            {status.lastAttemptAt ? ` · ${new Date(status.lastAttemptAt).toLocaleString()}` : ""}
            {status.lastError ? ` (${status.lastError})` : ""}
          </dd>
        </div>
      </dl>

      <div className="button-row" style={{ marginTop: "1rem" }}>
        <button type="button" className="primary" disabled={busy || !status.enabled} onClick={() => void downloadUnifiedReport()}>
          Download unified report
        </button>
        <button type="button" disabled={busy || !status.enabled} onClick={() => void dispatchNow()}>
          Send report now
        </button>
      </div>
      {message && <p role="status">{message}</p>}
    </section>
  );
}
