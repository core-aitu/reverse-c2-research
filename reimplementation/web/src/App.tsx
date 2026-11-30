import { type FormEvent, useCallback, useEffect, useState } from "react";
import { AiFunctionsScreen, AiProfilesScreen, AiSessionsScreen } from "./AI";
import { ArtifactsScreen, UpdatesScreen } from "./AdminCatalog";
import { AgentsScreen } from "./Agents";
import { BuildsScreen } from "./Builds";
import { NetworkScreen } from "./Network";
import { Documentation } from "./Documentation";
import { Login, useAuth } from "./auth";
import { CertificatesScreen, ListenersScreen, ModulesScreen, NotebooksScreen, ScriptsScreen, WordlistsScreen } from "./Catalog";
import { PipelinesScreen, ResourceScreen } from "./Management";
import { useEvents } from "./useEvents";
import type { Account, AuditEvent, Setting } from "./types";

type NavItem = { category: string; label: string; id: string; live?: boolean };

const navigation: NavItem[] = [
  { category: "Operations", label: "Listeners", id: "listeners", live: true },
  { category: "Operations", label: "Certificates", id: "certificates", live: true },
  { category: "Operations", label: "Implants", id: "implants", live: true },
  { category: "Operations", label: "Payload Pipelines", id: "pipelines", live: true },
  { category: "Operations", label: "Sessions", id: "sessions", live: true },
  { category: "Operations", label: "Scripts", id: "scripts", live: true },
  { category: "Operations", label: "Wordlists", id: "wordlists", live: true },
  { category: "Operations", label: "Modules", id: "modules", live: true },
  { category: "Operations", label: "Workflows", id: "notebooks", live: true },
  { category: "Operations", label: "Events", id: "events", live: true },
  { category: "Operations", label: "WinRM Sessions", id: "winrm", live: true },
  { category: "Infrastructure", label: "Tunnels", id: "tunnels", live: true },
  { category: "AI", label: "Profiles", id: "ai-profiles", live: true },
  { category: "AI", label: "Functions", id: "ai-functions", live: true },
  { category: "AI", label: "Sessions", id: "ai-sessions", live: true },
  { category: "Documentation", label: "Home", id: "docs-home", live: true },
  { category: "Documentation", label: "Docs", id: "docs", live: true },
  { category: "Documentation", label: "Index", id: "docs-index", live: true },
  { category: "Intel", label: "Network Map", id: "network-map", live: true },
  { category: "Intel", label: "Files", id: "files", live: true },
  { category: "Administration", label: "Users", id: "users", live: true },
  { category: "Administration", label: "Updates", id: "updates", live: true },
  { category: "Administration", label: "Settings", id: "settings", live: true },
];

export default function App() {
  const { identity, loading, logout } = useAuth();
  const [screen, setScreen] = useState("listeners");
  if (loading) return <div className="loading-screen">Restoring secure session…</div>;
  if (!identity) return <Login />;

  const selected = navigation.find((item) => item.id === screen) ?? navigation[0];
  const categories = [...new Set(navigation.map((item) => item.category))];
  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand"><div className="brand-mark small">SI</div><div><strong>Specter</strong><span>operator console</span></div></div>
        <nav aria-label="Primary navigation">
          {categories.map((category) => (
            <section key={category}>
              <h2>{category}</h2>
              {navigation.filter((item) => item.category === category).map((item) => (
                <button key={item.id} className={screen === item.id ? "active" : ""} onClick={() => setScreen(item.id)}>
                  <span>{item.label}</span>{item.live && <i title="Implemented" />}
                </button>
              ))}
            </section>
          ))}
        </nav>
        <div className="profile"><span>{identity.username}</span><small>{identity.roles.join(", ")}</small><button onClick={logout}>Sign out</button></div>
      </aside>
      <main className="workspace">
        <header><div><p className="eyebrow">{selected.category}</p><h1>{selected.label}</h1></div><span className="environment">isolated / linux</span></header>
        <Screen id={screen} item={selected} />
      </main>
    </div>
  );
}

function Screen({ id, item }: { id: string; item: NavItem }) {
  if (id === "events") return <Events />;
  if (id === "docs" || id === "docs-home") return <Documentation />;
  if (id === "docs-index") return <DocumentationIndex />;
  if (id === "settings") return <Settings />;
  if (id === "users") return <Users />;
  if (id === "pipelines") return <PipelinesScreen />;
  if (id === "sessions") return <AgentsScreen />;
  if (id === "implants") return <BuildsScreen />;
  if (id === "scripts") return <ScriptsScreen />;
  if (id === "wordlists") return <WordlistsScreen />;
  if (id === "listeners") return <ListenersScreen />;
  if (id === "certificates") return <CertificatesScreen />;
  if (id === "modules") return <ModulesScreen />;
  if (id === "notebooks") return <NotebooksScreen />;
  if (id === "ai-functions") return <AiFunctionsScreen />;
  if (id === "ai-profiles") return <AiProfilesScreen />;
  if (id === "ai-sessions") return <AiSessionsScreen />;
  if (id === "files") return <ArtifactsScreen />;
  if (id === "updates") return <UpdatesScreen />;
  if (id === "network-map") return <NetworkScreen />;
  return <ResourceScreen kind={id} title={item.label} />;
}

function Events() {
  const { request } = useAuth();
  const { events, status } = useEvents();
  const [error, setError] = useState("");
  const [beaconFilter, setBeaconFilter] = useState("");
  const [taskFilter, setTaskFilter] = useState("");
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("all");
  const [outcome, setOutcome] = useState("all");
  const [showRoutine, setShowRoutine] = useState(false);
  const [filtered, setFiltered] = useState<typeof events | null>(null);
  async function filter(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    const query = new URLSearchParams();
    if (beaconFilter) query.set("beaconId", beaconFilter);
    if (taskFilter) query.set("taskId", taskFilter);
    if (!query.toString()) { setFiltered(null); return; }
    try { setFiltered(await request<typeof events>(`/api/events/latest?${query}`)); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Audit filter failed"); }
  }
  const source = filtered ?? events;
  const routine = source.filter(isRoutineEvent);
  const meaningful = showRoutine ? source : source.filter((event) => !isRoutineEvent(event));
  const query = search.trim().toLowerCase();
  const displayed = meaningful.filter((event) => (category === "all" || eventCategory(event) === category) && (outcome === "all" || event.outcome.toLowerCase() === outcome) && (!query || [event.type, event.source, event.message, event.details, event.system].some((value) => value.toLowerCase().includes(query))));
  const failures = source.filter((event) => event.outcome.toLowerCase() !== "success").length;
  return <section className="panel event-console">
    <div className="panel-title"><div><h2>Events</h2><p>Readable operator timeline with live delivery, filtering and correlation context.</p></div><span className={`connection ${status === "live" ? "live" : "reconnecting"}`}>{status}</span></div>
    <div className="event-metrics"><article><strong>{meaningful.length}</strong><span>operator-relevant</span></article><article><strong>{source.filter((event) => eventCategory(event) === "task" && !isRoutineEvent(event)).length}</strong><span>task transitions</span></article><article><strong>{routine.length}</strong><span>routine events hidden</span></article><article className={failures ? "has-failures" : ""}><strong>{failures}</strong><span>non-success outcomes</span></article></div>
    <div className="event-controls"><label>Search<input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="command, beacon, operator or ID" /></label><label>Category<select value={category} onChange={(event) => setCategory(event.target.value)}><option value="all">All activity</option><option value="beacon">Beacon lifecycle</option><option value="task">Commands & tasks</option><option value="payload">Payloads & listeners</option><option value="access">Access & accounts</option><option value="system">System</option></select></label><label>Outcome<select value={outcome} onChange={(event) => setOutcome(event.target.value)}><option value="all">All outcomes</option><option value="success">Success</option><option value="failure">Failure</option></select></label><label className="event-toggle"><input type="checkbox" checked={showRoutine} onChange={(event) => setShowRoutine(event.target.checked)} />Show routine heartbeats and result receipts</label></div>
    <details className="event-correlation"><summary>Filter by exact beacon or task ID</summary><form className="inline-form audit-filter" onSubmit={filter}><label>Beacon ID<input value={beaconFilter} onChange={(event) => setBeaconFilter(event.target.value)} pattern="[A-Za-z0-9._:-]*" maxLength={128} /></label><label>Task ID<input value={taskFilter} onChange={(event) => setTaskFilter(event.target.value)} pattern="[A-Za-z0-9._:-]*" maxLength={128} /></label><button className="primary">Apply</button><button type="button" className="secondary" onClick={() => { setBeaconFilter(""); setTaskFilter(""); setFiltered(null); }}>Clear</button></form></details>
    {error && <p className="error">{error}</p>}
    <div className="event-feed">{displayed.map((event) => <article className="event-row" key={event.id}><div className={`event-icon ${eventCategory(event)}`}>{eventCategory(event).slice(0, 1).toUpperCase()}</div><div className="event-body"><div><strong>{eventTitle(event)}</strong><span className={`badge ${event.outcome.toLowerCase()}`}>{event.outcome}</span></div><p>{eventDescription(event)}</p><footer><time title={new Date(event.timestamp).toLocaleString()}>{relativeTime(event.timestamp)}</time><span>{event.source}</span><span>{event.system}</span><code>{event.message}</code></footer><details><summary>Raw event details</summary><dl><div><dt>Type</dt><dd>{event.type}</dd></div><div><dt>Event ID</dt><dd>{event.identifier}</dd></div><div><dt>Subject</dt><dd>{event.message || "—"}</dd></div><div><dt>Details</dt><dd>{event.details || "—"}</dd></div></dl></details></div></article>)}{!displayed.length && <div className="state empty">No events match these filters.</div>}</div>
  </section>;
}

function eventCategory(event: AuditEvent) {
  const type = event.type.toLowerCase();
  if (type.includes("task") || type.includes("script") || type.includes("module") || type.includes("workflow")) return "task";
  if (type.includes("agent") || type.includes("beacon")) return "beacon";
  if (type.includes("payload") || type.includes("listener") || type.includes("certificate") || type.includes("pipeline") || type.includes("release")) return "payload";
  if (type.includes("account") || type.includes("auth") || type.includes("token") || type.includes("user")) return "access";
  return "system";
}
function isRoutineEvent(event: AuditEvent) { return event.type === "AgentTaskResult" || (event.type === "AgentCheckin" && /^0 tasks$/i.test(event.details.trim())); }
function eventTitle(event: AuditEvent) {
  const titles: Record<string, string> = {
    AgentCheckin: "Beacon checked in", AgentEnrolled: "Beacon enrolled", AgentIdentityProvisioned: "Beacon payload provisioned", AgentDeleted: "Beacon session deleted",
    AgentTaskQueued: "Command queued", AgentTaskDispatched: "Command dispatched", AgentTaskAcknowledged: "Beacon acknowledged command", AgentTaskStarted: "Command started", AgentTaskResult: "Result receipt accepted", AgentTaskCompleted: "Command completed", AgentTaskFailed: "Command failed", AgentTaskCancelled: "Command cancelled", AgentTaskCancellationRequested: "Cancellation requested",
    BeaconPayloadDownloaded: "Personalized payload downloaded", BeaconBuildCreated: "Payload build created", BeaconReleasePublished: "Beacon release published", ListenerCreated: "Listener created", CertificateCreated: "Certificate created",
  };
  return titles[event.type] ?? event.type.replace(/([a-z])([A-Z])/g, "$1 $2");
}
function eventDescription(event: AuditEvent) {
  if (!event.details) return event.message || "No additional context";
  if (!event.message || event.details === event.message) return event.details;
  return `${event.message} · ${event.details}`;
}
function relativeTime(value: string) {
  const seconds = Math.max(0, Math.floor((Date.now() - new Date(value).getTime()) / 1000));
  if (seconds < 10) return "just now";
  if (seconds < 60) return `${seconds}s ago`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  return new Date(value).toLocaleDateString();
}

function DocumentationIndex() {
  const { request } = useAuth();
  const [status, setStatus] = useState<Record<string, unknown>>({});
  const load = () => request<Record<string, unknown>>("/api/Documentation/index-status").then(setStatus);
  useEffect(() => { void load(); }, [request]);
  return <section className="panel narrow"><div className="panel-title"><div><h2>Documentation index</h2><p>PostgreSQL trigram search for the first vertical slice.</p></div><span className="badge success">available</span></div><pre>{JSON.stringify(status, null, 2)}</pre><button className="primary" onClick={async () => { await request("/api/Documentation/index", { method: "POST" }); load(); }}>Rebuild index</button></section>;
}

function Settings() {
  const { request } = useAuth();
  const [settings, setSettings] = useState<Setting[]>([]);
  const [saved, setSaved] = useState(false);
  useEffect(() => { request<Setting[]>("/api/Settings").then(setSettings); }, [request]);
  return <section className="panel narrow"><div className="panel-title"><div><h2>Runtime settings</h2><p>Versioned management-plane configuration.</p></div>{saved && <span className="badge success">saved</span>}</div>
    <div className="form-grid">{settings.map((setting, index) => <label key={setting.key}>{setting.key}<input value={setting.value} onChange={(event) => setSettings((current) => current.map((item, currentIndex) => currentIndex === index ? { ...item, value: event.target.value } : item))}/></label>)}</div>
    <button className="primary" onClick={async () => { await request("/api/Settings", { method: "PUT", body: JSON.stringify(settings) }); setSaved(true); window.setTimeout(() => setSaved(false), 1800); }}>Save settings</button>
  </section>;
}

function Users() {
  const { request, identity } = useAuth();
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [showForm, setShowForm] = useState(false);
  const [error, setError] = useState("");
  const load = useCallback(() => request<Account[]>("/api/Accounts").then(setAccounts), [request]);
  useEffect(() => { void load().catch((cause) => setError(cause instanceof Error ? cause.message : "Unable to load accounts")); }, [load]);

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setError("");
    const form = event.currentTarget;
    const data = new FormData(form);
    try {
      await request("/api/Accounts", { method: "POST", body: JSON.stringify({
        username: String(data.get("username")), password: String(data.get("password")),
        enabled: true, roles: [String(data.get("role"))],
      }) });
      form.reset(); setShowForm(false); await load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Unable to create account"); }
  }

  async function remove(username: string) {
    setError("");
    try { await request(`/api/Accounts/${encodeURIComponent(username)}`, { method: "DELETE" }); await load(); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Unable to delete account"); }
  }

  return <section className="panel"><div className="panel-title"><div><h2>Accounts</h2><p>Role-aware identities with password policy, self-delete prevention and last-admin protection.</p></div><div className="button-row"><span className="badge">{accounts.length} users</span><button className="primary" onClick={() => setShowForm((value) => !value)}>{showForm ? "Close" : "New account"}</button></div></div>
    {showForm && <form className="inline-form" onSubmit={create}>
      <label>Username<input name="username" required minLength={1} maxLength={32} autoComplete="off" /></label>
      <label>Password<input name="password" type="password" required minLength={12} maxLength={256} autoComplete="new-password" /></label>
      <label>Role<select name="role" defaultValue="viewer"><option value="viewer">Viewer</option><option value="operator">Operator</option><option value="admin">Administrator</option></select></label>
      <button className="primary">Create</button>
    </form>}
    {error && <p className="error" role="alert">{error}</p>}
    <div className="card-grid">{accounts.map((account) => <article className="account-card" key={account.username}><div className="avatar">{account.username.slice(0,2).toUpperCase()}</div><div><strong>{account.username}</strong><span>{account.roles.join(", ")}</span></div><i className={account.enabled ? "enabled" : "disabled"}/>{account.username !== identity?.username && <button className="danger-link" onClick={() => remove(account.username)}>Delete</button>}</article>)}</div>
  </section>;
}
