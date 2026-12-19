import { ApiError } from '@calango/sdk-ts';
import type { MessageKey } from './i18n';

/**
 * errorKey maps a failure to a catalog message. The UI never shows a raw server string as
 * the main explanation: the daemon answers in English, and the message must follow the
 * chosen language. The technical code stays available next to it.
 */
export function errorKey(error: unknown): MessageKey {
  if (error instanceof ApiError) {
    switch (error.status) {
      case 401:
        return 'webErrorUnauthorized';
      case 403:
        return 'webErrorForbidden';
      case 404:
        return 'webErrorNotFound';
      case 409:
        return 'webErrorConflict';
      case 429:
        return 'webErrorRateLimited';
      default:
        return error.status >= 500 ? 'webErrorServer' : 'webErrorGeneric';
    }
  }
  if (error instanceof TypeError) {
    return 'webErrorOffline';
  }
  return 'webErrorGeneric';
}

/** errorDetail is the technical code shown in mono, when there is one. */
export function errorDetail(error: unknown): string | null {
  if (error instanceof ApiError) {
    return `${error.status} · ${error.code}`;
  }
  return null;
}
