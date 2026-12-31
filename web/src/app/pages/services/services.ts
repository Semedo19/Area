import { Component, computed, HostListener, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { AboutNodeType, AboutService, Subscription, SubscriptionsService } from '@api';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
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
          <p class="summary">
            <span class="summary-dot" aria-hidden="true"></span>
            {{ summaryKey() | transloco: { linked: linkedCount(), total: linkable().length } }}
          </p>
          <ul class="list grid">
            @for (service of catalogue.services(); track service.id) {
              <li>
                <mat-card appearance="outlined" class="service" [attr.data-state]="link(service)">
                  <div class="top">
                    <span class="badge" aria-hidden="true">{{ initial(service) }}</span>
                    <h2>{{ catalogue.name(service.id) }}</h2>
                    <span class="pill">{{ 'services.state.' + link(service) | transloco }}</span>
                  </div>
                  <p class="description">{{ catalogue.text(service.description) }}</p>
                  @if (link(service) === 'reconnect') {
                    <p class="warning">{{ 'services.reconnectHelp' | transloco }}</p>
                  }

                  <!-- What the service can do, read from the catalogue. -->
                  @if (actions(service).length > 0) {
                    <div class="can">
                      <p class="can-title">{{ 'services.triggers' | transloco }}</p>
                      <ul class="tags">
                        @for (node of actions(service); track node.id) {
                          <li>{{ catalogue.text(node.name) }}</li>
                        }
                      </ul>
                    </div>
                  }
                  @if (reactions(service).length > 0) {
                    <div class="can">
                      <p class="can-title">{{ 'services.reactions' | transloco }}</p>
                      <ul class="tags">
                        @for (node of reactions(service); track node.id) {
                          <li>{{ catalogue.text(node.name) }}</li>
                        }
                      </ul>
                    </div>
                  }

                  <div role="status">
                    @if (errors()[service.id]; as err) {
                      <p class="form-error">{{ err.key | transloco }}</p>
                    }
                  </div>
                  <div class="foot">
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
                        <span class="visually-hidden">{{ catalogue.name(service.id) }}</span>
                      </button>
                    } @else if (link(service) === 'linked') {
                      <p class="ready">{{ 'services.ready' | transloco }}</p>
                    }
                  </div>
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
      max-width: 64rem;
      margin: 0 auto;
      padding: 3rem 1.25rem;
    }
    .intro {
      margin: 0;
      font-size: 1.125rem;
      color: var(--area-muted);
    }
    .summary {
      display: inline-flex;
      align-items: center;
      gap: 0.5rem;
      margin: 1.25rem 0 2rem;
      padding: 0.375rem 0.875rem;
      border-radius: 999px;
      background: var(--area-card);
      font-size: 0.9375rem;
      font-weight: 600;
      color: var(--area-ink);
    }
    .summary-dot {
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: var(--area-accent);
    }
    .grid {
      list-style: none;
      margin: 0;
      padding: 0;
      display: grid;
      grid-template-columns: repeat(auto-fill, minmax(20rem, 1fr));
      gap: 1.25rem;
    }
    .service {
      height: 100%;
      box-sizing: border-box;
      padding: 1.5rem;
      display: flex;
      flex-direction: column;
      gap: 1rem;
    }
    .top {
      display: flex;
      align-items: center;
      gap: 0.875rem;
    }
    .badge {
      flex-shrink: 0;
      width: 48px;
      height: 48px;
      border-radius: 14px;
      display: grid;
      place-items: center;
      font-size: 1.25rem;
      font-weight: 700;
      background: color-mix(in srgb, var(--area-ink) 8%, transparent);
      color: var(--area-ink);
      transition:
        background 300ms var(--area-ease),
        color 300ms var(--area-ease);
    }
    [data-state='linked'] .badge {
      background: var(--area-accent);
      color: #ffffff;
    }
    h2 {
      flex: 1;
      margin: 0;
      font-size: 1.25rem;
      font-weight: 700;
      letter-spacing: -0.02em;
    }
    .pill {
      flex-shrink: 0;
      padding: 0.25rem 0.75rem;
      border-radius: 999px;
      font-size: 0.8125rem;
      font-weight: 600;
      border: 1.5px solid var(--area-hairline);
      color: var(--area-muted);
    }
    [data-state='linked'] .pill {
      border-color: transparent;
      background: color-mix(in srgb, var(--area-accent) 14%, transparent);
      color: var(--area-accent-text);
    }
    [data-state='reconnect'] .pill {
      border-color: transparent;
      background: var(--mat-sys-tertiary-container);
      color: var(--mat-sys-on-tertiary-container);
    }
    .description,
    .warning {
      margin: 0;
      line-height: 1.5;
      color: var(--area-muted);
    }
    .warning {
      color: var(--mat-sys-on-tertiary-container);
    }
    .can-title {
      margin: 0 0 0.5rem;
      font-size: 0.75rem;
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
      color: var(--area-muted);
    }
    .tags {
      list-style: none;
      margin: 0;
      padding: 0;
      display: flex;
      flex-wrap: wrap;
      gap: 0.375rem;
    }
    .tags li {
      padding: 0.25rem 0.75rem;
      border-radius: 999px;
      background: var(--area-canvas);
      font-size: 0.875rem;
      color: var(--area-ink);
    }
    .foot {
      margin-top: auto;
    }
    .foot button {
      width: 100%;
      min-height: 44px;
    }
    .ready {
      margin: 0;
      font-size: 0.9375rem;
      color: var(--area-muted);
    }
    .form-error {
      margin: 0;
    }
  `,
})
export class Services implements OnInit {
  private readonly api = inject(SubscriptionsService);
  private readonly external = inject(ExternalNavigation);
  protected readonly catalogue = inject(Catalogue);
  private readonly transloco = inject(TranslocoService);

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

  /** The services a user links: those the counter counts. */
  protected readonly linkable = computed(() =>
    this.catalogue.services().filter((service) => this.link(service) !== 'none'),
  );
  protected readonly linkedCount = computed(
    () => this.linkable().filter((service) => this.link(service) === 'linked').length,
  );

  /** "1 service relié" or "2 services reliés": the plural rule of the language picks the key. */
  protected summaryKey(): string {
    const rule = new Intl.PluralRules(this.transloco.getActiveLang()).select(this.linkedCount());
    return `services.summary.${rule === 'one' ? 'one' : 'other'}`;
  }

  protected initial(service: AboutService): string {
    return [...this.catalogue.name(service.id)][0]?.toUpperCase() ?? '?';
  }

  protected actions(service: AboutService): readonly AboutNodeType[] {
    return service.actions.filter((node) => !node.deprecated);
  }

  protected reactions(service: AboutService): readonly AboutNodeType[] {
    return service.reactions.filter((node) => !node.deprecated);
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
