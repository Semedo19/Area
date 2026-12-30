import { Location } from '@angular/common';
import {
  afterNextRender,
  Component,
  ElementRef,
  inject,
  Injector,
  OnInit,
  signal,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { toUiError } from '../../core/api-errors';
import { DEFAULT_RETURN_URL, safeReturnUrl } from '../../core/return-url';
import { SessionService } from '../../core/session';
import { OIDC_RETURN_URL_KEY } from '../../shared/oidc-button/oidc-button';
import { OidcResult } from './oidc-result';

/** The OAuth2 error codes the API relays (contract); any other is shown as server_error. */
const OAUTH_ERRORS = new Set([
  'access_denied',
  'invalid_request',
  'unauthorized_client',
  'unsupported_response_type',
  'invalid_scope',
  'server_error',
  'temporarily_unavailable',
]);

/** The refusals of the API that this page explains in its own words. */
const COMPLETION_ERRORS: Readonly<Record<string, string>> = {
  email_already_registered: 'oidc.emailTaken',
  invalid_oauth_state: 'oidc.expired',
  oauth_exchange_failed: 'oidc.refused',
  not_found: 'oidc.notOffered',
};

/**
 * Ends a connection with the OIDC provider (ADR 0029): the API's callback sends the browser
 * here with the result in the fragment, read and erased from the address before anything else.
 * The session opens only with the area_oidc cookie of the browser that started the connection.
 */
@Component({
  selector: 'app-oidc-callback',
  imports: [RouterLink, TranslocoPipe, MatButtonModule, MatCardModule],
  template: `
    <div class="page">
      <mat-card class="card" appearance="outlined">
        <mat-card-content>
          <h1>{{ 'oidc.title' | transloco }}</h1>
          @if (errorKey(); as key) {
            <div #summary class="form-error" role="alert" tabindex="-1">{{ key | transloco }}</div>
            <div class="form-actions">
              <a mat-flat-button routerLink="/login" [queryParams]="backParams()">{{
                'oidc.toLogin' | transloco
              }}</a>
            </div>
          } @else {
            <p role="status">{{ 'oidc.signingIn' | transloco }}</p>
          }
        </mat-card-content>
      </mat-card>
    </div>
  `,
})
export class OidcCallback implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly location = inject(Location);
  private readonly session = inject(SessionService);
  private readonly injector = inject(Injector);
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');

  protected readonly errorKey = signal<string | null>(null);
  /** Back to the login with the address where the connection started, if it is a safe one. */
  protected readonly backParams = signal<{ returnUrl: string } | null>(null);

  async ngOnInit(): Promise<void> {
    const { state, code, error } = this.route.snapshot.data['result'] as OidcResult;
    this.location.replaceState('/login/callback');
    // Read once: a later connection must not come back to this address.
    const returnUrl = sessionStorage.getItem(OIDC_RETURN_URL_KEY);
    sessionStorage.removeItem(OIDC_RETURN_URL_KEY);
    const target = safeReturnUrl(returnUrl);
    if (target !== DEFAULT_RETURN_URL) {
      this.backParams.set({ returnUrl: target });
    }

    if (error !== null) {
      return this.fail(`oidc.oauth.${OAUTH_ERRORS.has(error) ? error : 'server_error'}`);
    }
    if (!state || !code) {
      return this.fail('errors.unexpected');
    }
    try {
      const user = await this.session.loginWithOidc({ state, code });
      if (!user) {
        return this.fail('errors.sessionNotKept');
      }
      await this.router.navigateByUrl(target);
    } catch (failure: unknown) {
      const uiError = toUiError(failure);
      this.fail(COMPLETION_ERRORS[uiError.code] ?? uiError.key);
    }
  }

  private fail(key: string): void {
    this.errorKey.set(key);
    afterNextRender(() => this.summary()?.nativeElement.focus(), { injector: this.injector });
  }
}
