import { Component, input } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';
import { FieldError } from '../../core/api-errors';

@Component({
  selector: 'app-field-errors',
  imports: [TranslocoPipe],
  template: `
    @if (errors().length) {
      <div [id]="fieldId() + '-error'">
        @for (error of errors(); track error.key) {
          <p class="field-error">{{ error.key | transloco: error.params }}</p>
        }
      </div>
    }
  `,
})
export class FieldErrors {
  readonly fieldId = input.required<string>();
  readonly errors = input.required<readonly Pick<FieldError, 'key' | 'params'>[]>();
}
