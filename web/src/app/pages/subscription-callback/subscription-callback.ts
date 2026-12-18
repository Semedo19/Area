import { Location } from '@angular/common';
import { HttpContext, HttpErrorResponse } from '@angular/common/http';
import { Component, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { SubscriptionsService, User } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError } from '../../core/api-errors';
import { Catalogue } from '../../core/catalogue';
import { SessionService } from '../../core/session';
import { SKIP_LOGIN_REDIRECT } from '../../core/skip-login-redirect';
import { LinkResult } from './link-result';

type State = 'linking' | 'linked' | 'denied' | 'signedOut' | 'failed';

const SERVICE_ID = /^[a-z][a-z0-9_]*$/;
/** The OAuth2 error codes the API relays (contract); any other is shown as unexpected. */
const OAUTH_ERRORS = new Set([
  'access_denied',
  'invalid_request',
  'unauthorized_client',
  'unsupported_response_type',
  'invalid_scope',
  'server_error',
  'temporarily_unavailable',
]);
/** Those whose message says to try again; the others need the user or the administrator. */
const RETRYABLE_OAUTH_ERRORS = new Set([
  'invalid_request',
  'server_error',
  'temporarily_unavailable',
]);

/**
 * Ends the linking of a service (ADR 0016): the API's callback sends the browser here with
 * the result in the fragment, which is read, then erased from the address before anything else.
 */
@Component({
  selector: 'app-subscription-callback',
  imports: [RouterLink, TranslocoPipe, MatButtonModule, MatCardModule],
  template: `
    <div class="page">
      <mat-card class="card" appearance="outlined">
        <mat-card-content>
          <h1>{{ 'callback.title' | transloco }}</h1>
          <div role="status">
            @switch (state()) {
              @case ('linking') {
                <p>{{ 'callback.linking' | transloco }}</p>
              }
              @case ('linked') {
                <p class="form-success">
                  {{ 'callback.linked' | transloco: { service: serviceName() } }}
                </p>
              }
              @case ('signedOut') {
                <p class="form-error">{{ 'callback.signedOut' | transloco }}</p>
              }
              @default {
                <p class="form-error">{{ messageKey() | transloco }}</p>
                @if (startOver()) {
                  <!-- The errors say to try again, but the code serves once, and is gone. -->
                  <p>{{ 'callback.linkAgain' | transloco }}</p>
                }
              }
            }
          </div>
          @if (state() !== 'linking') {
            <div class="form-actions">
              @if (state() === 'signedOut') {
                <a mat-flat-button routerLink="/login" [queryParams]="{ returnUrl: '/services' }">
                  {{ 'callback.toLogin' | transloco }}
                </a>
              } @else {
                <a mat-flat-button routerLink="/services">{{
                  'callback.toServices' | transloco
                }}</a>
              }
            </div>
          }
        </mat-card-content>
      </mat-card>
    </div>
  `,
})
export class SubscriptionCallback implements OnInit {
  private readonly api = inject(SubscriptionsService);
  private readonly route = inject(ActivatedRoute);
  private readonly location = inject(Location);
  private readonly session = inject(SessionService);
  private readonly catalogue = inject(Catalogue);

  protected readonly state = signal<State>('linking');
  protected readonly messageKey = signal('errors.unexpected');
  protected readonly serviceName = signal('');
  /** Whether to say that the service can be linked again from the services page. */
  protected readonly startOver = signal(false);

  async ngOnInit(): Promise<void> {
    const { service, state, code, error } = this.route.snapshot.data['result'] as LinkResult;
    this.location.replaceState('/subscriptions/callback');

    void this.catalogue.load();
    this.serviceName.set(service);

    if (!SERVICE_ID.test(service)) {
      return this.fail('errors.unexpected');
    }
    if (error !== null) {
      this.state.set('denied');
      const known = OAUTH_ERRORS.has(error) ? error : 'server_error';
      this.messageKey.set(`callback.oauth.${known}`);
      this.startOver.set(RETRYABLE_OAUTH_ERRORS.has(known));
      return;
    }
    if (!state || !code) {
      return this.fail('errors.unexpected');
    }
    // refresh() answers null on a 401 only, and fails on any other error: the user may well be
    // signed in then, so the page says what went wrong instead of asking to sign in (#260).
    // Either way, state and code are not kept (contract).
    let user: User | null;
    try {
      user = await this.session.refresh();
    } catch (failure: unknown) {
      return this.fail(toUiError(failure).key);
    }
    if (!user) {
      this.state.set('signedOut');
      return;
    }
    try {
      // No redirect to /login on a 401: the router's address still holds the fragment, and the
      // interceptor would put state and code in the query of /login (contract: never).
      await firstValueFrom(
        this.api.completeSubscription(service, { state, code }, 'body', false, {
          context: new HttpContext().set(SKIP_LOGIN_REDIRECT, true),
        }),
      );
      await this.catalogue.load();
      this.serviceName.set(this.catalogue.name(service));
      this.state.set('linked');
    } catch (failure: unknown) {
      if (failure instanceof HttpErrorResponse && failure.status === 401) {
        this.state.set('signedOut');
        return;
      }
      this.fail(toUiError(failure).key);
    }
  }

  private fail(key: string): void {
    this.messageKey.set(key);
    this.startOver.set(true);
    this.state.set('failed');
  }
}
