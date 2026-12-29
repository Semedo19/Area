import { Component, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';
import { Router, RouterLink } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { SessionService } from '../../core/session';
import { LanguageSwitcher } from '../../shared/language-switcher/language-switcher';

/**
 * The signed-in account, read only: the API gives its e-mail and creation date (GET /me).
 * Changing them, or deleting the account (SEC-GDPR, #128), needs the server first.
 */
@Component({
  selector: 'app-profile',
  imports: [MatButtonModule, RouterLink, TranslocoPipe, LanguageSwitcher],
  template: `
    @if (session.user(); as user) {
      <section class="profile">
        <span class="bubble" aria-hidden="true">{{ initial() }}</span>
        <h1>{{ 'profile.title' | transloco }}</h1>
        <p class="email">{{ user.email }}</p>
        @if (since(); as date) {
          <p class="since">{{ 'profile.since' | transloco: { date } }}</p>
        }

        <div class="cards">
          <section class="card-block" aria-labelledby="pref-title">
            <h2 id="pref-title">{{ 'profile.language' | transloco }}</h2>
            <app-language-switcher />
          </section>

          <section class="card-block" aria-labelledby="links-title">
            <h2 id="links-title">{{ 'profile.shortcuts' | transloco }}</h2>
            <div class="row">
              <a mat-stroked-button routerLink="/workflows">{{ 'nav.workflows' | transloco }}</a>
              <a mat-stroked-button routerLink="/services">{{ 'nav.services' | transloco }}</a>
            </div>
          </section>

          <section class="card-block" aria-labelledby="session-title">
            <h2 id="session-title">{{ 'profile.session' | transloco }}</h2>
            <button mat-flat-button type="button" [disabled]="pending()" (click)="logout()">
              {{ 'nav.logout' | transloco }}
            </button>
            @if (failed()) {
              <p class="form-error" role="alert">{{ 'errors.logoutFailed' | transloco }}</p>
            }
          </section>
        </div>
      </section>
    }
  `,
  styles: `
    .profile {
      max-width: 40rem;
      margin: 0 auto;
      padding: 4rem 1.5rem;
      display: flex;
      flex-direction: column;
      align-items: center;
      text-align: center;
    }
    .bubble {
      width: 96px;
      height: 96px;
      border-radius: 50%;
      display: grid;
      place-items: center;
      margin-bottom: 1.5rem;
      background: var(--area-accent);
      color: var(--area-on-accent);
      font-size: 2.5rem;
      font-weight: 600;
      box-shadow: 0 0 0 8px color-mix(in srgb, var(--area-accent) 15%, transparent);
    }
    h1 {
      margin-bottom: 0.25rem;
    }
    .email {
      margin: 0;
      font-size: 1.125rem;
      color: var(--area-ink);
      overflow-wrap: anywhere;
    }
    .since {
      margin: 0.25rem 0 0;
      color: var(--area-muted);
    }
    .cards {
      width: 100%;
      margin-top: 2.5rem;
      display: grid;
      gap: 1rem;
      text-align: left;
    }
    .card-block {
      padding: 1.5rem;
      border-radius: 24px;
      background: var(--area-card);
      display: grid;
      gap: 0.75rem;
      justify-items: start;
    }
    .card-block h2 {
      margin: 0;
      font-size: 1.0625rem;
    }
    .row {
      display: flex;
      flex-wrap: wrap;
      gap: 0.5rem;
    }
    .form-error {
      margin: 0;
    }
  `,
})
export class Profile {
  protected readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly lang = toSignal(inject(TranslocoService).langChanges$, { requireSync: true });

  protected readonly pending = signal(false);
  protected readonly failed = signal(false);

  protected readonly initial = computed(() => {
    const email = this.session.user()?.email ?? '';
    return [...email][0]?.toUpperCase() ?? '?';
  });

  /** The creation date, written in the language shown. */
  protected readonly since = computed(() => {
    const created = this.session.user()?.created_at;
    if (!created) {
      return null;
    }
    return new Intl.DateTimeFormat(this.lang(), { dateStyle: 'long' }).format(new Date(created));
  });

  protected async logout(): Promise<void> {
    this.pending.set(true);
    this.failed.set(false);
    try {
      await this.session.logout();
      await this.router.navigateByUrl('/');
    } catch {
      this.failed.set(true);
    } finally {
      this.pending.set(false);
    }
  }
}
