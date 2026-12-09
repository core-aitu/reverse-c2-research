import { createHash } from "node:crypto";

const baseURL = process.env.SPECTER_BASE_URL ?? "http://localhost:3000";
const username = process.env.SPECTER_ADMIN_USERNAME ?? "admin";
const password = process.env.SPECTER_ADMIN_PASSWORD;
if (!password) throw new Error("SPECTER_ADMIN_PASSWORD is required");

async function request(path, init = {}) {
  const response = await fetch(`${baseURL}${path}`, init);
  if (!response.ok) {
    const detail = await response.text();
    throw new Error(`${init.method ?? "GET"} ${path}: ${response.status} ${detail}`);
  }
  return response;
}

async function json(path, init = {}) {
  return request(path, init).then(response => response.json());
}

const auth = await json("/api/Accounts/authenticate", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ username, password }),
});
const headers = { Authorization: `Bearer ${auth.jwtToken}`, "Content-Type": "application/json" };
if (!auth.permissions?.includes("implants.read") || !auth.permissions?.includes("implants.generate")) {
  throw new Error("implant permissions missing from authentication response");
}

const template = await json("/api/implant-template", { headers });
if (!template.ready || template.version !== "7.0.0-lab" || template.target !== "windows-amd64-exe" ||
    template.size < 1 || !/^[0-9a-f]{64}$/.test(template.sha256)) {
  throw new Error("Windows x64 implant template is not ready");
}
const listeners = await json("/api/Listeners", { headers });
const listener = listeners.find(value => value.enabled && value.runtime && value.status === "online");
if (!listener) throw new Error("an online listener is required for implant smoke validation");

const suffix = Date.now().toString(36);
const profile = await json("/api/implants", {
  method: "POST", headers,
  body: JSON.stringify({
    name: `smoke-${suffix}`,
    listenerPrefix: listener.prefix,
    callbackIntervalMs: 5000,
    jitterMs: 2000,
    expiresAt: new Date(Date.now() + 60 * 60 * 1000).toISOString(),
  }),
});
if (profile.buildCount !== 0 || profile.listenerPrefix !== listener.prefix) {
  throw new Error("implant profile response mismatch");
}

const build = await json(`/api/implants/${encodeURIComponent(profile.id)}/builds`, {
  method: "POST", headers, body: JSON.stringify({ target: "windows-amd64-exe" }),
});
const serialized = JSON.stringify(build);
if (build.status !== "ready" || build.target !== "windows-amd64-exe" || build.outputSize <= template.size ||
    !/^[0-9a-f]{64}$/.test(build.outputSha256) || !/^[0-9a-f]{64}$/.test(build.configSha256) ||
    build.templateSha256 !== template.sha256 || serialized.includes("identityToken") || serialized.includes("caBundlePEM")) {
  throw new Error("immutable implant build or secret redaction mismatch");
}
if (build.manifest?.template?.version !== "7.0.0-lab" ||
    build.manifest?.listener?.certificateFingerprintSha256?.length !== 64 ||
    build.manifest?.agentId !== build.agentId) {
  throw new Error("implant manifest is incomplete");
}

async function artifact() {
  const response = await request(`/api/implant-builds/${encodeURIComponent(build.id)}/download`, { headers });
  return Buffer.from(await response.arrayBuffer());
}
const first = await artifact();
const second = await artifact();
const digest = createHash("sha256").update(first).digest("hex");
if (!first.equals(second) || first.length !== build.outputSize || digest !== build.outputSha256 ||
    first[0] !== 0x4d || first[1] !== 0x5a) {
  throw new Error("stored EXE download is not immutable or byte-identical");
}

await json(`/api/implants/${encodeURIComponent(profile.id)}`, { method: "DELETE", headers });
const profiles = await json("/api/implants", { headers });
if (profiles.some(value => value.id === profile.id)) throw new Error("soft-deleted profile remains in active catalog");
const history = await json(`/api/implants/${encodeURIComponent(profile.id)}/builds`, { headers });
if (!history.some(value => value.id === build.id && value.status === "ready")) {
  throw new Error("soft delete removed immutable build history");
}
const sessions = await json("/api/gateway/sessions", { headers });
if (!sessions.some(value => value.id === build.agentId && value.state === "pending" && value.lastCheckin === null)) {
  throw new Error("implant build did not provision a pending session");
}
await request(`/api/gateway/sessions/${encodeURIComponent(build.agentId)}`, { method: "DELETE", headers });
const afterDelete = await json("/api/gateway/sessions", { headers });
if (afterDelete.some(value => value.id === build.agentId)) {
  throw new Error("deleted session remains in session list");
}

console.log(`implant smoke passed: ${build.id} ${build.outputSha256.slice(0, 12)} ${build.outputSize} bytes`);
