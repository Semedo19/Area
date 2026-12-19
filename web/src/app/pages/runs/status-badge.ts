import { Component, computed, input } from '@angular/core';
import { RunStatus, StepStatus } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';

/** The status of a run or of a step. It is always written: the color only repeats it. */
@Component({
  selector: 'app-status-badge',
  imports: [TranslocoPipe],
  template: `<span class="badge" [class]="tone()">{{ key() | transloco }}</span>`,
  styles: `
    .badge {
      display: inline-block;
      padding: 0.125rem 0.625rem;
      border-radius: var(--mat-sys-corner-full);
      font: var(--mat-sys-label-large);
      white-space: nowrap;
      background: var(--mat-sys-surface-container-highest);
      color: var(--mat-sys-on-surface);
    }
    .success {
      background: var(--mat-sys-primary-container);
      color: var(--mat-sys-on-primary-container);
    }
    .failure {
      background: var(--mat-sys-error-container);
      color: var(--mat-sys-on-error-container);
    }
  `,
})
export class StatusBadge {
  readonly kind = input.required<'status' | 'step'>();
  readonly status = input.required<RunStatus | StepStatus>();

  protected readonly key = computed(() => `runs.${this.kind()}.${this.status()}`);
  protected readonly tone = computed(() => {
    switch (this.status()) {
      case 'succeeded':
        return 'success';
      case 'failed':
        return 'failure';
      default:
        return '';
    }
  });
}
