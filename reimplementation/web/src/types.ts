export type Identity = {
  username: string;
  roles: string[];
  permissions: string[];
};

export type AuthResponse = {
  username: string;
  enabled: boolean;
  roles: string[];
  permissions: string[];
  jwtToken: string;
  expiresAt: string;
};

export type DocumentationEntry = {
  name: string;
  contents: string;
  children: DocumentationEntry[];
};

export type SearchResult = {
  path: string;
  title: string;
  content: string;
  score: number;
};

export type AuditEvent = {
  id: number;
  identifier: string;
  timestamp: string;
  type: string;
  source: string;
  outcome: string;
  system: string;
  message: string;
  details: string;
};

export type EventEnvelope = {
  id: number;
  type: string;
  occurredAt: string;
  version: number;
  payload: AuditEvent;
};

export type Setting = { key: string; value: string };

export type Account = {
  username: string;
  enabled: boolean;
  roles: string[];
};

export type Resource = {
  kind: string;
  key: string;
  name: string;
  description: string;
  status: string;
  spec: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type Adapter = {
  name: string;
  category: string;
  mode: "fixture" | "real";
  enabled: boolean;
  endpoint: string;
  status: string;
  lastError: string;
  checkedAt: string | null;
  config: Record<string, unknown>;
  updatedAt: string;
};

export type Job = {
  id: string;
  kind: string;
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  input: Record<string, unknown>;
  output?: Record<string, unknown>;
  error: string;
  attempt: number;
  maxAttempts: number;
  cancelRequested: boolean;
  requestedBy: string;
  createdAt: string;
  startedAt: string | null;
  completedAt: string | null;
};

export type SessionView = {
  id: string;
  name: string;
  nickname: string;
  notes: string;
  state: "pending" | "active" | "terminated";
  source: "real";
  protocolVersion: number;
  buildVersion: string;
  capabilities: string[];
  architecture: string;
  os: string;
  generation: number;
  enabled: boolean;
  terminatedAt?: string;
  terminatedBy?: string;
  firstSeen: string;
  lastCheckin: string | null;
  nextExpectedCheckin: string | null;
  health: "online" | "degraded" | "offline" | "pending" | "terminated";
  intervalMs: number;
  lastSequence: number;
  lastCursor: number;
};

export type GatewayListener = {
  endpoint: string;
  portMin: number;
  portMax: number;
  tlsConfigured: boolean;
  ready: boolean;
  status: "online" | "degraded" | "offline";
};

export type GatewayTaskView = {
  id: string;
  agentId: string;
  correlationId: string;
  version: number;
  idempotencyKey: string;
  kind: "echo" | "system-info" | "sleep" | "exec" | "shell" | "file-download";
  summary: string;
  status: "queued" | "leased" | "running" | "completed" | "failed" | "cancelled";
  leaseUntil?: string;
  deadline: string;
  timeoutMs: number;
  cancelRequestedAt?: string;
  startedAt?: string;
  dispatchCount: number;
  retries: number;
  exitCode?: number;
  durationMs?: number;
  stdoutBytes: number;
  stderrBytes: number;
  truncated: boolean;
  error?: { code: string; message: string; retryable: boolean };
  createdAt: string;
  completedAt?: string;
};

export type ObjectInfo = {
  id: string;
  kind: string;
  name: string;
  sha256: string;
  mediaType: string;
  size: number;
  createdAt: string;
};

export type CommandResult = {
  exitCode?: number;
  durationMs?: number;
  stdoutBytes?: number;
  stderrBytes?: number;
  truncated?: boolean;
  stdoutObjectId?: string;
  stderrObjectId?: string;
  objectId?: string;
  object?: ObjectInfo;
};

export type GatewayTaskDetail = GatewayTaskView & {
  payload?: Record<string, unknown>;
  result?: CommandResult;
  outputs?: Array<{ stream: "stdout" | "stderr"; object: ObjectInfo; byteCount: number; truncated: boolean }>;
};

export type TaskOutputChunk = {
  taskId: string;
  stream: "stdout" | "stderr";
  index: number;
  sequence?: number;
  text?: string;
  data?: string;
  encoding?: "utf8" | "base64";
  eof?: boolean;
  truncated?: boolean;
};

export type TaskOutputEnvelope = {
  id?: number;
  type?: string;
  payload?: TaskOutputChunk;
} & Partial<TaskOutputChunk>;

export type ImplantProfile = {
  id: string;
  name: string;
  listenerPrefix: string;
  callbackIntervalMs: number;
  jitterMs: number;
  expiresAt: string | null;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  buildCount: number;
  lastBuiltAt: string | null;
};

export type ImplantBuild = {
  id: string;
  implantId: string;
  target: "windows-amd64-exe";
  status: "building" | "ready" | "failed";
  agentId?: string;
  templateSha256?: string;
  configSha256?: string;
  outputSha256?: string;
  outputSize: number;
  profileSnapshot: ImplantProfile;
  manifest: Record<string, unknown>;
  error?: string;
  createdBy: string;
  createdAt: string;
  completedAt?: string;
};

export type ImplantTemplate = {
  version: "7.0.0-lab";
  target: "windows-amd64-exe";
  sha256: string;
  size: number;
  ready: boolean;
};

export type EnrollmentTokenInfo = {
  id: string;
  expiresAt: string;
  usedAt?: string;
  createdBy: string;
  createdAt: string;
};

export type EnrollmentTokenCreated = EnrollmentTokenInfo & { token: string };

export type SpecterScript = {
  identifier: string;
  name: string;
  description: string;
  documentation: string;
  scriptBlock: string;
  version: number;
  isPremium: boolean;
  labels: string[];
  enabled: boolean;
};

export type Wordlist = {
  id: number;
  name: string;
  description: string;
  tags: string[];
  content: string;
  entryCount: number;
  createdAt: string;
  updatedAt: string;
};

export type Listener = {
  prefix: string;
  enabled: boolean;
  certificateName: string;
  runtime: boolean;
  status: "online" | "starting" | "disabled" | "error";
  runtimeError: string;
};

export type CertificateInfo = {
  name: string;
  country: string;
  state: string;
  locality: string;
  organization: string;
  organizationalUnit: string;
  commonName: string;
  start: string;
  end: string;
  fingerprintSha256: string;
  hasPrivateKey: boolean;
};

export type SpecterModule = {
  name: string;
  version: string;
  runtimeVersion: string;
  cmdlets: string[];
};

export type NotebookCell = {
  type: "markdown" | "code";
  contents: string;
};

export type PowerShellNotebook = {
  id: number;
  notebookId: string;
  name: string;
  description: string;
  timeCreated: string;
  timeUpdated: string;
  cells: NotebookCell[];
};

export type AiAgentDefinition = {
  id: number;
  agentId: string;
  name: string;
  description: string;
  prompt: string;
  includeSpecterScripts: boolean;
  accessibleFunctions: string[];
};

export type AiFunctionDefinition = {
  functionId: string;
  name: string;
  description: string;
  documentation: string;
  approvalLevel: "Low" | "Medium" | "High";
  definition: string;
};

export type RunAiFunctionResult = { succeeded: boolean; output: string };

export type AiSession = {
  sessionId: string;
  name: string;
  agents: AiAgentDefinition[];
  modelType: string;
  modelName: string;
  toolApprovalPolicy: "AutoApproveAll" | "AutoApproveLow" | "AutoApproveMedium" | "AutoApproveNone";
  plan: Record<string, unknown>;
  status: "Running" | "Pausing" | "Paused" | "Starting" | "Stopped";
};

export type ArtifactInfo = { host: string; name: string; length: number; creationDate: string };
export type ArtifactContentInfo = ArtifactInfo & { sha256: string; mediaType: string };
export type SerializableVersion = { major: number; minor: number; build: number; revision: number };
export type UpdateJobInfo = { version: SerializableVersion; status: string; statusDescription: string; lastUpdateResult: string; progress: number };
export type UpdatePackageInfo = { version: SerializableVersion; sha256: string; mediaType: string; length: number; active: boolean; createdAt: string };
export type CapabilityDefinition = { id: string; group: string; title: string; state: "registered" | "fixture" | "implemented" | "runtime-verified" | "evidence-blocked"; routes: string[]; evidence?: string };
export type NetHost = { hostId: string; hostname: string; domain: string; osName: string; osVersion: string; osArchitecture: string; cidrNetwork: string; firstSeen: string; lastSeen: string };
export type NetHostIpAddress = { ipId: string; hostId: string; ipAddress: string; isPrimary: boolean; interfaceName: string; macAddress: string; vendor: string };
