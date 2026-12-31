import { DOCUMENT } from '@angular/common';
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
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatSlideToggleChange, MatSlideToggleModule } from '@angular/material/slide-toggle';
import { Workflow, WorkflowsService } from '@api';
import { RouterLink } from '@angular/router';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { Catalogue } from '../../core/catalogue';

type Load = 'loading' | 'ready' | 'failed';
/** What the page says once a card is gone: deleted here, or found deleted elsewhere. */
type Announcement = 'workflows.deleted' | 'workflows.vanished';

@Component({
  selector: 'app-workflows',
  imports: [
    MatButtonModule,
    MatCardModule,
    MatProgressBarModule,
    MatSlideToggleModule,
    RouterLink,
    TranslocoPipe,
  ],
  template: `
    <section class="workflows">
      <div class="heading">
        <h1 #title tabindex="-1">{{ 'workflows.title' | transloco }}</h1>
        <a mat-flat-button routerLink="/workflows/new">{{ 'workflows.create' | transloco }}</a>
      </div>
      <!-- Outside the cards: still there to be read once a deleted card is gone. -->
      <p class="visually-hidden" role="status">
        @if (announcement(); as a) {
          {{ a.key | transloco: { name: a.name } }}
        }
      </p>

      @switch (load()) {
        @case ('loading') {
          <mat-progress-bar
            mode="indeterminate"
            [attr.aria-label]="'workflows.loading' | transloco"
          />
        }
        @case ('failed') {
          <div class="form-error" role="alert">
            <p>{{ loadError()?.key ?? 'errors.unexpected' | transloco }}</p>
            <button mat-stroked-button type="button" (click)="refresh()">
              {{ 'workflows.retry' | transloco }}
            </button>
          </div>
        }
        @case ('ready') {
          @if (workflows().length === 0) {
            <mat-card class="empty" appearance="outlined">
              <mat-card-content>
                <p>{{ 'workflows.empty' | transloco }}</p>
              </mat-card-content>
            </mat-card>
          } @else {
            <ul class="list">
              @for (workflow of workflows(); track workflow.id) {
                <li>
                  <mat-card appearance="outlined">
                    <mat-card-content class="item">
                      <div class="details">
                        <h2 [id]="'name-' + workflow.id">{{ workflow.name }}</h2>
                        <p class="summary">
                          {{
                            'workflows.trigger'
                              | transloco: { name: catalogue.name(workflow.trigger.type) }
                          }}
                          ·
                          {{
                            reactionsKey(workflow.reactions.length)
                              | transloco: { count: workflow.reactions.length }
                          }}
                          @if (workflow.condition; as condition) {
                            ·
                            {{
                              'workflows.withCondition'
                                | transloco
                                  : {
                                      then: condition.then_reactions.length,
                                      else: condition.else_reactions.length,
                                    }
                            }}
                          }
                        </p>
                        @if (workflow.paused) {
                          <!-- The server sets paused whether the workflow is on or off. -->
                          <p class="paused">
                            {{
                              (workflow.active ? 'workflows.paused' : 'workflows.pausedOff')
                                | transloco
                            }}
                          </p>
                        }
                        <div role="status">
                          @if (errors()[workflow.id]; as err) {
                            <p class="form-error">
                              @for (m of err; track $index) {
                                {{ m.key | transloco: withServiceName(m.params) }}
                              }
                            </p>
                          }
                        </div>
                      </div>
                      <div class="switch">
                        <!-- The visible state repeats aria-checked: hidden from screen readers. -->
                        <span aria-hidden="true">
                          {{ (workflow.active ? 'workflows.on' : 'workflows.off') | transloco }}
                        </span>
                        <mat-slide-toggle
                          [checked]="workflow.active"
                          [disabled]="pending()[workflow.id]"
                          [aria-labelledby]="'name-' + workflow.id"
                          (change)="toggle(workflow, $event)"
                        />
                      </div>
                    </mat-card-content>
                    <mat-card-actions class="card-actions">
                      <!-- Each action names its workflow for screen readers. -->
                      <a mat-button [routerLink]="['/workflows', workflow.id, 'runs']">
                        {{ 'workflows.runs' | transloco }}
                        <span class="visually-hidden">{{ workflow.name }}</span>
                      </a>
                      <a mat-button [routerLink]="['/workflows', workflow.id, 'edit']">
                        {{ 'workflows.edit' | transloco }}
                        <span class="visually-hidden">{{ workflow.name }}</span>
                      </a>
                      <button
                        mat-button
                        type="button"
                        [disabled]="pending()[workflow.id]"
                        (click)="remove(workflow)"
                      >
                        {{ 'workflows.delete' | transloco }}
                        <span class="visually-hidden">{{ workflow.name }}</span>
                      </button>
                    </mat-card-actions>
                  </mat-card>
                </li>
              }
            </ul>
          }
        }
      }
    </section>
  `,
  styles: `
    .card-actions {
      justify-content: flex-end;
      gap: 0.5rem;
    }
    .heading {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      justify-content: space-between;
      gap: 1rem;
      margin-bottom: 2rem;
    }
    .heading h1 {
      margin: 0;
    }
    /* Same width and margins as the builder: the list and the editor read as one place. */
    .workflows {
      max-width: 52rem;
      margin: 0 auto;
      padding: 3rem 1.25rem;
    }
    .list {
      list-style: none;
      margin: 0;
      padding: 0;
      display: grid;
      gap: 1rem;
    }
    mat-card-content > p {
      margin: 0;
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
      margin: 0;
      font-size: 1.125rem;
      font-weight: 600;
      letter-spacing: -0.01em;
      color: var(--area-ink);
      overflow-wrap: anywhere;
    }
    .summary,
    .paused {
      margin: 0.25rem 0 0;
      font: var(--mat-sys-body-medium);
      color: var(--area-muted);
    }
    .paused {
      color: var(--mat-sys-tertiary);
    }
    .form-error {
      margin-top: 0.5rem;
    }
    .switch {
      display: flex;
      align-items: center;
      gap: 0.5rem;
      flex-shrink: 0;
    }
    @media (max-width: 480px) {
      .item {
        flex-direction: column;
        align-items: flex-start;
      }
    }
  `,
})
export class Workflows implements OnInit {
  private readonly api = inject(WorkflowsService);
  protected readonly catalogue = inject(Catalogue);
  private readonly transloco = inject(TranslocoService);
  private readonly document = inject(DOCUMENT);
  private readonly injector = inject(Injector);
  private readonly title = viewChild<ElementRef<HTMLElement>>('title');
  /** Said once a card is gone: deleted here, or found deleted elsewhere. */
  protected readonly announcement = signal<{ key: Announcement; name: string } | null>(null);

  protected readonly load = signal<Load>('loading');
  protected readonly loadError = signal<UiError | null>(null);
  protected readonly workflows = signal<readonly Workflow[]>([]);
  protected readonly pending = signal<Readonly<Record<string, boolean>>>({});
  protected readonly errors = signal<
    Readonly<Record<string, readonly { key: string; params: Readonly<Record<string, string>> }[]>>
  >({});

  ngOnInit(): void {
    void this.refresh();
  }

  protected async refresh(): Promise<void> {
    this.load.set('loading');
    // A catalogue that failed earlier is asked again: the names come back with the list.
    void this.catalogue.load();
    try {
      this.workflows.set(await firstValueFrom(this.api.listWorkflows()));
      this.load.set('ready');
    } catch (error: unknown) {
      this.loadError.set(toUiError(error));
      this.load.set('failed');
    }
  }

  /** "1 réaction" or "3 réactions": the plural rule of the current language picks the key. */
  protected reactionsKey(count: number): string {
    return `workflows.reactions.${this.plural(count)}`;
  }

  private plural(count: number): string {
    return new Intl.PluralRules(this.transloco.getActiveLang()).select(count) === 'one'
      ? 'one'
      : 'other';
  }

  /** The service is named at display time, so its name follows a change of language. */
  protected withServiceName(
    params: Readonly<Record<string, string>>,
  ): Readonly<Record<string, string>> {
    return params['service']
      ? { ...params, service: this.catalogue.name(params['service']) }
      : params;
  }

  /** Deletes a workflow and its runs, after the user confirms (contract: no undo). */
  protected async remove(workflow: Workflow): Promise<void> {
    const question = this.transloco.translate('workflows.confirmDelete', { name: workflow.name });
    if (!this.document.defaultView?.confirm(question)) {
      return;
    }
    const id = workflow.id;
    this.pending.update((p) => ({ ...p, [id]: true }));
    this.errors.update((e) => Object.fromEntries(Object.entries(e).filter(([key]) => key !== id)));
    try {
      await firstValueFrom(this.api.deleteWorkflow(id));
      this.dropDeleted(workflow, 'workflows.deleted');
    } catch (error: unknown) {
      const uiError = toUiError(error);
      if (uiError.code === 'not_found') {
        // Already deleted elsewhere (another tab): the wanted result is reached.
        this.dropDeleted(workflow, 'workflows.deleted');
        return;
      }
      // The generic message speaks of editing: deleting an active workflow gets its own.
      const key = uiError.code === 'workflow_active' ? 'workflows.deleteActive' : uiError.key;
      this.errors.update((e) => ({ ...e, [id]: [{ key, params: {} }] }));
    } finally {
      this.pending.update((p) => ({ ...p, [id]: false }));
    }
  }

  /**
   * Removes the card, says so, and puts the focus on the page title: the button that had it
   * is gone with its card (WCAG 2.4.3).
   */
  private dropDeleted(workflow: Workflow, key: Announcement): void {
    this.workflows.update((list) => list.filter((w) => w.id !== workflow.id));
    this.announcement.set({ key, name: workflow.name });
    afterNextRender(() => this.title()?.nativeElement.focus(), { injector: this.injector });
  }

  protected async toggle(workflow: Workflow, event: MatSlideToggleChange): Promise<void> {
    const id = workflow.id;
    this.pending.update((p) => ({ ...p, [id]: true }));
    this.errors.update((e) => Object.fromEntries(Object.entries(e).filter(([key]) => key !== id)));
    try {
      const request = event.checked
        ? this.api.activateWorkflow(id)
        : this.api.deactivateWorkflow(id);
      const updated = await firstValueFrom(request);
      this.workflows.update((list) => list.map((w) => (w.id === id ? updated : w)));
    } catch (error: unknown) {
      event.source.checked = workflow.active;
      const uiError = toUiError(error);
      if (uiError.code === 'not_found') {
        // Deleted in the meantime (another tab): the card goes, and the page says why.
        this.dropDeleted(workflow, 'workflows.vanished');
        return;
      }
      const messages = uiError.fields.length
        ? uiError.fields.map((f) => ({ key: f.key, params: f.params }))
        : [{ key: uiError.key, params: {} }];
      this.errors.update((e) => ({ ...e, [id]: unique(messages) }));
    } finally {
      this.pending.update((p) => ({ ...p, [id]: false }));
    }
  }
}

interface Message {
  readonly key: string;
  readonly params: Readonly<Record<string, string>>;
}

/** The API reports one error per node: two GitHub nodes give the same message twice. */
function unique(messages: readonly Message[]): Message[] {
  const seen = new Set<string>();
  return messages.filter((m) => {
    const id = m.key + JSON.stringify(m.params);
    if (seen.has(id)) {
      return false;
    }
    seen.add(id);
    return true;
  });
}
