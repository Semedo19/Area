import { Component, input } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';
import { FieldError } from '../../core/api-errors';

@Component({
  selector: 'app-field-errors',
  imports: [TranslocoPipe],
  template: `
    @for (error of errors(); track error.key) {
      <p class="field-error" [id]="fieldId() + '-error'">
        {{ error.key | transloco: error.params }}
      </p>
    }
  `,
})
export class FieldErrors {
  readonly fieldId = input.required<string>();
  readonly errors = input.required<readonly Pick<FieldError, 'key' | 'params'>[]>();
}
