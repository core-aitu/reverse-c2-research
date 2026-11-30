import { type FormEvent, useCallback, useEffect, useState } from "react";
import { useAuth } from "./auth";
import type { BeaconBuild, BeaconRelease, Listener, PipelineDefinition } from "./types";

export function BuildsScreen() {
  const { request, download, identity } = useAuth();
  const [releases, setReleases] = useState<BeaconRelease[]>([]);
  const [selected, setSelected] = useState("");
  const [listeners, setListeners] = useState<Listener[]>([]);
  const [listenerPrefix, setListenerPrefix] = useState("");
  const [pipelines, setPipelines] = useState<PipelineDefinition[]>([]);
  const [pipelineId, setPipelineId] = useState("windows-direct");
  const [busy, setBusy] = useState(false);
  const [generated, setGenerated] = useState("");
  const [error, setError] = useState("");
  const canAdminister = identity?.roles.includes("admin") ?? false;

  const load = useCallback(async () => {
    const [values, listenerValues, pipelineValues] = await Promise.all([
      request<BeaconRelease[]>("/api/beacon-releases"),
      request<Listener[]>("/api/Listeners"),
      request<PipelineDefinition[]>("/api/pipelines"),
    ]);
    const windows = values.filter((value) => value.os === "windows" && value.architecture === "amd64");
    setReleases(windows);
    const online = listenerValues.filter(value => value.enabled && value.runtime && value.status === "online");
    const payloadPipelines = pipelineValues.filter(value => value.enabled && value.definition.version === 2);
    setListeners(online); setPipelines(payloadPipelines);
    setListenerPrefix(current => current || online[0]?.prefix || "");
    setPipelineId(current => payloadPipelines.some(value => value.id === current) ? current : payloadPipelines[0]?.id || "");
    setSelected((current) => current || windows[0]?.id || "");
  }, [request]);

  useEffect(() => { void load().catch((cause) => setError(message(cause))); }, [load]);

  const release = releases.find((value) => value.id === selected) ?? null;

  async function generate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!release) return;
    const data = new FormData(event.currentTarget);
    const name = String(data.get("name") ?? "").trim();
    const intervalSeconds = Number(data.get("intervalSeconds") ?? 5);
    setBusy(true); setError(""); setGenerated("");
    try {
      const build = await request<BeaconBuild>("/api/beacon-builds", {
        method: "POST",
        body: JSON.stringify({ releaseId: release.id }),
      });
      const payload = await download(`/api/beacon-builds/${encodeURIComponent(build.id)}/payload`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name, intervalSeconds, listenerPrefix, pipelineId }),
      });
      saveBlob(payload, `${name}.exe`);
      setGenerated(name);
    } catch (cause) { setError(message(cause)); }
    finally { setBusy(false); }
  }

  return <div className="stack">
    <section className="panel listener-status">
      <div className="panel-title"><div><p className="eyebrow">Build routing</p><h2>{listenerPrefix || "No online listener"}</h2><p>The chosen listener endpoint, its active certificate and the payload pipeline are embedded into the executable.</p></div><span className={`badge ${listenerPrefix ? "success" : "failure"}`}>{listenerPrefix ? "ready" : "offline"}</span></div>
    </section>

    <section className="panel" data-testid="beacon-builds">
      <div className="panel-title"><div><p className="eyebrow">Implants</p><h2>Generate Windows implant</h2><p>Create a personalized, self-contained background executable. It opens no console window and needs no external configuration, certificate file or launch arguments.</p></div><span className="badge success">Windows amd64</span></div>
      {error && <div className="state error" role="alert">{error}</div>}
      {!releases.length ? <div className="state empty">No Windows amd64 implant template has been published.</div> : <>
        <div className="release-grid">{releases.map((value) => <button type="button" className={selected === value.id ? "release-card selected" : "release-card"} onClick={() => { setSelected(value.id); setGenerated(""); }} key={value.id}>
          <span><strong>{value.version}</strong><i className={`badge ${value.signed ? "success" : value.development ? "" : "failure"}`}>{value.signed ? `signature ${value.signatureStatus}` : value.development ? "development template" : "signature missing"}</i></span>
          <b>Windows / amd64</b>
          <code>{value.object?.sha256 ?? value.sha256 ?? "digest unavailable"}</code>
          <small>{formatBytes(value.object?.size ?? value.size ?? 0)} · {formatTime(value.createdAt)}</small>
        </button>)}</div>
        {canAdminister && release ? <form className="implant-form" onSubmit={generate}>
          <label>Implant name<input name="name" defaultValue="windows-lab-01" required pattern="[A-Za-z0-9._-]{3,64}" title="3–64 letters, digits, dots, underscores or dashes" /></label>
          <label>Callback listener<select value={listenerPrefix} onChange={event => setListenerPrefix(event.target.value)} required><option value="">Select online listener</option>{listeners.map(value => <option value={value.prefix} key={value.prefix}>{value.prefix} · {value.certificateName}</option>)}</select></label>
          <label>Payload pipeline<select value={pipelineId} onChange={event => setPipelineId(event.target.value)} required><option value="">Select pipeline</option>{pipelines.map(value => <option value={value.id} key={value.id}>{value.name}</option>)}</select></label>
          <label>Callback interval (seconds)<input name="intervalSeconds" type="number" min={1} max={86400} defaultValue={5} required /></label>
          <button className="primary" disabled={busy || !listenerPrefix || !pipelineId}>{busy ? "Generating implant…" : "Generate and download EXE"}</button>
        </form> : <div className="state empty">Administrator role is required to generate an implant.</div>}
      </>}
      {generated && <div className="implant-ready" role="status"><strong>{generated}.exe downloaded</strong><p>Copy the single file to the Windows machine and run it. The process stays in the background without a console window and appears in Sessions after its first callback.</p></div>}
    </section>
  </div>;
}

function formatTime(value: string) { return value ? new Date(value).toLocaleString() : "—"; }
function formatBytes(value: number) { return value >= 1024 * 1024 ? `${(value / 1024 / 1024).toFixed(1)} MiB` : `${Math.ceil(value / 1024)} KiB`; }
function message(cause: unknown) { return cause instanceof Error ? cause.message : "Request failed"; }
function saveBlob(blob: Blob, name: string) { const url = URL.createObjectURL(blob); const anchor = document.createElement("a"); anchor.href = url; anchor.download = name; anchor.click(); URL.revokeObjectURL(url); }
