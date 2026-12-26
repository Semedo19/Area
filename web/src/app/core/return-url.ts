/** Where to go after signing in when no safe return address was given. */
export const DEFAULT_RETURN_URL = '/workflows';

export function safeReturnUrl(value: string | null | undefined): string {
  if (!value || !value.startsWith('/') || value.startsWith('//') || value.startsWith('/\\')) {
    return DEFAULT_RETURN_URL;
  }
  if (
    value === '/login' ||
    value.startsWith('/login?') ||
    value.startsWith('/login#') ||
    value.startsWith('/login/')
  ) {
    return DEFAULT_RETURN_URL;
  }
  return value;
}
