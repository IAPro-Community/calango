import type { components } from './schema';

export type { components };

type Schemas = components['schemas'];

export type Agent = Schemas['Agent'];
export type AgentInput = Schemas['AgentInput'];
export type AgentDraft = Schemas['AgentDraft'];
export type Conversation = Schemas['Conversation'];
export type ConversationOrganization = Schemas['ConversationOrganization'];
export interface ConversationPageOptions {
  query?: string;
  limit?: number;
  cursor?: string;
}
export interface ConversationPage {
  items: Conversation[];
  nextCursor?: string;
}
export type Message = Schemas['Message'];
export type Run = Schemas['Run'];
export type RunDetail = Schemas['RunDetail'];
export type Task = Schemas['Task'];
export type TaskCreate = Schemas['TaskCreate'];
export type TaskReplace = Schemas['TaskReplace'];
export type TaskHistoryEntry = Schemas['TaskHistoryEntry'];
export type Approval = Schemas['Approval'];
export type ApprovalStatus = NonNullable<Approval['status']>;
export type ProviderKindDescriptor = Schemas['ProviderKindDescriptor'];
export type ProviderAccount = Schemas['ProviderAccount'];
export type ProviderModel = Schemas['ProviderModel'];
export type ProviderAccountInput = Schemas['ProviderAccountInput'];
export type Routine = Schemas['Routine'];
export type RoutineInput = Schemas['RoutineInput'];
export type RoutinePatch = Schemas['RoutinePatch'];
export type RoutineOccurrence = Schemas['RoutineOccurrence'];
export type AuditVerification = Schemas['AuditVerification'];
export type UsageRow = Schemas['UsageRow'];
export type VaultItem = Schemas['VaultItem'];
export type ConnectorSummary = Schemas['ConnectorSummary'];
export type ConnectorCatalogProbe = Schemas['ConnectorCatalogProbe'];
export type MaestroStatus = Schemas['MaestroStatus'];
export type MaestroUpdateResult = Schemas['MaestroUpdateResult'];
export type PtySession = Schemas['PtySession'];
export type PtySessionInput = Schemas['PtySessionInput'];
export type ADEProject = Schemas['ADEProject'];
export type ADEProjectInput = Schemas['ADEProjectInput'];
export type ADEWorktree = Schemas['ADEWorktree'];
export type ADEWorktreeInput = Schemas['ADEWorktreeInput'];
export type ADEWorktreeDiff = Schemas['ADEWorktreeDiff'];
export type ADETreeEntry = Schemas['ADETreeEntry'];
export type ADEFile = Schemas['ADEFile'];
export type ADEFileWrite = Schemas['ADEFileWrite'];
export type ADEFileDiff = Schemas['ADEFileDiff'];
export type SkillDiscovery = Schemas['SkillDiscovery'];
export type DiscoveredSkill = Schemas['DiscoveredSkill'];
export type SkippedSkill = Schemas['SkippedSkill'];
export type SkillWarning = Schemas['SkillWarning'];
export type ImportedSkill = Schemas['ImportedSkill'];
export type SkillImportInput = Schemas['SkillImportInput'];
export type SkillImportResult = Schemas['SkillImportResult'];
export type Device = Schemas['Device'];
export type DeviceScope = Schemas['DeviceScope'];
export type PairingCode = Schemas['PairingCode'];

export interface ClientOptions {
  /** Base URL of the local daemon, for example http://127.0.0.1:7317. Empty means same origin. */
  baseUrl: string;
  /**
   * Local API token. Held in memory only; the client never stores or logs it. The web
   * client omits it: there the daemon authenticates an HttpOnly session cookie and the
   * token never reaches the browser.
   */
  token?: string;
  /** Sent to fetch; the web client uses "same-origin" so the session cookie travels. */
  credentials?: RequestCredentials;
  /** Extra headers per request; the web session adds its CSRF token here. */
  headers?: () => Record<string, string>;
  fetch?: typeof fetch;
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export interface UsageQuery {
  from?: string;
  to?: string;
  groupBy?: 'agent' | 'routine' | 'project' | 'node' | 'model';
}

export interface CalangoClient {
  listAgents(): Promise<Agent[]>;
  createAgent(input: AgentInput, idempotencyKey?: string): Promise<Agent>;
  /** Structured, editable draft from a description (#123); persists nothing. */
  draftAgent(description: string): Promise<AgentDraft>;
  updateAgent(agentId: string, input: AgentInput): Promise<Agent>;
  pauseAll(): Promise<void>;
  resumeAll(): Promise<void>;

  listProviderKinds(): Promise<ProviderKindDescriptor[]>;
  listProviderAccounts(): Promise<ProviderAccount[]>;
  /** Models one account can use; empty when the provider has no catalog endpoint. */
  listProviderModels(accountId: string): Promise<ProviderModel[]>;
  createProviderAccount(input: ProviderAccountInput): Promise<ProviderAccount>;
  refreshProviderCapacity(accountId: string): Promise<ProviderAccount>;
  /** Stores a secret in the vault. The value is write-only; the API never returns it. */
  setVaultSecret(name: string, value: string): Promise<void>;
  /** Lists metadata only; secret values are never returned. */
  listConnectorSummaries(): Promise<ConnectorSummary[]>;
  probeConnectorCatalog(id: string): Promise<ConnectorCatalogProbe>;
  listVaultItems(): Promise<VaultItem[]>;
  /** Deletes a secret; the daemon protects its API-token item. */
  deleteVaultSecret(name: string): Promise<void>;
  listConversations(query?: string): Promise<Conversation[]>;
  /**
   * One page of the conversation list (#431). nextCursor is set while more pages remain;
   * pass it back as cursor. limit is 1..200 (the daemon's default is 50).
   */
  listConversationPage(options?: ConversationPageOptions): Promise<ConversationPage>;
  createConversation(agentId: string, title?: string): Promise<Conversation>;
  organizeConversation(conversationId: string, patch: ConversationOrganization): Promise<Conversation>;
  listMessages(conversationId: string): Promise<Message[]>;
  /** idempotencyKey makes a retried send return the same message and run. */
  sendMessage(conversationId: string, body: string, idempotencyKey: string): Promise<{ message: Message; run: Run }>;
  getRun(runId: string): Promise<RunDetail>;
  stopRun(runId: string): Promise<void>;
  /** Admits a new run for a stopped or failed one; the same key returns the same run. */
  retryRun(runId: string, instructions: string, idempotencyKey: string): Promise<Run>;

  /** Board backend routes require bearer/device authorization, not the pilot cookie session. */
  listTasks(): Promise<Task[]>;
  createTask(input: TaskCreate, idempotencyKey: string): Promise<Task>;
  getTask(taskId: string): Promise<Task>;
  replaceTask(taskId: string, input: TaskReplace): Promise<Task>;
  deleteTask(taskId: string, revision: string): Promise<void>;
  listTaskRuns(taskId: string): Promise<Run[]>;
  getTaskHistory(taskId: string): Promise<TaskHistoryEntry[]>;
  /** Commits the task association before the existing conversation pipeline dispatches. */
  sendTaskMessage(
    taskId: string,
    conversationId: string,
    body: string,
    idempotencyKey: string,
  ): Promise<{ message: Message; run: Run }>;

  listApprovals(status?: ApprovalStatus): Promise<Approval[]>;
  decideApproval(approvalId: string, decision: 'approve' | 'deny', remember?: boolean): Promise<Approval>;

  listRoutines(): Promise<Routine[]>;
  createRoutine(input: RoutineInput): Promise<Routine>;
  updateRoutine(routineId: string, patch: RoutinePatch): Promise<Routine>;
  /** Queues one extra occurrence; the run happens at the next scheduler tick. */
  runRoutineNow(routineId: string): Promise<RoutineOccurrence>;
  /** History of a routine, newest first as the daemon returns it. */
  listRoutineRuns(routineId: string): Promise<RoutineOccurrence[]>;
  getUsage(query?: UsageQuery): Promise<UsageRow[]>;

  verifyAudit(): Promise<AuditVerification>;
  exportAudit(format: 'jsonl' | 'csv'): Promise<string>;
  getMaestroStatus(): Promise<MaestroStatus>;
  installMaestro(version: string): Promise<MaestroStatus>;
  updateMaestro(): Promise<MaestroUpdateResult>;
  rollbackMaestro(): Promise<MaestroStatus>;
  setMaestroAutoUpdate(enabled: boolean): Promise<MaestroStatus>;

  /** Starts a shell in the daemon workspace. Terminal bytes flow over the WebSocket /v1/pty/{id}. */
  createPtySession(input?: PtySessionInput): Promise<PtySession>;
  listPtySessions(): Promise<PtySession[]>;
  /** Ends the session and kills its whole process tree. */
  deletePtySession(sessionId: string): Promise<void>;

  /** Authorized project directories (#82). */
  listADEProjects(): Promise<ADEProject[]>;
  createADEProject(input: ADEProjectInput): Promise<ADEProject>;
  getADEProject(projectId: string): Promise<ADEProject>;
  deleteADEProject(projectId: string): Promise<void>;
  /** Isolated task worktrees (#83). */
  listADEWorktrees(taskId?: string): Promise<ADEWorktree[]>;
  createADEWorktree(input: ADEWorktreeInput): Promise<ADEWorktree>;
  diffADEWorktree(worktreeId: string): Promise<ADEWorktreeDiff>;
  mergeADEWorktree(worktreeId: string): Promise<ADEWorktree>;
  /** Discards a clean worktree; requires confirm=true and keeps the branch. */
  discardADEWorktree(worktreeId: string, confirm: boolean): Promise<void>;
  /** File tree of an active worktree, bounded and confined to it (#85). */
  listADEFiles(worktreeId: string): Promise<ADETreeEntry[]>;
  /** Content is base64; only regular files up to 1 MiB are returned. */
  readADEFile(worktreeId: string, path: string): Promise<ADEFile>;
  /** expected is the base64 content the editor loaded; a mismatch is a 409. */
  writeADEFile(worktreeId: string, input: ADEFileWrite): Promise<void>;
  diffADEFile(worktreeId: string, path: string): Promise<ADEFileDiff>;
  /** Read-only scan of the authorized skill directories. */
  discoverSkills(): Promise<SkillDiscovery>;
  listImportedSkills(): Promise<ImportedSkill[]>;
  /** Idempotent: the same version returns result "unchanged". */
  importSkill(input: SkillImportInput): Promise<SkillImportResult>;
  /** Issues a single-use pairing code (5 minutes). The code is returned only here. */
  createPairingCode(scope: DeviceScope): Promise<PairingCode>;
  /** Lists paired devices, revoked ones included. Token digests never leave the node. */
  listDevices(): Promise<Device[]>;
  /** Revokes a device token; its next call gets 401. */
  revokeDevice(deviceId: string): Promise<void>;
  /** Removes the node's copy only; the source directory is untouched. */
  removeImportedSkill(skillId: string): Promise<void>;
}

export function createClient(options: ClientOptions): CalangoClient {
  const fetchImpl = options.fetch ?? fetch;
  const base = options.baseUrl.replace(/\/$/, '');

  async function requestRaw<T>(
    method: string,
    path: string,
    body?: unknown,
    headers: Record<string, string> = {},
  ): Promise<{ data: T; headers: Headers }> {
    const response = await fetchImpl(base + path, {
      method,
      credentials: options.credentials,
      headers: {
        ...(options.token ? { Authorization: `Bearer ${options.token}` } : {}),
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
        ...options.headers?.(),
        ...headers,
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (!response.ok) {
      let code = 'internal';
      let message = response.statusText || `HTTP ${response.status}`;
      try {
        const parsed = (await response.json()) as Schemas['Error'];
        code = parsed.error.code;
        message = parsed.error.message;
      } catch {
        // A non-JSON error body keeps the status text.
      }
      throw new ApiError(response.status, code, message);
    }
    if (response.status === 204) {
      return { data: undefined as T, headers: response.headers };
    }
    return { data: (await response.json()) as T, headers: response.headers };
  }

  async function request<T>(
    method: string,
    path: string,
    body?: unknown,
    headers: Record<string, string> = {},
  ): Promise<T> {
    return (await requestRaw<T>(method, path, body, headers)).data;
  }

  async function requestText(path: string): Promise<string> {
    const response = await fetchImpl(base + path, {
      method: 'GET',
      credentials: options.credentials,
      headers: {
        ...(options.token ? { Authorization: `Bearer ${options.token}` } : {}),
        ...options.headers?.(),
      },
    });
    if (!response.ok) {
      let code = 'internal';
      let message = response.statusText || `HTTP ${response.status}`;
      try {
        const parsed = (await response.json()) as Schemas['Error'];
        code = parsed.error.code;
        message = parsed.error.message;
      } catch {
        // A non-JSON error body keeps the status text.
      }
      throw new ApiError(response.status, code, message);
    }
    return response.text();
  }

  return {
    listAgents: () => request<Agent[]>('GET', '/v1/agents'),
    createAgent: (input, idempotencyKey) =>
      request<Agent>('POST', '/v1/agents', input, idempotencyKey ? { 'Idempotency-Key': idempotencyKey } : undefined),
    draftAgent: (description) => request<AgentDraft>('POST', '/v1/agents/draft', { description }),
    updateAgent: (agentId, input) => request<Agent>('PUT', `/v1/agents/${encodeURIComponent(agentId)}`, input),
    pauseAll: () => request<void>('POST', '/v1/agents/pause-all'),
    resumeAll: () => request<void>('POST', '/v1/agents/resume-all'),

    listProviderKinds: () => request<ProviderKindDescriptor[]>('GET', '/v1/provider-kinds'),
    listProviderAccounts: () => request<ProviderAccount[]>('GET', '/v1/provider-accounts'),
    listProviderModels: (accountId) =>
      request<ProviderModel[]>('GET', `/v1/provider-accounts/${encodeURIComponent(accountId)}/models`),
    createProviderAccount: (input) => request<ProviderAccount>('POST', '/v1/provider-accounts', input),
    refreshProviderCapacity: (accountId) =>
      request<ProviderAccount>('POST', `/v1/provider-accounts/${encodeURIComponent(accountId)}/capacity/refresh`),
    setVaultSecret: (name, value) => request<void>('PUT', `/v1/vault/${encodeURIComponent(name)}`, { value }),
    listConnectorSummaries: () => request<ConnectorSummary[]>('GET', '/v1/connectors/summary'),
    probeConnectorCatalog: (id) =>
      request<ConnectorCatalogProbe>('POST', `/v1/connectors/${encodeURIComponent(id)}/catalog-probe`),
    listVaultItems: () => request<VaultItem[]>('GET', '/v1/vault'),
    deleteVaultSecret: (name) => request<void>('DELETE', `/v1/vault/${encodeURIComponent(name)}`),

    listConversations: (query) =>
      request<Conversation[]>('GET', `/v1/conversations${query ? `?q=${encodeURIComponent(query)}` : ''}`),
    listConversationPage: async (options = {}) => {
      const params = new URLSearchParams();
      if (options.query) params.set('q', options.query);
      params.set('limit', String(options.limit ?? 50));
      if (options.cursor) params.set('cursor', options.cursor);
      const { data, headers } = await requestRaw<Conversation[]>('GET', `/v1/conversations?${params.toString()}`);
      const nextCursor = headers.get('X-Next-Cursor');
      return { items: data, nextCursor: nextCursor === null || nextCursor === '' ? undefined : nextCursor };
    },
    createConversation: (agentId, title) =>
      request<Conversation>('POST', '/v1/conversations', { agent_id: agentId, title }),
    organizeConversation: (conversationId, patch) =>
      request<Conversation>('PATCH', `/v1/conversations/${encodeURIComponent(conversationId)}`, patch),
    listMessages: (conversationId) =>
      request<Message[]>('GET', `/v1/conversations/${encodeURIComponent(conversationId)}/messages`),
    sendMessage: (conversationId, body, idempotencyKey) =>
      request<{ message: Message; run: Run }>(
        'POST',
        `/v1/conversations/${encodeURIComponent(conversationId)}/messages`,
        { body },
        { 'Idempotency-Key': idempotencyKey },
      ),
    getRun: (runId) => request<RunDetail>('GET', `/v1/runs/${encodeURIComponent(runId)}`),
    stopRun: (runId) => request<void>('POST', `/v1/runs/${encodeURIComponent(runId)}/stop`),
    retryRun: (runId, instructions, idempotencyKey) =>
      request<Run>(
        'POST',
        `/v1/runs/${encodeURIComponent(runId)}/retry`,
        { instructions },
        { 'Idempotency-Key': idempotencyKey },
      ),

    listTasks: () => request<Task[]>('GET', '/v1/tasks'),
    createTask: (input, idempotencyKey) =>
      request<Task>('POST', '/v1/tasks', input, { 'Idempotency-Key': idempotencyKey }),
    getTask: (taskId) => request<Task>('GET', `/v1/tasks/${encodeURIComponent(taskId)}`),
    replaceTask: (taskId, input) => request<Task>('PUT', `/v1/tasks/${encodeURIComponent(taskId)}`, input),
    deleteTask: (taskId, revision) =>
      request<void>('DELETE', `/v1/tasks/${encodeURIComponent(taskId)}?revision=${encodeURIComponent(revision)}`),
    listTaskRuns: (taskId) => request<Run[]>('GET', `/v1/tasks/${encodeURIComponent(taskId)}/runs`),
    getTaskHistory: (taskId) => request<TaskHistoryEntry[]>('GET', `/v1/tasks/${encodeURIComponent(taskId)}/history`),
    sendTaskMessage: (taskId, conversationId, body, idempotencyKey) =>
      request<{ message: Message; run: Run }>(
        'POST',
        `/v1/conversations/${encodeURIComponent(conversationId)}/messages`,
        { body, task_id: taskId },
        { 'Idempotency-Key': idempotencyKey },
      ),

    listApprovals: (status) => request<Approval[]>('GET', `/v1/approvals${status ? `?status=${status}` : ''}`),
    decideApproval: (approvalId, decision, remember = false) =>
      request<Approval>('POST', `/v1/approvals/${encodeURIComponent(approvalId)}/decide`, { decision, remember }),

    listRoutines: () => request<Routine[]>('GET', '/v1/routines'),
    createRoutine: (input) => request<Routine>('POST', '/v1/routines', input),
    updateRoutine: (routineId, patch) =>
      request<Routine>('PATCH', `/v1/routines/${encodeURIComponent(routineId)}`, patch),
    runRoutineNow: (routineId) =>
      request<RoutineOccurrence>('POST', `/v1/routines/${encodeURIComponent(routineId)}/run`),
    listRoutineRuns: (routineId) =>
      request<RoutineOccurrence[]>('GET', `/v1/routines/${encodeURIComponent(routineId)}/runs`),

    getUsage: (query = {}) => {
      const params = new URLSearchParams();
      if (query.from) params.set('from', query.from);
      if (query.to) params.set('to', query.to);
      if (query.groupBy) params.set('group_by', query.groupBy);
      const qs = params.toString();
      return request<UsageRow[]>('GET', `/v1/usage${qs ? `?${qs}` : ''}`);
    },
    verifyAudit: () => request<AuditVerification>('GET', '/v1/audit/verify'),
    exportAudit: (format) => requestText(`/v1/audit/export?format=${format}`),
    getMaestroStatus: () => request<MaestroStatus>('GET', '/v1/maestro'),
    installMaestro: (version) => request<MaestroStatus>('POST', '/v1/maestro/install', { version }),
    updateMaestro: () => request<MaestroUpdateResult>('POST', '/v1/maestro/update'),
    rollbackMaestro: () => request<MaestroStatus>('POST', '/v1/maestro/rollback'),
    setMaestroAutoUpdate: (enabled) =>
      request<MaestroStatus>('PATCH', '/v1/maestro/settings', { auto_update: enabled }),
    createPtySession: (input = {}) => request<PtySession>('POST', '/v1/pty', input),
    listPtySessions: () => request<PtySession[]>('GET', '/v1/pty'),
    deletePtySession: (sessionId) => request<void>('DELETE', `/v1/pty/${encodeURIComponent(sessionId)}`),
    listADEProjects: () => request<ADEProject[]>('GET', '/v1/ade/projects'),
    createADEProject: (input) => request<ADEProject>('POST', '/v1/ade/projects', input),
    getADEProject: (projectId) => request<ADEProject>('GET', `/v1/ade/projects/${encodeURIComponent(projectId)}`),
    deleteADEProject: (projectId) => request<void>('DELETE', `/v1/ade/projects/${encodeURIComponent(projectId)}`),
    listADEWorktrees: (taskId) =>
      request<ADEWorktree[]>('GET', `/v1/ade/worktrees${taskId ? `?task_id=${encodeURIComponent(taskId)}` : ''}`),
    createADEWorktree: (input) => request<ADEWorktree>('POST', '/v1/ade/worktrees', input),
    diffADEWorktree: (worktreeId) =>
      request<ADEWorktreeDiff>('GET', `/v1/ade/worktrees/${encodeURIComponent(worktreeId)}/diff`),
    mergeADEWorktree: (worktreeId) =>
      request<ADEWorktree>('POST', `/v1/ade/worktrees/${encodeURIComponent(worktreeId)}/merge`),
    discardADEWorktree: (worktreeId, confirm) =>
      request<void>('POST', `/v1/ade/worktrees/${encodeURIComponent(worktreeId)}/discard`, { confirm }),
    listADEFiles: (worktreeId) =>
      request<ADETreeEntry[]>('GET', `/v1/ade/worktrees/${encodeURIComponent(worktreeId)}/files`),
    readADEFile: (worktreeId, path) =>
      request<ADEFile>(
        'GET',
        `/v1/ade/worktrees/${encodeURIComponent(worktreeId)}/file?path=${encodeURIComponent(path)}`,
      ),
    writeADEFile: (worktreeId, input) =>
      request<void>('PUT', `/v1/ade/worktrees/${encodeURIComponent(worktreeId)}/file`, input),
    diffADEFile: (worktreeId, path) =>
      request<ADEFileDiff>(
        'GET',
        `/v1/ade/worktrees/${encodeURIComponent(worktreeId)}/file-diff?path=${encodeURIComponent(path)}`,
      ),

    discoverSkills: () => request<SkillDiscovery>('GET', '/v1/skill-imports/discover'),
    listImportedSkills: () => request<ImportedSkill[]>('GET', '/v1/skill-imports'),
    importSkill: (input) => request<SkillImportResult>('POST', '/v1/skill-imports', input),
    createPairingCode: (scope) => request<PairingCode>('POST', '/v1/pairing-codes', { scope }),
    listDevices: () => request<Device[]>('GET', '/v1/devices'),
    revokeDevice: (deviceId) => request<void>('DELETE', `/v1/devices/${encodeURIComponent(deviceId)}`),
    removeImportedSkill: (skillId) => request<void>('DELETE', `/v1/skill-imports/${encodeURIComponent(skillId)}`),
  };
}
