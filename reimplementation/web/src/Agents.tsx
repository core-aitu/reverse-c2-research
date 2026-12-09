import { type FormEvent, type KeyboardEvent, useCallback, useEffect, useRef, useState } from "react";
import { useAuth } from "./auth";
import type { EnrollmentTokenCreated, EnrollmentTokenInfo, GatewayTaskDetail, GatewayTaskView, ObjectInfo, SessionView, TaskOutputChunk, TaskOutputEnvelope } from "./types";

export function AgentsScreen() {
  const { request, identity } = useAuth();
  const [sessions, setSessions] = useState<SessionView[]>([]);
  const [tasks, setTasks] = useState<GatewayTaskView[]>([]);
  const [selectedSession, setSelectedSession] = useState("");
  const [error, setError] = useState("");
  const canManage = identity?.permissions.includes("sessions.manage") ?? false;

  const load = useCallback(async () => {
    const values = await request<SessionView[]>("/api/gateway/sessions");
    setSessions(values);
    setSelectedSession((current) => values.some((session) => session.id === current) ? current : values[0]?.id || "");
  }, [request]);

  const loadTasks = useCallback(async () => {
    if (selectedSession && canManage) setTasks(await request<GatewayTaskView[]>(`/api/gateway/sessions/${encodeURIComponent(selectedSession)}/tasks`));
    else setTasks([]);
  }, [canManage, request, selectedSession]);

  useEffect(() => {
    void load().catch((cause) => setError(message(cause)));
    const timer = window.setInterval(() => void load().catch(() => undefined), 5000);
    return () => window.clearInterval(timer);
  }, [load]);
  useEffect(() => {
    void loadTasks().catch((cause) => setError(message(cause)));
    const timer = window.setInterval(() => void loadTasks().catch(() => undefined), 2000);
    return () => window.clearInterval(timer);
  }, [loadTasks]);

  async function terminate(session: SessionView) {
    if (!window.confirm(`Terminate ${displayName(session)}? Active tasks will be cancelled and the implant credentials revoked.`)) return;
    setError("");
    try {
      await request(`/api/gateway/sessions/${encodeURIComponent(session.id)}/terminate`, { method: "POST", body: "{}" });
      await load();
      await loadTasks();
    } catch (cause) { setError(message(cause)); }
  }

  async function remove(session: SessionView) {
    if (!window.confirm(`Delete ${displayName(session)}? Credentials will be revoked, active tasks cancelled, and the session removed from this list.`)) return;
    setError("");
    try {
      await request(`/api/gateway/sessions/${encodeURIComponent(session.id)}`, { method: "DELETE" });
      await load();
      setTasks([]);
    } catch (cause) { setError(message(cause)); }
  }

  async function cancelTask(task: GatewayTaskView) {
    if (!window.confirm(`Request cancellation for task ${task.id}?`)) return;
    try {
      await request(`/api/gateway/sessions/${encodeURIComponent(task.agentId)}/tasks/${encodeURIComponent(task.id)}/cancel`, { method: "POST", body: "{}" });
      await loadTasks();
    } catch (cause) { setError(message(cause)); }
  }

  const selected = sessions.find((session) => session.id === selectedSession);
  return <div className="stack">
    {error && <div className="state error" role="alert">{error}</div>}
    <section className="panel" data-testid="real-beacons">
      <div className="session-tabs">{sessions.map((session) => <button className={selectedSession === session.id ? "selected" : ""} onClick={() => setSelectedSession(session.id)} key={session.id}><strong>{displayName(session)}</strong><span><i className={`health-dot ${session.health}`} /> {session.health}</span></button>)}</div>
      {!sessions.length && <div className="state empty">No sessions yet.</div>}
      {selected && <div className="agent-detail-grid">
        <article><small>Platform</small><strong>{selected.os || "unknown"} / {selected.architecture || "unknown"}</strong></article>
        <article><small>State</small><strong>{selected.state}</strong></article>
        <article><small>Last check-in</small><strong>{formatTime(selected.lastCheckin)}</strong></article>
        <article><small>First seen</small><strong>{formatTime(selected.firstSeen)}</strong></article>
      </div>}
      {selected && canManage && <SessionMetadata session={selected} reload={load} reportError={setError} />}
      {selected && canManage && <div className="button-row destructive-actions">{selected.state !== "terminated" && <button className="danger" onClick={() => terminate(selected)}>Terminate session</button>}<button className="danger" onClick={() => remove(selected)}>Delete session</button></div>}
      {selected && canManage && selected.state === "active" && <CommandConsole agent={selected} tasks={tasks} reloadTasks={loadTasks} reportError={setError} />}
      {!!selected && canManage && <section className="task-activity"><div className="section-heading"><h3>Activity</h3><span className="badge">{tasks.length}</span></div>
        <div className="task-list">{tasks.slice(0, 100).map((task) => <article className="task-row" key={task.id}>
          <div className="task-main"><strong>{task.summary || task.kind}</strong><span>{formatTime(task.createdAt)} · {friendlyKind(task.kind)}</span>{task.error && <small className="task-error">{task.error.code}: {task.error.message}</small>}</div>
          <div className="task-facts"><span className={`badge ${task.status === "completed" ? "success" : task.status === "failed" || task.status === "cancelled" ? "failure" : ""}`}>{task.status}</span>{task.exitCode !== undefined && <span>exit {task.exitCode}</span>}{task.durationMs !== undefined && <span>{formatDuration(task.durationMs)}</span>}{(task.stdoutBytes || task.stderrBytes) > 0 && <span>{formatBytes(task.stdoutBytes + task.stderrBytes)} output</span>}{task.truncated && <span className="badge failure">truncated</span>}</div>
          {["queued", "leased", "running"].includes(task.status) && <button className="danger-link" onClick={() => cancelTask(task)}>Cancel</button>}
        </article>)}{!tasks.length && <div className="state empty">No commands have been sent to this beacon yet.</div>}</div>
      </section>}
    </section>

  </div>;
}

function SessionMetadata({ session, reload, reportError }: { session: SessionView; reload: () => Promise<void>; reportError: (value: string) => void }) {
  const { request } = useAuth();
  const [nickname, setNickname] = useState(session.nickname);
  const [notes, setNotes] = useState(session.notes);
  const [busy, setBusy] = useState(false);
  useEffect(() => { setNickname(session.nickname); setNotes(session.notes); }, [session.id, session.nickname, session.notes]);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true); reportError("");
    try {
      await request(`/api/gateway/sessions/${encodeURIComponent(session.id)}/metadata`, {
        method: "PUT",
        body: JSON.stringify({ nickname: nickname.trim(), notes: notes.trim() }),
      });
      await reload();
    } catch (cause) { reportError(message(cause)); }
    finally { setBusy(false); }
  }

  return <form className="session-metadata" onSubmit={save}>
    <label>Nickname<input value={nickname} onChange={(event) => setNickname(event.target.value)} maxLength={128} placeholder={session.name} /></label>
    <label>Notes<input value={notes} onChange={(event) => setNotes(event.target.value)} maxLength={4096} placeholder="Optional" /></label>
    <button className="secondary" disabled={busy}>{busy ? "Saving…" : "Save"}</button>
  </form>;
}

type CommandConsoleProps = {
  agent: SessionView;
  tasks: GatewayTaskView[];
  reloadTasks: () => Promise<void>;
  reportError: (value: string) => void;
};

function CommandConsole({ agent, tasks, reloadTasks, reportError }: CommandConsoleProps) {
  const { request, download } = useAuth();
  const [mode, setMode] = useState<"exec" | "sh" | "cmd" | "powershell">(() => preferredMode(agent));
  const [command, setCommand] = useState("");
  const [history, setHistory] = useState<string[]>([]);
  const [historyIndex, setHistoryIndex] = useState(-1);
  const [selectedTask, setSelectedTask] = useState("");
  const [detail, setDetail] = useState<GatewayTaskDetail | null>(null);
  const [chunks, setChunks] = useState<TaskOutputChunk[]>([]);
  const [archivedOutput, setArchivedOutput] = useState({ stdout: "", stderr: "" });
  const [streamState, setStreamState] = useState("idle");
  const [busy, setBusy] = useState(false);
  const lastChunk = useRef(-1);
  const transcript = useRef<HTMLDivElement>(null);
  const [clearedAt, setClearedAt] = useState(0);
  const supports = (value: string) => agent.capabilities.includes(value);

  const loadDetail = useCallback(async (taskID: string) => {
    if (!taskID) { setDetail(null); return; }
    const value = await request<GatewayTaskDetail>(`/api/gateway/sessions/${encodeURIComponent(agent.id)}/tasks/${encodeURIComponent(taskID)}`);
    setDetail(value);
  }, [agent.id, request]);

  useEffect(() => {
    setSelectedTask(""); setDetail(null); setChunks([]); setArchivedOutput({ stdout: "", stderr: "" }); setMode(preferredMode(agent)); setCommand(""); setHistoryIndex(-1); setClearedAt(0); lastChunk.current = -1;
  }, [agent.id]);

  useEffect(() => {
    if (!selectedTask && tasks[0] && clearedAt === 0) setSelectedTask(tasks[0].id);
  }, [clearedAt, selectedTask, tasks]);

  const archivedOutputKey = (detail?.outputs ?? []).map((value) => `${value.stream}:${value.object.id}`).sort().join("|");
  useEffect(() => {
    let stale = false;
    if (!archivedOutputKey || !detail?.outputs?.length) {
      setArchivedOutput({ stdout: "", stderr: "" });
      return () => { stale = true; };
    }
    const outputs = detail.outputs;
    void Promise.all(outputs.map(async (value) => {
      const blob = await download(`/api/objects/${encodeURIComponent(value.object.id)}/content`);
      const content = new TextDecoder().decode(await blob.arrayBuffer());
      return [value.stream, content] as const;
    })).then((values) => {
      if (stale) return;
      const next = { stdout: "", stderr: "" };
      for (const [stream, content] of values) {
        if (stream === "stdout" || stream === "stderr") next[stream] = content;
      }
      setArchivedOutput(next);
    }).catch((cause) => { if (!stale) reportError(message(cause)); });
    return () => { stale = true; };
  }, [archivedOutputKey, download, reportError]);

  useEffect(() => {
    if (!selectedTask) return;
    void loadDetail(selectedTask).catch((cause) => reportError(message(cause)));
    const timer = window.setInterval(() => void loadDetail(selectedTask).catch(() => undefined), 2000);
    return () => window.clearInterval(timer);
  }, [loadDetail, reportError, selectedTask]);

  useEffect(() => {
    if (!selectedTask) { setStreamState("idle"); return; }
    let closed = false;
    let socket: WebSocket | undefined;
    let reconnect: number | undefined;
    let attempts = 0;
    async function connect() {
      try {
        setStreamState(attempts ? "reconnecting" : "connecting");
        const response = await request<{ ticket: string }>(`/api/gateway/sessions/${encodeURIComponent(agent.id)}/tasks/${encodeURIComponent(selectedTask)}/output-ticket`, { method: "POST", body: "{}" });
        if (closed) return;
        const scheme = location.protocol === "https:" ? "wss" : "ws";
        socket = new WebSocket(`${scheme}://${location.host}/api/gateway/task-output?ticket=${encodeURIComponent(response.ticket)}&taskId=${encodeURIComponent(selectedTask)}&after=${lastChunk.current}`);
        socket.onopen = () => { attempts = 0; setStreamState("live"); };
        socket.onmessage = (event) => {
          const envelope = JSON.parse(String(event.data)) as TaskOutputEnvelope;
          const chunk = normalizeChunk(envelope);
          if (!chunk || chunk.taskId !== selectedTask) return;
          lastChunk.current = Math.max(lastChunk.current, chunk.sequence ?? chunk.index);
          setChunks((current) => {
            const key = `${chunk.stream}:${chunk.index}`;
            const byKey = new Map(current.map((value) => [`${value.stream}:${value.index}`, value]));
            byKey.set(key, chunk);
            return [...byKey.values()].sort((left, right) => left.index - right.index || left.stream.localeCompare(right.stream));
          });
        };
        socket.onclose = () => {
          if (closed) return;
          setStreamState("reconnecting"); attempts += 1;
          reconnect = window.setTimeout(connect, Math.min(1000 * 2 ** attempts, 10000));
        };
      } catch {
        if (!closed) { setStreamState("reconnecting"); attempts += 1; reconnect = window.setTimeout(connect, Math.min(1000 * 2 ** attempts, 10000)); }
      }
    }
    setChunks([]); lastChunk.current = -1; void connect();
    return () => { closed = true; if (reconnect) window.clearTimeout(reconnect); socket?.close(); };
  }, [agent.id, request, selectedTask]);

  async function queue(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); reportError("");
    const form = event.currentTarget;
    const data = new FormData(form);
    const timeoutSeconds = Math.max(1, Math.min(300, Number(data.get("timeout")) || 60));
    const env = parseEnvironment(String(data.get("environment") ?? ""));
    const cwd = String(data.get("cwd") ?? "").trim();
    const value = command.trim();
    const payload = mode === "exec"
      ? { executable: value, args: lines(String(data.get("arguments") ?? "")), ...(cwd && { cwd }), ...(Object.keys(env).length && { env }) }
      : { interpreter: mode, command: value, ...(cwd && { cwd }), ...(Object.keys(env).length && { env }) };
    const now = Date.now();
    try {
      const task = await request<GatewayTaskView>(`/api/gateway/sessions/${encodeURIComponent(agent.id)}/tasks`, {
        method: "POST",
        body: JSON.stringify({ version: 2, idempotencyKey: `ui-command-${now}`, kind: mode === "exec" ? "exec" : "shell", payload, deadline: new Date(now + timeoutSeconds * 1000 + 60_000).toISOString(), timeoutMs: timeoutSeconds * 1000 }),
      });
      setSelectedTask(task.id); setChunks([]); setArchivedOutput({ stdout: "", stderr: "" }); lastChunk.current = -1;
      setHistory((current) => [value, ...current.filter((item) => item !== value)].slice(0, 50));
      setHistoryIndex(-1); setCommand(""); form.reset();
      await reloadTasks();
    } catch (cause) { reportError(message(cause)); }
    finally { setBusy(false); }
  }

  async function requestFile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setBusy(true); reportError("");
    const form = event.currentTarget;
    const path = String(new FormData(form).get("path") ?? "").trim();
    const now = Date.now();
    try {
      const task = await request<GatewayTaskView>(`/api/gateway/sessions/${encodeURIComponent(agent.id)}/tasks`, {
        method: "POST",
        body: JSON.stringify({ version: 2, idempotencyKey: `ui-file-${now}`, kind: "file-download", payload: { path }, deadline: new Date(now + 360_000).toISOString(), timeoutMs: 300_000 }),
      });
      setSelectedTask(task.id); await reloadTasks(); form.reset();
    } catch (cause) { reportError(message(cause)); }
    finally { setBusy(false); }
  }

  async function saveObject(value: ObjectInfo) {
    try { saveBlob(await download(`/api/objects/${encodeURIComponent(value.id)}/content`), value.name || `${value.kind}-${value.id}`); }
    catch (cause) { reportError(message(cause)); }
  }

  const liveStdout = chunks.filter((value) => value.stream === "stdout").map(chunkText).join("");
  const liveStderr = chunks.filter((value) => value.stream === "stderr").map(chunkText).join("");
  const stdout = liveStdout || archivedOutput.stdout;
  const stderr = liveStderr || archivedOutput.stderr;
  const objects = detailObjects(detail);
  const selectedExecutorAvailable = mode === "exec" ? supports("exec") : supports(`shell:${mode}`);
  const prompt = mode === "powershell" ? "PS>" : mode === "cmd" ? "C:\\>" : mode === "sh" ? "$" : "RUN>";
  const commandPlaceholder = mode === "powershell" ? "Get-ComputerInfo | Select-Object WindowsProductName,OsVersion" : mode === "cmd" ? "whoami && hostname" : mode === "sh" ? "whoami && hostname" : agent.os === "windows" ? "C:\\Windows\\System32\\whoami.exe" : "/usr/bin/id";
  function navigateHistory(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
    event.preventDefault();
    if (!history.length) return;
    const next = event.key === "ArrowUp" ? Math.min(historyIndex + 1, history.length - 1) : Math.max(historyIndex - 1, -1);
    setHistoryIndex(next); setCommand(next < 0 ? "" : history[next]);
  }
  const visibleTasks = tasks.filter((task) => new Date(task.createdAt).getTime() >= clearedAt).slice(0, 40).reverse();
  useEffect(() => {
    const node = transcript.current;
    if (node) node.scrollTop = node.scrollHeight;
  }, [chunks, selectedTask, tasks.length, stdout, stderr]);
  return <section className="command-console" data-testid="command-console">
    <div className="terminal-toolbar"><div><strong>{displayName(agent)}</strong><span>{agent.os}/{agent.architecture}</span></div><label>Executor<select aria-label="Executor" value={mode} onChange={(event) => { setMode(event.target.value as typeof mode); setCommand(""); }}><option value="powershell" disabled={!supports("shell:powershell")}>PowerShell</option><option value="cmd" disabled={!supports("shell:cmd")}>cmd.exe</option><option value="sh" disabled={!supports("shell:sh")}>sh</option><option value="exec" disabled={!supports("exec")}>Direct executable</option></select></label><span className={`connection ${streamState === "live" || streamState === "idle" ? "live" : "reconnecting"}`}>{streamState === "idle" ? "ready" : streamState}</span><button className="terminal-clear" type="button" onClick={() => { setClearedAt(Date.now()); setSelectedTask(""); setChunks([]); }}>clear</button></div>
    <div className="terminal-screen" ref={transcript} role="log" aria-live="polite">
      {visibleTasks.map((task) => <article className={`terminal-entry ${selectedTask === task.id ? "selected" : ""}`} key={task.id}>
        <button type="button" className="terminal-entry-command" onClick={() => setSelectedTask(task.id)}><span className="terminal-entry-prompt">{taskPrompt(task)}</span><code>{task.summary || task.kind}</code><span className={`terminal-state ${task.status}`}>{task.status}</span></button>
        {selectedTask === task.id && <div className="terminal-entry-output"><pre>{stdout || (!stderr ? task.status === "queued" ? "queued — waiting for beacon callback…" : task.status === "leased" || task.status === "running" ? "running — waiting for output…" : "(no output)" : "")}{stderr && `${stdout ? "\n" : ""}[stderr]\n${stderr}`}</pre><footer><span>{detail?.result?.exitCode !== undefined ? `exit ${detail.result.exitCode}` : task.exitCode !== undefined ? `exit ${task.exitCode}` : task.status}</span><span>{formatBytes((detail?.result?.stdoutBytes ?? task.stdoutBytes) + (detail?.result?.stderrBytes ?? task.stderrBytes))}</span>{(detail?.result?.durationMs ?? task.durationMs) !== undefined && <span>{formatDuration((detail?.result?.durationMs ?? task.durationMs)!)}</span>}{(detail?.result?.truncated ?? task.truncated) && <span className="failure-text">truncated</span>}</footer></div>}
      </article>)}
      {!visibleTasks.length && <div className="terminal-empty">No local transcript. Type a command below.</div>}
    </div>
    <form className="terminal-command-form" onSubmit={queue}>
      <label className="terminal-prompt"><span>{prompt}</span><input aria-label={mode === "exec" ? "Executable" : "Command"} name="command" value={command} onChange={(event) => { setCommand(event.target.value); setHistoryIndex(-1); }} onKeyDown={navigateHistory} required autoFocus autoComplete="off" spellCheck={false} placeholder={commandPlaceholder} /></label>
      <button className="primary terminal-run" disabled={busy || !agent.enabled || !selectedExecutorAvailable}>{busy ? "Sending…" : "Send"}</button>
      <details className="command-advanced"><summary>Process options</summary><div>
        {mode === "exec" && <label>Arguments (one per line)<textarea aria-label="Arguments (one per line)" name="arguments" rows={3} placeholder={"--version\n--verbose"} /></label>}
        <label>Working directory<input name="cwd" autoComplete="off" placeholder="optional" /></label><label>Timeout (seconds)<input name="timeout" type="number" min={1} max={300} defaultValue={60} /></label>
        <label>Environment overlay (KEY=value)<textarea name="environment" rows={2} placeholder={agent.os === "windows" ? "TEMP=C:\\Temp" : "LANG=C"} /></label>
      </div></details>
    </form>
    <details className="terminal-transfer"><summary>Retrieve a file from the beacon</summary><form className="file-request-form" onSubmit={requestFile}><label>Remote file path<input name="path" required autoComplete="off" placeholder={agent.os === "windows" ? "C:\\Users\\Public\\report.txt" : "/var/tmp/report.txt"} /></label><button className="secondary" disabled={busy || !agent.enabled || !supports("file-download")}>Retrieve file</button></form></details>
    {!!objects.length && <div className="object-results"><h4>Retrieved files</h4>{objects.map((value) => <button className="secondary" onClick={() => saveObject(value)} key={value.id}>Download {value.name || value.kind} · {formatBytes(value.size)}</button>)}</div>}
  </section>;
}

function preferredMode(agent: SessionView): "exec" | "sh" | "cmd" | "powershell" {
  if (agent.os.toLowerCase() === "windows" && agent.capabilities.includes("shell:powershell")) return "powershell";
  if (agent.capabilities.includes("shell:sh")) return "sh";
  if (agent.capabilities.includes("shell:cmd")) return "cmd";
  return "exec";
}

function normalizeChunk(envelope: TaskOutputEnvelope): TaskOutputChunk | null {
  const value = envelope.payload ?? envelope;
  if (!value.taskId || (value.stream !== "stdout" && value.stream !== "stderr") || typeof value.index !== "number") return null;
  return { ...value, sequence: envelope.id ?? value.sequence } as TaskOutputChunk;
}
function chunkText(value: TaskOutputChunk) {
  const encoded = value.text ?? value.data ?? "";
  if (value.encoding !== "base64") return encoded;
  try { const binary = atob(encoded); return new TextDecoder().decode(Uint8Array.from(binary, (character) => character.charCodeAt(0))); }
  catch { return "[invalid output chunk]"; }
}
function lines(value: string) { return value.split(/\r?\n/).map((item) => item.trim()).filter(Boolean); }
function parseEnvironment(value: string) {
  const result: Record<string, string> = {};
  for (const line of lines(value)) { const separator = line.indexOf("="); if (separator > 0) result[line.slice(0, separator)] = line.slice(separator + 1); }
  return result;
}
function detailObjects(value: GatewayTaskDetail | null) {
  if (!value) return [];
  const objects = (value.outputs ?? []).map((output) => output.object);
  if (value.result?.object && !objects.some((item) => item.id === value.result?.object?.id)) objects.push(value.result.object);
  return objects;
}
function taskPrompt(task: GatewayTaskView) {
  if (task.kind === "shell") {
    const interpreter = task.summary.split(">")[0]?.toLowerCase();
    if (interpreter === "powershell") return "PS>";
    if (interpreter === "cmd") return "C:\\>";
    return "$";
  }
  if (task.kind === "file-download") return "GET>";
  return "RUN>";
}
function friendlyKind(value: GatewayTaskView["kind"]) { return ({ shell: "command", exec: "executable", "file-download": "file retrieval", echo: "health check", "system-info": "system info", sleep: "delay" } as Record<string, string>)[value] ?? value; }
function formatDuration(value: number) { return value >= 1000 ? `${(value / 1000).toFixed(value >= 10_000 ? 0 : 1)}s` : `${value}ms`; }
function formatBytes(value: number) { if (value < 1024) return `${value} B`; return value >= 1024 * 1024 ? `${(value / 1024 / 1024).toFixed(1)} MiB` : `${(value / 1024).toFixed(1)} KiB`; }
function saveBlob(blob: Blob, name: string) { const url = URL.createObjectURL(blob); const anchor = document.createElement("a"); anchor.href = url; anchor.download = name; anchor.click(); URL.revokeObjectURL(url); }

export function EnrollmentTokensScreen() {
  const { request } = useAuth();
  const [tokens, setTokens] = useState<EnrollmentTokenInfo[]>([]);
  const [created, setCreated] = useState<EnrollmentTokenCreated | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(() => request<EnrollmentTokenInfo[]>("/api/gateway/sessions/enrollment-tokens").then(setTokens), [request]);
  useEffect(() => { void load().catch((cause) => setError(message(cause))); }, [load]);

  async function create() {
    setCreated(null); setError("");
    try {
      const value = await request<EnrollmentTokenCreated>("/api/gateway/sessions/enrollment-tokens", { method: "POST", body: JSON.stringify({ ttlSeconds: 600 }) });
      setCreated(value);
      await load();
    } catch (cause) { setError(message(cause)); }
  }

  return <section className="panel narrow" data-testid="enrollment-tokens"><div className="panel-title"><div><h2>One-use enrollment tokens</h2><p>The secret is returned once, never persisted by the browser and never returned by the list endpoint.</p></div><button className="primary" onClick={create}>Create 10-minute token</button></div>
    {error && <div className="state error" role="alert">{error}</div>}
    {created && <div className="one-time-secret" role="status"><strong>Copy this secret now</strong><code data-sensitive="true">{created.token}</code><p>It cannot be displayed again.</p><button className="secondary" onClick={() => setCreated(null)}>I stored it — hide secret</button></div>}
    <div className="table-wrap"><table><thead><tr><th>ID</th><th>Created</th><th>Expires</th><th>Status</th><th>Created by</th></tr></thead><tbody>{tokens.map((token) => <tr key={token.id}><td><code>{token.id}</code></td><td>{formatTime(token.createdAt)}</td><td>{formatTime(token.expiresAt)}</td><td><span className={`badge ${token.usedAt ? "" : new Date(token.expiresAt) > new Date() ? "success" : "failure"}`}>{token.usedAt ? "used" : new Date(token.expiresAt) > new Date() ? "available" : "expired"}</span></td><td>{token.createdBy}</td></tr>)}{!tokens.length && <tr><td colSpan={5} className="empty">No enrollment tokens have been created.</td></tr>}</tbody></table></div>
  </section>;
}

function displayName(session: SessionView) { return session.nickname || session.name || session.id; }
function formatTime(value: string | null | undefined) { return value ? new Date(value).toLocaleString() : "—"; }
function message(cause: unknown) { return cause instanceof Error ? cause.message : "Request failed"; }
