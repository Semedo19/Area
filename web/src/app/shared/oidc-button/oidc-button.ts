import { HttpContext } from '@angular/common/http';
import { DOCUMENT } from '@angular/common';
import { Component, inject, InjectionToken, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { ActivatedRoute } from '@angular/router';
import { AuthService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError } from '../../core/api-errors';
import { SKIP_LOGIN_REDIRECT } from '../../core/skip-login-redirect';

/** Where to go once signed in: the provider's screen is another site, the query is lost. */
export const OIDC_RETURN_URL_KEY = 'area.oidc.returnUrl';

/** Leaves the application for the provider's screen; replaced in the tests. */
export const OPEN_URL = new InjectionToken<(url: string) => void>('OPEN_URL', {
  factory: () => {
    const document = inject(DOCUMENT);
    return (url: string) => document.location.assign(url);
  },
});

/**
 * Starts a connection with the OIDC provider (ADR 0008, ADR 0029). The server keeps the
 * binding secret in the area_oidc cookie; the page only opens the address it returns.
 */
@Component({
  selector: 'app-oidc-button',
  imports: [TranslocoPipe, MatButtonModule],
  template: `
    <p class="or">{{ 'oidc.or' | transloco }}</p>
    <button
      mat-stroked-button
      id="oidc"
      type="button"
      class="oidc"
      [disabled]="pending()"
      [attr.aria-describedby]="errorKey() ? 'oidc-error' : null"
      (click)="start()"
    >
      {{ 'oidc.continue' | transloco }}
    </button>
    <p id="oidc-error" class="form-error" role="alert">
      @if (errorKey(); as key) {
        {{ key | transloco }}
      }
    </p>
  `,
  styles: `
    :host {
      display: grid;
      gap: 0.75rem;
      margin-top: 1.25rem;
    }
    /* « ou » between two hairlines, as the rest of the identity separates things. */
    .or {
      display: flex;
      align-items: center;
      gap: 0.75rem;
      margin: 0;
      font: var(--mat-sys-body-medium);
      color: var(--area-muted);
    }
    .or::before,
    .or::after {
      content: '';
      flex: 1;
      height: 1px;
      background: var(--area-hairline);
    }
    .oidc {
      width: 100%;
      min-height: 44px;
    }
    .form-error {
      margin: 0;
    }
    .form-error:empty {
      display: none;
    }
  `,
})
export class OidcButton {
  private readonly auth = inject(AuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly open = inject(OPEN_URL);

  protected readonly pending = signal(false);
  protected readonly errorKey = signal<string | null>(null);

  protected async start(): Promise<void> {
    if (this.pending()) {
      return;
    }
    this.pending.set(true);
    this.errorKey.set(null);
    try {
      const { authorization_url: url } = await firstValueFrom(
        this.auth.authorizeOidc({ client: 'web' }, 'body', false, {
          context: new HttpContext().set(SKIP_LOGIN_REDIRECT, true),
        }),
      );
      // The address comes from the server, but only a web page is ever opened.
      if (!/^https?:\/\//i.test(url)) {
        this.errorKey.set('errors.unexpected');
        return;
      }
      const returnUrl = this.route.snapshot.queryParamMap.get('returnUrl');
      if (returnUrl) {
        sessionStorage.setItem(OIDC_RETURN_URL_KEY, returnUrl);
      } else {
        sessionStorage.removeItem(OIDC_RETURN_URL_KEY);
      }
      this.open(url);
    } catch (error: unknown) {
      const failure = toUiError(error);
      this.errorKey.set(failure.code === 'not_found' ? 'oidc.notOffered' : failure.key);
    } finally {
      this.pending.set(false);
    }
  }
}
