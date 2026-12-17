import { HttpContextToken } from '@angular/common/http';

/**
 * Marks a request whose 401 must not send the user to the login page. The session is still
 * forgotten (auth.interceptor.ts): the mark only skips the redirect.
 */
export const SKIP_LOGIN_REDIRECT = new HttpContextToken<boolean>(() => false);
