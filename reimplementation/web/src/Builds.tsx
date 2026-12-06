import { type FormEvent, useCallback, useEffect, useRef, useState } from "react";
import { useAuth } from "./auth";
import type { ImplantBuild, ImplantProfile, ImplantTemplate, Listener } from "./types";

type Editor = { mode: "create" | "edit"; profile?: ImplantProfile };
type Menu = { profile: ImplantProfile; x: number; y: number };

export function BuildsScreen() {
  const { request, download, identity } = useAuth();
  const [profiles, setProfiles] = useState<ImplantProfile[]>([]);
  const [listeners, setListeners] = useState<Listener[]>([]);
  const [template, setTemplate] = useState<ImplantTemplate | null>(null);
  const [selected, setSelected] = useState("");
  const [builds, setBuilds] = useState<ImplantBuild[]>([]);
  const [editor, setEditor] = useState<Editor | null>(null);
  const [menu, setMenu] = useState<Menu | null>(null);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const dialog = useRef<HTMLDialogElement>(null);
  const canGenerate = identity?.permissions.includes("implants.generate") ?? false;

  const load = useCallback(async () => {
    const [profileValues, listenerValues, templateValue] = await Promise.all([
      request<ImplantProfile[]>("/api/implants"), request<Listener[]>("/api/Listeners"),
      request<ImplantTemplate>("/api/implant-template"),
    ]);
    setProfiles(profileValues);
    setListeners(listenerValues.filter(value => value.enabled && value.runtime && value.status === "online"));
    setTemplate(templateValue);
    setSelected(current => profileValues.some(value => value.id === current) ? current : profileValues[0]?.id ?? "");
  }, [request]);
  const loadBuilds = useCallback(async (id: string) => {
    setBuilds(id ? await request<ImplantBuild[]>(`/api/implants/${encodeURIComponent(id)}/builds`) : []);
  }, [request]);

  useEffect(() => { void load().catch(cause => setError(message(cause))); }, [load]);
  useEffect(() => { void loadBuilds(selected).catch(cause => setError(message(cause))); }, [loadBuilds, selected]);
  useEffect(() => { if (editor) dialog.current?.showModal(); else dialog.current?.close(); }, [editor]);
  useEffect(() => {
    if (!menu) return;
    const close = () => setMenu(null);
    window.addEventListener("click", close, { once: true });
    return () => window.removeEventListener("click", close);
  }, [menu]);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editor) return;
    const data = new FormData(event.currentTarget);
    const expires = String(data.get("expiresAt") ?? "");
    const body = { name: String(data.get("name") ?? "").trim(), listenerPrefix: String(data.get("listenerPrefix") ?? ""),
      callbackIntervalMs: Number(data.get("intervalSeconds")) * 1000, jitterMs: Number(data.get("jitterSeconds")) * 1000,
      expiresAt: expires ? new Date(`${expires}Z`).toISOString() : null };
    setBusy("save"); setError("");
    try {
      await request(editor.mode === "create" ? "/api/implants" : `/api/implants/${encodeURIComponent(editor.profile!.id)}`, {
        method: editor.mode === "create" ? "POST" : "PUT", body: JSON.stringify(body),
      });
      setEditor(null); await load();
    } catch (cause) { setError(message(cause)); } finally { setBusy(""); }
  }

  async function build(profile: ImplantProfile) {
    setMenu(null); setBusy(profile.id); setError("");
    try {
      const value = await request<ImplantBuild>(`/api/implants/${encodeURIComponent(profile.id)}/builds`, {
        method: "POST", body: JSON.stringify({ target: "windows-amd64-exe" }),
      });
      saveBlob(await download(`/api/implant-builds/${encodeURIComponent(value.id)}/download`), `${profile.name}-${value.id}.exe`);
      setSelected(profile.id); await Promise.all([load(), loadBuilds(profile.id)]);
    } catch (cause) { setError(message(cause)); } finally { setBusy(""); }
  }

  async function remove(profile: ImplantProfile) {
    setMenu(null);
    if (!window.confirm(`Delete implant profile “${profile.name}”? Existing builds remain downloadable.`)) return;
    setBusy(profile.id); setError("");
    try { await request(`/api/implants/${encodeURIComponent(profile.id)}`, { method: "DELETE" }); await load(); }
    catch (cause) { setError(message(cause)); } finally { setBusy(""); }
  }

  async function repeatDownload(value: ImplantBuild) {
    const profile = profiles.find(item => item.id === value.implantId);
    saveBlob(await download(`/api/implant-builds/${encodeURIComponent(value.id)}/download`), `${profile?.name ?? "implant"}-${value.id}.exe`);
  }
  function openMenu(profile: ImplantProfile, x: number, y: number) {
    setSelected(profile.id); setMenu({ profile, x: Math.min(x, window.innerWidth - 270), y: Math.min(y, window.innerHeight - 180) });
  }

  return <div className="stack" onContextMenu={() => setMenu(null)}>
    <section className="panel" data-testid="implant-profiles">
      <div className="panel-title"><div><p className="eyebrow">Implants</p><h2>Implant profiles</h2><p>Save callback settings once, then build an immutable Windows executable.</p></div><div className="button-row">{canGenerate && <button className="primary" onClick={() => setEditor({ mode: "create" })}>Create implant</button>}</div></div>
      {template && !template.ready && <div className="state error" role="alert">Windows x64 EXE template is unavailable.</div>}
      {error && <div className="state error" role="alert">{error}</div>}
      {!profiles.length ? <div className="state empty">No implant profiles.</div> : <div className="table-wrap"><table><thead><tr><th>Name</th><th>Listener</th><th>Interval</th><th>Jitter</th><th>Expiration</th><th>Last build</th>{canGenerate && <th>Actions</th>}</tr></thead><tbody>
        {profiles.map(profile => <tr key={profile.id} className={selected === profile.id ? "selected-row" : ""} onClick={() => setSelected(profile.id)} onContextMenu={event => { event.preventDefault(); event.stopPropagation(); openMenu(profile, event.clientX, event.clientY); }}>
          <td><strong>{profile.name}</strong></td><td>{profile.listenerPrefix}</td><td>{duration(profile.callbackIntervalMs)}</td><td>{duration(profile.jitterMs)}</td><td>{profile.expiresAt ? formatTime(profile.expiresAt) : "Never"}</td><td>{profile.lastBuiltAt ? formatTime(profile.lastBuiltAt) : "—"}</td>{canGenerate && <td><div className="button-row" onClick={event => event.stopPropagation()}><button type="button" className="secondary" disabled={!template?.ready || busy === profile.id} onClick={() => void build(profile)}>{busy === profile.id ? "Building…" : "Build EXE"}</button><button type="button" className="secondary" onClick={() => { setSelected(profile.id); setEditor({ mode: "edit", profile }); }}>Edit</button><button type="button" className="danger-link" disabled={busy === profile.id} onClick={() => void remove(profile)}>Delete</button></div></td>}
        </tr>)}
      </tbody></table></div>}
    </section>

    {selected && <section className="panel" data-testid="implant-build-history"><div className="panel-title"><div><p className="eyebrow">History</p><h2>Immutable builds</h2><p>Downloads return the stored artifact and never provision another session.</p></div></div>
      {!builds.length ? <div className="state empty">This profile has no builds.</div> : <div className="table-wrap"><table><thead><tr><th>Status</th><th>Target</th><th>Created</th><th>Size</th><th>SHA-256</th><th /></tr></thead><tbody>{builds.map(value => <tr key={value.id}><td><span className={`badge ${value.status === "ready" ? "success" : value.status === "failed" ? "failure" : ""}`}>{value.status}</span></td><td>Windows x64 EXE</td><td>{formatTime(value.createdAt)}</td><td>{value.outputSize ? formatBytes(value.outputSize) : "—"}</td><td><code>{value.outputSha256 ? value.outputSha256.slice(0, 12) : "—"}</code></td><td>{value.status === "ready" && <button className="secondary" onClick={() => void repeatDownload(value)}>Download</button>}</td></tr>)}</tbody></table></div>}
    </section>}

    {menu && canGenerate && <div className="implant-context-menu" role="menu" style={{ left: menu.x, top: menu.y }} onClick={event => event.stopPropagation()}>
      <button role="menuitem" disabled={!template?.ready || busy === menu.profile.id} onClick={() => void build(menu.profile)}>Build <span>→ Windows x64 EXE</span></button>
      <button role="menuitem" onClick={() => { setEditor({ mode: "edit", profile: menu.profile }); setMenu(null); }}>Edit</button>
      <button role="menuitem" className="danger-link" onClick={() => void remove(menu.profile)}>Delete</button>
    </div>}

    <dialog ref={dialog} className="implant-dialog" onClose={() => setEditor(null)}>{editor && <form onSubmit={save}>
      <div className="panel-title"><div><p className="eyebrow">{editor.mode === "create" ? "New profile" : "Edit profile"}</p><h2>Common settings</h2></div><button type="button" className="secondary" onClick={() => setEditor(null)}>Close</button></div>
      <label>Name<input name="name" defaultValue={editor.profile?.name ?? ""} required minLength={3} maxLength={64} /></label>
      <label>Callback listener<select name="listenerPrefix" defaultValue={editor.profile?.listenerPrefix ?? listeners[0]?.prefix ?? ""} required><option value="">Select online listener</option>{listeners.map(value => <option key={value.prefix} value={value.prefix}>{value.prefix}</option>)}</select></label>
      <div className="implant-form-pair"><label>Interval (seconds)<input name="intervalSeconds" type="number" min={1} max={86400} step="1" defaultValue={(editor.profile?.callbackIntervalMs ?? 5000) / 1000} required /></label><label>Jitter (seconds)<input name="jitterSeconds" type="number" min={0} step="0.1" defaultValue={(editor.profile?.jitterMs ?? 0) / 1000} required /></label></div>
      <label>Absolute expiration (UTC, optional)<input name="expiresAt" type="datetime-local" defaultValue={localDate(editor.profile?.expiresAt)} /></label>
      <button className="primary" disabled={busy === "save"}>{busy === "save" ? "Saving…" : "Save profile"}</button>
    </form>}</dialog>
  </div>;
}

function localDate(value?: string | null) { return value ? new Date(value).toISOString().slice(0, 16) : ""; }
function duration(value: number) { return value >= 60000 ? `${value / 60000}m` : `${value / 1000}s`; }
function formatTime(value: string) { return new Date(value).toLocaleString(); }
function formatBytes(value: number) { return value >= 1024 * 1024 ? `${(value / 1024 / 1024).toFixed(1)} MiB` : `${Math.ceil(value / 1024)} KiB`; }
function message(cause: unknown) { return cause instanceof Error ? cause.message : "Request failed"; }
function saveBlob(blob: Blob, name: string) { const url = URL.createObjectURL(blob); const anchor = document.createElement("a"); anchor.href = url; anchor.download = name; anchor.click(); setTimeout(() => URL.revokeObjectURL(url), 0); }
