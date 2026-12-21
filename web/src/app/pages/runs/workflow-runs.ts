import { HttpErrorResponse } from '@angular/common/http';
import {
  afterNextRender,
  Component,
  ElementRef,
  inject,
  Injector,
  OnInit,
  signal,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { RunsService, RunSummary, WorkflowsService } from '@api';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError } from '../../core/api-errors';
import { formatDate } from './run-format';
import { StatusBadge } from './status-badge';

type Load = 'loading' | 'ready' | 'failed';

/** The runs of one workflow, the latest first, page by page (#94). */
@Component({
  selector: 'app-workflow-runs',
  imports: [
    MatButtonModule,
    MatCardModule,
    MatProgressBarModule,
    RouterLink,
    StatusBadge,
    TranslocoPipe,
  ],
  styleUrl: './runs.css',
  template: `
    <section class="runs">
      <a mat-button routerLink="/workflows">{{ 'runs.back' | transloco }}</a>
      <div class="heading">
        <h1>{{ 'runs.listTitle' | transloco }}</h1>
        <button
          mat-stroked-button
          type="button"
          disabledInteractive
          [disabled]="busy()"
          (click)="refresh()"
        >
          {{ 'runs.refresh' | transloco }}
        </button>
      </div>

      @switch (load()) {
        @case ('loading') {
          <mat-progress-bar mode="indeterminate" [attr.aria-label]="'runs.loading' | transloco" />
        }
        @case ('failed') {
          <p class="form-error" role="alert">{{ errorKey() | transloco }}</p>
        }
        @case ('ready') {
          <p>{{ 'runs.forWorkflow' | transloco: { name: workflowName() } }}</p>
          @if (runs().length === 0) {
            <mat-card appearance="outlined">
              <mat-card-content>
                <p>{{ 'runs.empty' | transloco }}</p>
              </mat-card-content>
            </mat-card>
          } @else {
            <ul class="list">
              @for (run of runs(); track run.id) {
                <li>
                  <mat-card appearance="outlined">
                    <mat-card-content class="item">
                      <div>
                        <a class="run" [routerLink]="['/runs', run.id]">
                          {{ 'runs.started' | transloco: { date: date(run.created_at) } }}
                        </a>
                        <p class="muted">
                          @if (run.finished_at; as finished) {
                            {{ 'runs.finished' | transloco: { date: date(finished) } }}
                          } @else {
                            {{ 'runs.notFinished' | transloco }}
                          }
                        </p>
                      </div>
                      <app-status-badge kind="status" [status]="run.status" />
                    </mat-card-content>
                  </mat-card>
                </li>
              }
            </ul>
            @if (moreErrorKey(); as key) {
              <p class="form-error" role="alert">{{ key | transloco }}</p>
            }
            @if (nextCursor()) {
              <button
                class="more"
                mat-stroked-button
                type="button"
                disabledInteractive
                [disabled]="busy()"
                (click)="more()"
              >
                {{ 'runs.more' | transloco }}
              </button>
            }
          }
        }
      }
    </section>
  `,
})
export class WorkflowRuns implements OnInit {
  private readonly api = inject(RunsService);
  private readonly workflows = inject(WorkflowsService);
  private readonly transloco = inject(TranslocoService);
  private readonly injector = inject(Injector);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly workflowId = inject(ActivatedRoute).snapshot.paramMap.get('id') ?? '';

  protected readonly load = signal<Load>('loading');
  protected readonly busy = signal(false);
  protected readonly errorKey = signal('errors.unexpected');
  protected readonly moreErrorKey = signal<string | null>(null);
  protected readonly workflowName = signal('');
  protected readonly runs = signal<readonly RunSummary[]>([]);
  protected readonly nextCursor = signal<string | undefined>(undefined);

  ngOnInit(): void {
    void this.refresh();
  }

  protected async refresh(): Promise<void> {
    if (this.busy()) {
      return;
    }
    this.busy.set(true);
    this.load.set('loading');
    this.moreErrorKey.set(null);
    try {
      // The workflow gives its name, also without a run, and tells a deleted one from an empty
      // history: the list of the runs answers an empty page for both.
      const [name, page] = await Promise.all([
        this.readName(),
        firstValueFrom(this.api.listRuns(this.workflowId)),
      ]);
      if (name === null) {
        this.fail('runs.workflowGone');
        return;
      }
      this.workflowName.set(name);
      this.runs.set(page.items);
      this.nextCursor.set(page.next_cursor);
      this.load.set('ready');
    } catch (error: unknown) {
      // Only the id is read from the address: a 400 means it is malformed, so no such workflow.
      const uiError = toUiError(error);
      this.fail(uiError.code === 'invalid_request' ? 'runs.workflowGone' : uiError.key);
    } finally {
      this.busy.set(false);
    }
  }

  protected async more(): Promise<void> {
    if (this.busy()) {
      return;
    }
    this.busy.set(true);
    this.moreErrorKey.set(null);
    const shown = this.runs().length;
    try {
      const page = await firstValueFrom(
        this.api.listRuns(this.workflowId, undefined, undefined, this.nextCursor()),
      );
      this.runs.update((runs) => [...runs, ...page.items]);
      this.nextCursor.set(page.next_cursor);
      // The button leaves with the last page: the focus goes to the first run added (WCAG 2.4.3).
      afterNextRender(() => this.focusRun(shown), { injector: this.injector });
    } catch (error: unknown) {
      this.moreErrorKey.set(toUiError(error).key);
    } finally {
      this.busy.set(false);
    }
  }

  protected date(value: string): string {
    return formatDate(value, this.transloco.getActiveLang());
  }

  /** The name of the workflow, or null when it does not exist: only this 404 means so. */
  private async readName(): Promise<string | null> {
    try {
      return (await firstValueFrom(this.workflows.getWorkflow(this.workflowId))).name;
    } catch (error: unknown) {
      if (error instanceof HttpErrorResponse && error.status === 404) {
        return null;
      }
      throw error;
    }
  }

  private focusRun(index: number): void {
    const links = this.host.nativeElement.querySelectorAll<HTMLElement>('a.run');
    (links[index] ?? links[links.length - 1])?.focus();
  }

  private fail(key: string): void {
    this.errorKey.set(key);
    this.load.set('failed');
  }
}
