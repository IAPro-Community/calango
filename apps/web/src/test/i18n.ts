import { messages, type MessageKey } from '../../../../packages/i18n/generated/messages';

/** t returns the pt-BR message, so tests assert the real UI text without hardcoding it. */
export function t(key: MessageKey): string {
  return messages['pt-BR'][key];
}
