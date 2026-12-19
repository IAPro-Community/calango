import { describe, expect, it } from 'vitest';
import {
  EMPTY_PREFS,
  organizeConversations,
  parsePrefs,
  toggleArchived,
  togglePinned,
} from './conversationOrganization';

const list = [
  { id: 'a', title: 'Plano de hoje' },
  { id: 'b', title: 'Revisão do produto' },
  { id: 'c', title: 'Pesquisa' },
];

describe('conversationOrganization', () => {
  it('fixadas aparecem primeiro, mantendo a ordem original no restante', () => {
    const prefs = togglePinned(EMPTY_PREFS, 'c');
    const ids = organizeConversations(list, prefs, { query: '', showArchived: false }).map((c) => c.id);
    expect(ids).toEqual(['c', 'a', 'b']);
  });

  it('arquivar remove da lista e mostrar arquivadas as devolve sem alterar a ordem', () => {
    const prefs = toggleArchived(EMPTY_PREFS, 'a');
    expect(organizeConversations(list, prefs, { query: '', showArchived: false }).map((c) => c.id)).toEqual(['b', 'c']);
    expect(organizeConversations(list, prefs, { query: '', showArchived: true }).map((c) => c.id)).toEqual([
      'a',
      'b',
      'c',
    ]);
  });

  it('busca ignora acento e maiúsculas', () => {
    const ids = organizeConversations(list, EMPTY_PREFS, { query: '  REVISAO ', showArchived: false }).map((c) => c.id);
    expect(ids).toEqual(['b']);
  });

  it('busca sem resultado devolve lista vazia', () => {
    expect(organizeConversations(list, EMPTY_PREFS, { query: 'zzz', showArchived: false })).toEqual([]);
  });

  it('alternar duas vezes desfaz a ação', () => {
    expect(togglePinned(togglePinned(EMPTY_PREFS, 'a'), 'a')).toEqual(EMPTY_PREFS);
    expect(toggleArchived(toggleArchived(EMPTY_PREFS, 'a'), 'a')).toEqual(EMPTY_PREFS);
  });

  it('preferências corrompidas ou de outro formato viram vazio', () => {
    expect(parsePrefs(null)).toEqual(EMPTY_PREFS);
    expect(parsePrefs('{not json')).toEqual(EMPTY_PREFS);
    expect(parsePrefs('"texto"')).toEqual(EMPTY_PREFS);
    expect(parsePrefs('{"pinned":[1,"x"],"archived":"nope"}')).toEqual({ pinned: ['x'], archived: [] });
  });
});
