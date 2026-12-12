import { HttpContextToken } from '@angular/common/http';

/** Marks a request whose 401 must not send the user to the login page. */
export const SKIP_LOGIN_REDIRECT = new HttpContextToken<boolean>(() => false);
