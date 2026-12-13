import { Component, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { AuthService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { messages } from '../../core/form-errors';

@Component({
  selector: 'app-resend-confirmation',
  imports: [
    ReactiveFormsModule,
    TranslocoPipe,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
  ],
  template: `
    <form class="resend" (submit)="$event.preventDefault(); submit()" novalidate>
      <mat-form-field appearance="outline">
        <mat-label>{{ 'auth.email' | transloco }}</mat-label>
        <input matInput id="resend-email" type="email" autocomplete="email" [formControl]="email" />
        <mat-error id="resend-email-error">
          @for (m of messages(email); track m.key) {
            {{ m.key | transloco: m.params }}
          }
        </mat-error>
      </mat-form-field>
      <button mat-stroked-button type="submit" [disabled]="pending()">
        {{ 'resend.submit' | transloco }}
      </button>
    </form>
    <div role="status">
      @if (sent()) {
        <p class="form-success">{{ 'resend.sent' | transloco }}</p>
      }
      @if (error(); as err) {
        <p class="form-error">{{ err.key | transloco }}</p>
      }
    </div>
  `,
  styles: `
    .resend {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: 0.5rem;
    }
    mat-form-field {
      flex: 1 1 14rem;
    }
  `,
})
export class ResendConfirmation implements OnInit {
  private readonly auth = inject(AuthService);

  readonly initialEmail = input('');
  protected readonly messages = messages;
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
