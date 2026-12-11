import test from "node:test";
import assert from "node:assert/strict";
import { createDiagnostics, diagnosticLimit } from "../src/localDiagnostics.ts";

const clock = () => new Date("2026-12-11T04:00:00Z");
function fakeStorage() {
  const data = new Map();
  return { getItem: (key) => data.get(key) ?? null, setItem: (key, raw) => data.set(key, raw), removeItem: (key) => data.delete(key) };
}

test("limits and persists records; clear removes the log", () => {
  const storage = fakeStorage();
  const journal = createDiagnostics(() => storage, clock);
  journal.record("react_render");
  for (let i = 0; i < diagnosticLimit; i++) journal.record("javascript_error");
  const reopened = createDiagnostics(() => storage, clock);
  assert.equal(reopened.snapshot().length, diagnosticLimit);
  assert.ok(reopened.snapshot().every(({ code }) => code === "javascript_error"));
  reopened.clear();
  assert.deepEqual(journal.snapshot(), []);
});

test("only known codes and valid timestamps appear in exports", () => {
  const storage = fakeStorage();
  storage.setItem("specter-ui-diagnostics-v1", JSON.stringify([
    { code: "react_render", time: clock().toISOString(), version: "0.1.0", message: "private", url: "private" },
    { code: "arbitrary private data", time: clock().toISOString() },
    { code: "javascript_error", time: "private" }
  ]));
  const journal = createDiagnostics(() => storage, clock);
  journal.record("not-a-code");
  assert.deepEqual(journal.snapshot(), [{ time: clock().toISOString(), code: "react_render", version: "0.1.0" }]);
});

test("private browsing or blocked storage still works until reload", () => {
  const journal = createDiagnostics(() => { throw new Error("blocked"); }, clock);
  assert.deepEqual(journal.snapshot(), []);
  journal.record("unhandled_rejection");
  assert.equal(journal.snapshot()[0].code, "unhandled_rejection");
  journal.clear();
  assert.deepEqual(journal.snapshot(), []);
});

test("latest startup measurement is rounded, persisted separately and cleared", () => {
  const storage = fakeStorage();
  const journal = createDiagnostics(() => storage, clock);
  journal.record("react_render");
  journal.recordFirstScreen(123.6);
  journal.recordFirstScreen(NaN);
  journal.recordFirstScreen(-1);
  const reopened = createDiagnostics(() => storage, clock);
  assert.equal(reopened.firstScreen().durationMs, 124);
  assert.equal(reopened.snapshot().length, 1);
  reopened.clear();
  assert.equal(journal.firstScreen(), null);
});

test("startup measurements and older error build IDs are sanitized", () => {
  const storage = fakeStorage();
  const buildId = "eae65e0e-8cc9-4b20-9bf5-a71fdc5561f0";
  const time = clock().toISOString();
  storage.setItem("specter-ui-first-screen-v1", JSON.stringify({ time, version: "0.1.0", durationMs: 20, buildId, url: "private" }));
  storage.setItem("specter-ui-diagnostics-v1", JSON.stringify([{ time, version: "0.1.0", code: "react_render", buildId }]));
  const journal = createDiagnostics(() => storage, clock);
  assert.deepEqual(journal.firstScreen(), { time, version: "0.1.0", durationMs: 20, buildId });
  assert.equal(journal.snapshot()[0].buildId, buildId);
});
