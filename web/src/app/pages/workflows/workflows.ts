import { Component, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatSlideToggleChange, MatSlideToggleModule } from '@angular/material/slide-toggle';
import { Workflow, WorkflowsService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { Catalogue } from '../../core/catalogue';

type Load = 'loading' | 'ready' | 'failed';

@Component({
  selector: 'app-workflows',
  imports: [
    MatButtonModule,
    MatCardModule,
    MatProgressBarModule,
    MatSlideToggleModule,
    TranslocoPipe,
  ],
  template: `
    <section class="workflows">
      <h1>{{ 'workflows.title' | transloco }}</h1>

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
                            'workflows.reactions' | transloco: { count: reactionCount(workflow) }
                          }}
                          @if (workflow.condition) {
                            · {{ 'workflows.withCondition' | transloco }}
                          }
                        </p>
                        @if (workflow.active && workflow.paused) {
                          <p class="paused">{{ 'workflows.paused' | transloco }}</p>
                        }
                        <div role="status">
                          @if (errors()[workflow.id]; as err) {
                            <p class="form-error">
                              @for (m of err; track $index) {
                                {{ m.key | transloco: m.params }}
                              }
                            </p>
                          }
                        </div>
                      </div>
                      <mat-slide-toggle
                        [checked]="workflow.active"
                        [disabled]="pending()[workflow.id]"
                        [attr.aria-describedby]="'name-' + workflow.id"
                        (change)="toggle(workflow, $event)"
                      >
                        {{ (workflow.active ? 'workflows.on' : 'workflows.off') | transloco }}
                      </mat-slide-toggle>
                    </mat-card-content>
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
    .workflows {
      max-width: 48rem;
      margin: 0 auto;
      padding: 2rem 1rem;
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
      overflow-wrap: anywhere;
    }
    .summary,
    .paused {
      margin: 0.25rem 0 0;
      font: var(--mat-sys-body-medium);
      color: var(--mat-sys-on-surface-variant);
    }
    .paused {
      color: var(--mat-sys-tertiary);
    }
    .form-error {
      margin-top: 0.5rem;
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

  protected readonly load = signal<Load>('loading');
  protected readonly loadError = signal<UiError | null>(null);
  protected readonly workflows = signal<readonly Workflow[]>([]);
  protected readonly pending = signal<Readonly<Record<string, boolean>>>({});
  protected readonly errors = signal<
    Readonly<Record<string, readonly { key: string; params: Readonly<Record<string, string>> }[]>>
  >({});

  ngOnInit(): void {
    void this.catalogue.load();
    void this.refresh();
  }

  protected async refresh(): Promise<void> {
    this.load.set('loading');
    try {
      this.workflows.set(await firstValueFrom(this.api.listWorkflows()));
      this.load.set('ready');
    } catch (error: unknown) {
      this.loadError.set(toUiError(error));
      this.load.set('failed');
    }
  }

  protected reactionCount(workflow: Workflow): number {
    return (
      workflow.reactions.length +
      (workflow.condition?.then_reactions.length ?? 0) +
      (workflow.condition?.else_reactions.length ?? 0)
    );
  }

  private withServiceName(
    params: Readonly<Record<string, string>>,
  ): Readonly<Record<string, string>> {
    return params['service']
      ? { ...params, service: this.catalogue.name(params['service']) }
      : params;
  }

  protected async toggle(workflow: Workflow, event: MatSlideToggleChange): Promise<void> {
    const id = workflow.id;
    this.pending.update((p) => ({ ...p, [id]: true }));
    this.errors.update((e) => ({ ...e, [id]: [] }));
    try {
      const request = event.checked
        ? this.api.activateWorkflow(id)
        : this.api.deactivateWorkflow(id);
      const updated = await firstValueFrom(request);
      this.workflows.update((list) => list.map((w) => (w.id === id ? updated : w)));
    } catch (error: unknown) {
      event.source.checked = workflow.active;
      const uiError = toUiError(error);
      const messages = uiError.fields.length
        ? uiError.fields.map((f) => ({ key: f.key, params: this.withServiceName(f.params) }))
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
