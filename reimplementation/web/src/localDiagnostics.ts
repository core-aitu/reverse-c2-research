import app from "../package.json" with { type: "json" };

declare const __UI_BUILD_ID__: string;
const storageKey = "specter-ui-diagnostics-v1";
const timingKey = "specter-ui-first-screen-v1";
const uuid = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/;
export const uiBuildId = typeof __UI_BUILD_ID__ === "string" ? __UI_BUILD_ID__ : null;
export const diagnosticLimit = 20;
const codes = ["react_render", "javascript_error", "unhandled_rejection"] as const;
export type DiagnosticCode = typeof codes[number];
type DiagnosticEntry = { time: string; code: DiagnosticCode; version: string; buildId?: string };
type FirstScreen = { time: string; version: string; buildId: string | null; durationMs: number };
type StorageAccess = Pick<Storage, "getItem" | "setItem" | "removeItem">;

function isCode(value: unknown): value is DiagnosticCode {
  return codes.some((code) => code === value);
}

function readEntries(raw: string | null): DiagnosticEntry[] {
  if (!raw) return [];
  const data: unknown = JSON.parse(raw);
  if (!Array.isArray(data)) return [];
  return data.flatMap((entry: unknown) => {
    if (!entry || typeof entry !== "object" || !("time" in entry) || !("code" in entry) || !("version" in entry)) return [];
    const { time, code, version } = entry;
    if (!isCode(code) || typeof time !== "string" ||
        !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$/.test(time) ||
        !Number.isFinite(Date.parse(time)) || typeof version !== "string" ||
        !/^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.+-]+)?$/.test(version) || version.length > 48) return [];
    return [{ time, code, version,
      ...("buildId" in entry && typeof entry.buildId === "string" && uuid.test(entry.buildId)
        ? { buildId: entry.buildId } : {}),
    }];
  }).slice(-diagnosticLimit);
}

export function createDiagnostics(storage: () => StorageAccess, clock = () => new Date()) {
  let entries: DiagnosticEntry[] = [];
  let memoryOnly = false;
  let latestTiming: FirstScreen | null = null;
  let timingMemoryOnly = false;

  function firstScreen(): FirstScreen | null {
    if (!timingMemoryOnly) {
      try {
        const saved = JSON.parse(storage().getItem(timingKey) ?? "null");
        if (saved && typeof saved.time === "string" &&
            /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$/.test(saved.time) &&
            typeof saved.version === "string" && /^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.+-]+)?$/.test(saved.version) &&
            saved.version.length <= 48 && Number.isSafeInteger(saved.durationMs) && saved.durationMs >= 0) {
          const { time, version, durationMs } = saved;
          const buildId = typeof saved.buildId === "string" && uuid.test(saved.buildId) ? saved.buildId : null;
          latestTiming = { time, version, buildId, durationMs };
        } else latestTiming = null;
      } catch { /* Keep the current in-memory measurement. */ }
    }
    return latestTiming && { ...latestTiming };
  }

  function snapshot() {
    if (!memoryOnly) {
      try { entries = readEntries(storage().getItem(storageKey)); }
      catch { /* Prefer the in-memory copy if storage is inaccessible. */ }
    }
    return entries.map((entry) => ({ ...entry }));
  }

  return {
    record(code: DiagnosticCode) {
      if (!isCode(code)) return;
      entries = [...snapshot(), { time: clock().toISOString(), code, version: app.version, ...(uiBuildId ? { buildId: uiBuildId } : {}) }].slice(-diagnosticLimit);
      try { storage().setItem(storageKey, JSON.stringify(entries)); memoryOnly = false; }
      catch { memoryOnly = true; }
    },
    snapshot,
    firstScreen,
    recordFirstScreen(elapsedMs: number) {
      const durationMs = Math.round(elapsedMs);
      if (!Number.isSafeInteger(durationMs) || elapsedMs < 0) return;
      latestTiming = { time: clock().toISOString(), version: app.version, buildId: uiBuildId, durationMs };
      try { storage().setItem(timingKey, JSON.stringify(latestTiming)); timingMemoryOnly = false; }
      catch { timingMemoryOnly = true; }
    },
    clear() {
      latestTiming = null;
      try { storage().removeItem(timingKey); timingMemoryOnly = false; }
      catch { timingMemoryOnly = true; }
      entries = [];
      try { storage().removeItem(storageKey); memoryOnly = false; }
      catch { memoryOnly = true; }
    },
  };
}

export const diagnostics = createDiagnostics(() => window.localStorage);

export function registerWindowDiagnostics() {
  const onError = () => diagnostics.record("javascript_error");
  const onRejection = () => diagnostics.record("unhandled_rejection");
  window.addEventListener("error", onError);
  window.addEventListener("unhandledrejection", onRejection);
  return () => {
    window.removeEventListener("error", onError);
    window.removeEventListener("unhandledrejection", onRejection);
  };
}
