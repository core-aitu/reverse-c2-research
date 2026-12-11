import { Component, type ReactNode, useState } from "react";
import { version } from "../package.json";
import { diagnostics, diagnosticLimit, uiBuildId } from "./localDiagnostics";

function downloadReport() {
  const entries = diagnostics.snapshot();
  const report = { schemaVersion: 2, appVersion: version, buildId: uiBuildId, firstScreen: diagnostics.firstScreen(), entries };
  const url = URL.createObjectURL(new Blob([JSON.stringify(report, null, 2)], { type: "application/json" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = "ui-diagnostics.json";
  document.body.append(link);
  try { link.click(); }
  finally {
    link.remove();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  return entries.length;
}

export function LocalDiagnosticsPanel({ interrupted = false }: { interrupted?: boolean }) {
  const [status, setStatus] = useState("");
  return <section className="panel narrow">
    <div className="panel-title"><div>
      <h2>{interrupted ? "The interface hit an error" : "Local UI diagnostics"}</h2>
      <p>Up to {diagnosticLimit} UI error codes and timestamps are kept in this browser.
        The JSON includes the app version, build ID and the latest first-screen timing. Reports are not sent automatically.</p>
    </div></div>
    <button type="button" className="primary" onClick={() => {
      try {
        const count = downloadReport();
        setStatus(`Download requested (${count} recorded events).`);
      } catch { setStatus("Could not download the report."); }
    }}>Download report</button>{" "}
    <button type="button" onClick={() => { diagnostics.clear(); setStatus("Local report cleared."); }}>Clear local report</button>{" "}
    {interrupted && <button type="button" onClick={() => window.location.reload()}>Reload page</button>}
    {status && <p role="status">{status}</p>}
  </section>;
}

export class UiErrorBoundary extends Component<{ children: ReactNode }, { interrupted: boolean }> {
  state = { interrupted: false };

  static getDerivedStateFromError() {
    return { interrupted: true };
  }

  componentDidCatch() {
    diagnostics.record("react_render");
  }

  render() {
    return this.state.interrupted ? <LocalDiagnosticsPanel interrupted /> : this.props.children;
  }
}
