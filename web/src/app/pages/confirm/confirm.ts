import { Location } from '@angular/common';
import { Component, inject, OnInit, signal } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AuthService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { ResendConfirmation } from '../../shared/resend-confirmation/resend-confirmation';

type State = 'confirming' | 'confirmed' | 'missing' | 'failed';

@Component({
  selector: 'app-confirm',
  imports: [RouterLink, TranslocoPipe, ResendConfirmation],
  template: `
    <h1>{{ 'confirm.title' | transloco }}</h1>
    <div role="status">
      @switch (state()) {
        @case ('confirming') {
          <p>{{ 'confirm.confirming' | transloco }}</p>
        }
        @case ('confirmed') {
          <p>{{ 'confirm.confirmed' | transloco }}</p>
          <p>
            <a routerLink="/login">{{ 'confirm.toLogin' | transloco }}</a>
          </p>
        }
        @case ('missing') {
          <p>{{ 'confirm.missing' | transloco }}</p>
        }
        @case ('failed') {
          <p class="form-error">{{ error()?.key ?? 'errors.unexpected' | transloco }}</p>
        }
      }
    </div>
    @if (state() === 'missing' || error()?.code === 'invalid_confirmation_token') {
      <section aria-labelledby="resend-title">
        <h2 id="resend-title">{{ 'resend.title' | transloco }}</h2>
        <app-resend-confirmation />
      </section>
    }
  `,
})
export class Confirm implements OnInit {
  private readonly auth = inject(AuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly location = inject(Location);

  protected readonly state = signal<State>('confirming');
  protected readonly error = signal<UiError | null>(null);

  async ngOnInit(): Promise<void> {
    const token = new URLSearchParams(this.route.snapshot.fragment ?? '').get('token');
    this.location.replaceState('/confirm');
    if (!token) {
      this.state.set('missing');
      return;
    }
    try {
      await firstValueFrom(this.auth.confirmAccount({ token }));
      this.state.set('confirmed');
    } catch (error: unknown) {
      this.error.set(toUiError(error));
      this.state.set('failed');
    }
  }
}
