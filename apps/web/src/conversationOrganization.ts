// Organização pessoal da lista de conversas (#220, recorte 1).
// Estado local ao navegador: fixar e arquivar não alteram runs, histórico ou o daemon.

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
