import { Component, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule, Validators } from '@angular/forms';
import { AuthService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';

@Component({
  selector: 'app-resend-confirmation',
  imports: [ReactiveFormsModule, TranslocoPipe],
  template: `
    <form class="resend" (ngSubmit)="submit()" novalidate>
      <label for="resend-email">{{ 'auth.email' | transloco }}</label>
      <input
        id="resend-email"
        type="email"
        autocomplete="email"
        [formControl]="email"
        [attr.aria-invalid]="email.invalid && email.touched"
      />
      <button type="submit" [disabled]="pending()">{{ 'resend.submit' | transloco }}</button>
      <p role="status">
        @if (sent()) {
          {{ 'resend.sent' | transloco }}
        }
        @if (error(); as err) {
          <span class="form-error">{{ err.key | transloco }}</span>
        }
      </p>
    </form>
  `,
})
export class ResendConfirmation implements OnInit {
  private readonly auth = inject(AuthService);

  readonly initialEmail = input('');
  protected readonly email = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required],
  });
  protected readonly pending = signal(false);
  protected readonly sent = signal(false);
  protected readonly error = signal<UiError | null>(null);

  ngOnInit(): void {
    this.email.setValue(this.initialEmail());
  }

  protected async submit(): Promise<void> {
    this.email.markAsTouched();
    if (this.email.invalid || this.pending()) {
      return;
    }
    this.pending.set(true);
    this.sent.set(false);
    this.error.set(null);
    try {
      await firstValueFrom(this.auth.resendConfirmation({ email: this.email.value }));
      this.sent.set(true);
    } catch (error: unknown) {
      this.error.set(toUiError(error));
    } finally {
      this.pending.set(false);
    }
  }
}
