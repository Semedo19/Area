import { NgTemplateOutlet } from '@angular/common';
import { Component, inject, OnInit, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { Run, RunsService } from '@api';
import { TranslocoPipe, TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError } from '../../core/api-errors';
import { Catalogue } from '../../core/catalogue';
import { formatDate, formatValue, PublishedValue, publishedValues } from './run-format';
import { StatusBadge } from './status-badge';

type Load = 'loading' | 'ready' | 'failed';

/** One run: what started it, then each step with its outcome (#94, ADR 0013). */
@Component({
  selector: 'app-run-detail',
  imports: [
    MatButtonModule,
    MatCardModule,
    MatProgressBarModule,
    NgTemplateOutlet,
    RouterLink,
    StatusBadge,
    TranslocoPipe,
  ],
  styleUrl: './runs.css',
  templateUrl: './run-detail.html',
})
export class RunDetail implements OnInit {
  private readonly api = inject(RunsService);
  private readonly transloco = inject(TranslocoService);
  private readonly id = inject(ActivatedRoute).snapshot.paramMap.get('id') ?? '';
  protected readonly catalogue = inject(Catalogue);

  protected readonly load = signal<Load>('loading');
  protected readonly errorKey = signal('errors.unexpected');
  protected readonly run = signal<Run | null>(null);

  ngOnInit(): void {
    void this.refresh();
  }

  protected async refresh(): Promise<void> {
    this.load.set('loading');
    // Without the catalogue, the steps show the ids of their types: the run stays readable.
    void this.catalogue.load();
    try {
      this.run.set(await firstValueFrom(this.api.getRun(this.id)));
      this.load.set('ready');
    } catch (error: unknown) {
      const uiError = toUiError(error);
      this.errorKey.set(uiError.code === 'not_found' ? 'runs.runGone' : uiError.key);
      this.load.set('failed');
    }
  }

  protected values(
    type: string | undefined,
    outputs: Readonly<Record<string, unknown>> | undefined,
  ): readonly PublishedValue[] {
    return publishedValues(outputs, type ? this.catalogue.nodeType(type) : undefined, (texts) =>
      this.catalogue.text(texts),
    );
  }

  protected show(value: PublishedValue): string {
    return formatValue(value, this.transloco.getActiveLang(), {
      yes: this.transloco.translate('runs.yes'),
      no: this.transloco.translate('runs.no'),
      empty: this.transloco.translate('runs.emptyValue'),
    });
  }

  protected date(value: string): string {
    return formatDate(value, this.transloco.getActiveLang());
  }

  protected attemptsKey(count: number): string {
    const one = new Intl.PluralRules(this.transloco.getActiveLang()).select(count) === 'one';
    return `runs.attempts.${one ? 'one' : 'other'}`;
  }
}
