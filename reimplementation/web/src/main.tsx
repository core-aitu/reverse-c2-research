import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { AuthProvider } from "./auth";
import { UiErrorBoundary } from "./LocalDiagnosticsPanel";
import { diagnostics, registerWindowDiagnostics } from "./localDiagnostics";
import "./styles.css";

const unregisterDiagnostics = registerWindowDiagnostics();
import.meta.hot?.dispose(unregisterDiagnostics);

let initialScreenMeasured = false;
function MeasureFirstScreen() {
  useEffect(() => {
    if (initialScreenMeasured || document.visibilityState !== "visible") return;
    let secondFrame: number | undefined;
    const firstFrame = window.requestAnimationFrame(() => {
      if (document.visibilityState !== "visible") return;
      // Leave a paint opportunity after React commits its initial screen.
      secondFrame = window.requestAnimationFrame(() => {
        if (document.visibilityState !== "visible" || initialScreenMeasured) return;
        initialScreenMeasured = true;
        diagnostics.recordFirstScreen(performance.now());
      });
    });
    return () => {
      window.cancelAnimationFrame(firstFrame);
      if (secondFrame !== undefined) window.cancelAnimationFrame(secondFrame);
    };
  }, []);
  return null;
}

createRoot(document.getElementById("root")!).render(
  <StrictMode><UiErrorBoundary><AuthProvider><App /><MeasureFirstScreen /></AuthProvider></UiErrorBoundary></StrictMode>,
);
