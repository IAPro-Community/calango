// Organização pessoal da lista de conversas (#220). O estado é do daemon, por owner; aqui
// ficam a busca, a ordem e a migração do que versões antigas guardavam no navegador.

export type ConversationPrefs = {
  pinned: string[];
  archived: string[];
};

export type OrganizableConversation = { id: string; title: string };

export const CONVERSATION_PREFS_KEY = 'calango.web.conversationOrganization.v1';

export const EMPTY_PREFS: ConversationPrefs = { pinned: [], archived: [] };

export function parsePrefs(raw: string | null): ConversationPrefs {
  if (raw === null) return EMPTY_PREFS;
  try {
    const value: unknown = JSON.parse(raw);
    if (typeof value !== 'object' || value === null) return EMPTY_PREFS;
    const { pinned, archived } = value as Partial<Record<keyof ConversationPrefs, unknown>>;
    return {
      pinned: Array.isArray(pinned) ? pinned.filter((id): id is string => typeof id === 'string') : [],
      archived: Array.isArray(archived) ? archived.filter((id): id is string => typeof id === 'string') : [],
    };
  } catch {
    return EMPTY_PREFS;
  }
}

type Fields = Partial<Record<keyof ConversationPrefs, boolean>>;
const fields = ['pinned', 'archived'] as const;

// Só operações sobre o mesmo campo e conversa aguardam umas às outras. O mapa vive
// na tela, não é compartilhado por sessões e não guarda dados depois da resposta.
export function createPrefsQueue() {
  const tails = new Map<string, Promise<void>>();
  return async function run<T>(id: string, patch: Fields, work: () => Promise<T>): Promise<T> {
    const keys = fields.filter((field) => patch[field] !== undefined).map((field) => field + ':' + id);
    const result = Promise.all(keys.map((key) => tails.get(key))).then(work);
    const tail = result.then(
      () => undefined,
      () => undefined,
    );
    for (const key of keys) tails.set(key, tail);
    try {
      return await result;
    } finally {
      for (const key of keys) if (tails.get(key) === tail) tails.delete(key);
    }
  };
}

export async function migrateLocalPrefs(
  conversations: readonly { id: string; pinned?: boolean; archived?: boolean }[],
  save: (id: string, patch: { pinned?: true; archived?: true }) => Promise<unknown>,
  run: ReturnType<typeof createPrefsQueue>,
): Promise<boolean> {
  let saved = false;
  for (const conversation of conversations) {
    const { id } = conversation;
    const prefs = parsePrefs(readRaw());
    const pending = {
      ...(prefs.pinned.includes(id) ? { pinned: true } : {}),
      ...(prefs.archived.includes(id) ? { archived: true } : {}),
    };
    if (Object.keys(pending).length === 0) continue;
    await run(id, pending, async () => {
      // Releia após a fila: uma ação manual bem-sucedida já consumiu só seu campo.
      const current = parsePrefs(readRaw());
      const patch: { pinned?: true; archived?: true } = {};
      for (const field of fields) {
        if (pending[field] && current[field].includes(id) && !conversation[field]) patch[field] = true;
      }
      if (Object.keys(patch).length > 0) {
        await save(id, patch);
        saved = true;
      }
      forgetLocalPrefs(id, pending);
    });
  }
  return saved;
}

export function forgetLocalPrefs(id: string, patch: Fields): void {
  if (patch.pinned === undefined && patch.archived === undefined) return;
  const raw = readRaw();
  if (raw === null) return;
  const prefs = parsePrefs(raw);
  const pinned = patch.pinned === undefined ? prefs.pinned : prefs.pinned.filter((item) => item !== id);
  const archived = patch.archived === undefined ? prefs.archived : prefs.archived.filter((item) => item !== id);
  try {
    if (pinned.length + archived.length === 0) window.localStorage.removeItem(CONVERSATION_PREFS_KEY);
    else window.localStorage.setItem(CONVERSATION_PREFS_KEY, JSON.stringify({ pinned, archived }));
  } catch {
    // Sem armazenamento local não há o que migrar.
  }
}

function readRaw(): string | null {
  try {
    return window.localStorage.getItem(CONVERSATION_PREFS_KEY);
  } catch {
    return null;
  }
}

export function togglePinned(prefs: ConversationPrefs, id: string): ConversationPrefs {
  const pinned = prefs.pinned.includes(id) ? prefs.pinned.filter((item) => item !== id) : [...prefs.pinned, id];
  return { ...prefs, pinned };
}

export function toggleArchived(prefs: ConversationPrefs, id: string): ConversationPrefs {
  const archived = prefs.archived.includes(id) ? prefs.archived.filter((item) => item !== id) : [...prefs.archived, id];
  return { ...prefs, archived };
}

// Ordem: fixadas primeiro (mantendo a ordem original), depois as demais. Arquivadas ficam
// de fora, a menos que showArchived esteja ligado. A busca compara o título sem acento
// e sem diferença de maiúsculas.
export function organizeConversations<T extends OrganizableConversation>(
  conversations: readonly T[],
  prefs: ConversationPrefs,
  options: { query: string; showArchived: boolean },
): T[] {
  const needle = normalize(options.query.trim());
  const visible = conversations.filter((conversation) => {
    const archived = prefs.archived.includes(conversation.id);
    if (archived && !options.showArchived) return false;
    return needle === '' || normalize(conversation.title).includes(needle);
  });
  const pinned = visible.filter((conversation) => prefs.pinned.includes(conversation.id));
  const rest = visible.filter((conversation) => !prefs.pinned.includes(conversation.id));
  return [...pinned, ...rest];
}

function normalize(value: string): string {
  return value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLocaleLowerCase('pt-BR');
}
