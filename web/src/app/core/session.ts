import { HttpContext, HttpErrorResponse } from '@angular/common/http';
import { computed, inject, Injectable, signal } from '@angular/core';
import { AuthService, Credentials, OidcCompletion, User } from '@api';
import { catchError, firstValueFrom, map, of, switchMap, tap } from 'rxjs';
import { SKIP_LOGIN_REDIRECT } from './skip-login-redirect';

const NO_REDIRECT = { context: new HttpContext().set(SKIP_LOGIN_REDIRECT, true) };

@Injectable({ providedIn: 'root' })
export class SessionService {
  private readonly auth = inject(AuthService);
  private readonly current = signal<User | null | undefined>(undefined);
  private inFlight: Promise<User | null> | null = null;

  readonly user = this.current.asReadonly();
  readonly known = computed(() => this.current() !== undefined);
  readonly signedIn = computed(() => this.current() != null);

  refresh(): Promise<User | null> {
    this.inFlight ??= this.fetchMe().finally(() => (this.inFlight = null));
    return this.inFlight;
  }

  /** The API refused the session (401): the user is signed out. */
  forget(): void {
    this.current.set(null);
  }

  private fetchMe(): Promise<User | null> {
    return firstValueFrom(
      this.auth.getMe('body', false, NO_REDIRECT).pipe(
        catchError((error: unknown) => {
          if (error instanceof HttpErrorResponse && error.status === 401) {
            return of(null);
          }
          throw error;
        }),
        tap((user) => this.current.set(user)),
      ),
    );
  }

  login(credentials: Credentials): Promise<User | null> {
    return firstValueFrom(
      this.auth
        .createSession(credentials, 'body', false, NO_REDIRECT)
        // A fresh /me: one still in flight from before the login would answer 401.
        .pipe(switchMap(() => this.fetchMe())),
    );
  }

  /** Ends a connection with the OIDC provider (ADR 0029), with the area_oidc cookie. */
  loginWithOidc(completion: OidcCompletion): Promise<User | null> {
    return firstValueFrom(
      this.auth
        .completeOidcSession(completion, 'body', false, NO_REDIRECT)
        .pipe(switchMap(() => this.fetchMe())),
    );
  }

  logout(): Promise<void> {
    return firstValueFrom(
      this.auth.deleteSession('body', false, NO_REDIRECT).pipe(
        catchError((error: unknown) => {
          if (error instanceof HttpErrorResponse && error.status === 401) {
            return of(undefined);
          }
          throw error;
        }),
        map(() => undefined),
        tap(() => this.current.set(null)),
      ),
    );
  }
}
