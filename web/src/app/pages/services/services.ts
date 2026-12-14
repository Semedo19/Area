import { Component, computed, HostListener, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { AboutService, Subscription, SubscriptionsService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { Catalogue } from '../../core/catalogue';
import { ExternalNavigation } from '../../core/external-navigation';

type Load = 'loading' | 'ready' | 'failed';
type Link = 'linked' | 'reconnect' | 'unlinked' | 'none';

@Component({
  selector: 'app-services',
  imports: [MatButtonModule, MatCardModule, MatProgressBarModule, TranslocoPipe],
  template: `
    <section class="services">
      <h1>{{ 'services.title' | transloco }}</h1>
      <p class="intro">{{ 'services.intro' | transloco }}</p>

      @switch (load()) {
        @case ('loading') {
          <mat-progress-bar
            mode="indeterminate"
            [attr.aria-label]="'services.loading' | transloco"
          />
        }
        @case ('failed') {
          <div class="form-error" role="alert">
            <p>{{ loadError()?.key ?? 'errors.unexpected' | transloco }}</p>
            <button mat-stroked-button type="button" (click)="refresh()">
              {{ 'services.retry' | transloco }}
            </button>
          </div>
        }
        @case ('ready') {
          <ul class="list">
            @for (service of catalogue.services(); track service.id) {
              <li>
                <mat-card appearance="outlined">
                  <mat-card-content class="item">
                    <div class="details">
                      <h2 [id]="'service-' + service.id">{{ catalogue.text(service.name) }}</h2>
                      <p class="description">{{ catalogue.text(service.description) }}</p>
                      <p class="state" [class.warning]="link(service) === 'reconnect'">
                        {{ 'services.state.' + link(service) | transloco }}
                      </p>
                      <div role="status">
                        @if (errors()[service.id]; as err) {
                          <p class="form-error">{{ err.key | transloco }}</p>
                        }
                      </div>
                    </div>
                    @if (link(service) === 'unlinked' || link(service) === 'reconnect') {
                      <button
                        mat-flat-button
                        type="button"
                        [disabled]="pending() === service.id"
                        (click)="connect(service)"
                      >
                        {{
                          (link(service) === 'reconnect'
                            ? 'services.reconnect'
                            : 'services.connect'
                          ) | transloco
                        }}
                        <!-- Read as « Relier GitHub »: each button names its service. -->
                        <span class="visually-hidden">{{ catalogue.text(service.name) }}</span>
                      </button>
                    }
                  </mat-card-content>
                </mat-card>
              </li>
            }
          </ul>
        }
      }
    </section>
  `,
  styles: `
    .services {
      max-width: 48rem;
      margin: 0 auto;
      padding: 2rem 1rem;
    }
    .intro {
      margin: 0 0 1rem;
    }
    .list {
      list-style: none;
      margin: 0;
      padding: 0;
      display: grid;
      gap: 0.75rem;
    }
    .item {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 1rem;
    }
    .details {
      min-width: 0;
    }
    h2 {
      font: var(--mat-sys-title-medium);
      margin: 0;
    }
    .description,
    .state {
      margin: 0.25rem 0 0;
      font: var(--mat-sys-body-medium);
      color: var(--mat-sys-on-surface-variant);
    }
    .state.warning {
      color: var(--mat-sys-tertiary);
    }
    .form-error {
      margin-top: 0.5rem;
    }
    .visually-hidden {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }
    @media (max-width: 480px) {
      .item {
        flex-direction: column;
        align-items: flex-start;
      }
    }
  `,
})
export class Services implements OnInit {
  private readonly api = inject(SubscriptionsService);
  private readonly external = inject(ExternalNavigation);
  protected readonly catalogue = inject(Catalogue);

  protected readonly load = signal<Load>('loading');
  protected readonly loadError = signal<UiError | null>(null);
  protected readonly pending = signal<string | null>(null);
  protected readonly errors = signal<Readonly<Record<string, UiError>>>({});
  private readonly subscriptions = signal<readonly Subscription[]>([]);
  private readonly states = computed(
    () => new Map(this.subscriptions().map((s) => [s.service, s.state])),
  );

  ngOnInit(): void {
    void this.refresh();
  }

  /**
   * Back from the consent page, the browser may restore this page from its cache, with the
   * button still disabled by connect(): enable it again.
   */
  @HostListener('window:pageshow')
  protected onPageShow(): void {
    this.pending.set(null);
  }

  protected async refresh(): Promise<void> {
    this.load.set('loading');
    const [loaded, subscriptions] = await Promise.all([
      this.catalogue.load(),
      firstValueFrom(this.api.listSubscriptions()).catch((error: unknown) => toUiError(error)),
    ]);
    if (!Array.isArray(subscriptions)) {
      this.failLoad(subscriptions);
      return;
    }
    if (!loaded) {
      this.failLoad({ code: 'unexpected', key: 'services.catalogueUnavailable', fields: [] });
      return;
    }
    this.subscriptions.set(subscriptions);
    this.load.set('ready');
  }

  private failLoad(error: UiError): void {
    this.loadError.set(error);
    this.load.set('failed');
  }

  /** How the user links this service, from the catalogue and their Subscriptions. */
  protected link(service: AboutService): Link {
    switch (this.states().get(service.id)) {
      case 'active':
        return 'linked';
      case 'needs_reconnect':
        return 'reconnect';
    }
    // Only oauth2 is linked from here; any other value, known or future, needs no button.
    return service.subscription === 'oauth2' ? 'unlinked' : 'none';
  }

  protected async connect(service: AboutService): Promise<void> {
    this.pending.set(service.id);
    this.errors.update((e) =>
      Object.fromEntries(Object.entries(e).filter(([id]) => id !== service.id)),
    );
    try {
      const redirect = await firstValueFrom(
        this.api.authorizeSubscription(service.id, { client: 'web' }),
      );
      if (this.external.go(redirect.authorization_url)) {
        return;
      }
      this.fail(service.id, toUiError(new Error('invalid authorization url')));
    } catch (error: unknown) {
      const uiError = toUiError(error);
      // 404 here: this server has no OAuth2 application for the service (contract).
      this.fail(
        service.id,
        uiError.code === 'not_found' ? { ...uiError, key: 'services.notLinkable' } : uiError,
      );
    }
  }

  private fail(id: string, error: UiError): void {
    this.errors.update((e) => ({ ...e, [id]: error }));
    this.pending.set(null);
  }
}
