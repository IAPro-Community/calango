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

// Versões anteriores guardavam fixadas e arquivadas neste navegador. A migração só envia
// conversas que o daemon listou para a sessão atual, então nada passa de uma conta para
// outra, e cada conversa migrada sai do navegador para não ser aplicada de novo.
export async function migrateLocalPrefs(
  conversations: readonly { id: string; pinned?: boolean; archived?: boolean }[],
  save: (id: string, patch: { pinned?: true; archived?: true }) => Promise<unknown>,
): Promise<boolean> {
  const prefs = parsePrefs(readRaw());
  let saved = false;
  for (const { id, pinned, archived } of conversations) {
    const patch = {
      ...(prefs.pinned.includes(id) && pinned !== true ? { pinned: true as const } : {}),
      ...(prefs.archived.includes(id) && archived !== true ? { archived: true as const } : {}),
    };
    // A pessoa pode ter mudado esta conversa enquanto as anteriores eram enviadas.
    const current = parsePrefs(readRaw());
    if (!current.pinned.includes(id) && !current.archived.includes(id)) continue;
    if (Object.keys(patch).length > 0) {
      await save(id, patch);
      saved = true;
    }
    forgetLocalPrefs(id);
  }
  return saved;
}

export function forgetLocalPrefs(id: string): void {
  const raw = readRaw();
  if (raw === null) return;
  const prefs = parsePrefs(raw);
  const pinned = prefs.pinned.filter((item) => item !== id);
  const archived = prefs.archived.filter((item) => item !== id);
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
