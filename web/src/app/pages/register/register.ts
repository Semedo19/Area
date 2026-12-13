import {
  afterNextRender,
  Component,
  ElementRef,
  inject,
  Injector,
  signal,
  viewChild,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { AuthService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { fieldErrors, FieldError, toUiError, UiError } from '../../core/api-errors';
import { codePointLength } from '../../core/validators';
import { FieldErrors } from '../../shared/field-errors/field-errors';
import { ResendConfirmation } from '../../shared/resend-confirmation/resend-confirmation';

const PASSWORD_MIN = 8;
const PASSWORD_MAX = 128;

type Field = 'email' | 'password';

@Component({
  selector: 'app-register',
  imports: [ReactiveFormsModule, RouterLink, TranslocoPipe, FieldErrors, ResendConfirmation],
  template: `
    <h1>{{ 'register.title' | transloco }}</h1>
    @if (registeredEmail(); as email) {
      <div #done class="form-success" role="status" tabindex="-1">
        <p>{{ 'register.checkEmail' | transloco: { email } }}</p>
      </div>
      <section aria-labelledby="resend-title">
        <h2 id="resend-title">{{ 'resend.title' | transloco }}</h2>
        <app-resend-confirmation [initialEmail]="email" />
      </section>
      <p>
        <a routerLink="/login">{{ 'register.toLogin' | transloco }}</a>
      </p>
    } @else {
      <form class="auth-form" [formGroup]="form" (ngSubmit)="submit()" novalidate>
        @if (error(); as err) {
          <div #summary class="form-error" role="alert" tabindex="-1">
            {{ err.key | transloco }}
          </div>
        }
        <label for="email">{{ 'auth.email' | transloco }}</label>
        <input
          id="email"
          type="email"
          autocomplete="email"
          formControlName="email"
          [attr.aria-invalid]="errorsFor('email').length > 0"
          [attr.aria-describedby]="errorsFor('email').length ? 'email-error' : null"
        />
        <app-field-errors fieldId="email" [errors]="errorsFor('email')" />

        <label for="password">{{ 'auth.password' | transloco }}</label>
        <input
          id="password"
          type="password"
          autocomplete="new-password"
          formControlName="password"
          [attr.aria-invalid]="errorsFor('password').length > 0"
          [attr.aria-describedby]="
            errorsFor('password').length ? 'password-hint password-error' : 'password-hint'
          "
        />
        <p id="password-hint" class="hint">{{ 'register.passwordHint' | transloco: limits }}</p>
        <app-field-errors fieldId="password" [errors]="errorsFor('password')" />

        <button type="submit" [disabled]="pending()">{{ 'register.submit' | transloco }}</button>
      </form>
      <p>
        {{ 'register.haveAccount' | transloco }}
        <a routerLink="/login">{{ 'register.toLogin' | transloco }}</a>
      </p>
    }
  `,
})
export class Register {
  private readonly auth = inject(AuthService);
  private readonly injector = inject(Injector);
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');
  private readonly done = viewChild<ElementRef<HTMLElement>>('done');

  protected readonly limits = { min: `${PASSWORD_MIN}`, max: `${PASSWORD_MAX}` };
  protected readonly pending = signal(false);
  protected readonly submitted = signal(false);
  protected readonly error = signal<UiError | null>(null);
  protected readonly registeredEmail = signal<string | null>(null);
  protected readonly form = new FormGroup({
    email: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    password: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, codePointLength(PASSWORD_MIN, PASSWORD_MAX)],
    }),
  });

  protected errorsFor(field: Field): readonly Pick<FieldError, 'key' | 'params'>[] {
    const control = this.form.controls[field];
    if (this.submitted() && control.hasError('required')) {
      return [{ key: 'errors.required', params: {} }];
    }
    if (this.submitted() && control.hasError('minlength')) {
      return [{ key: 'errors.validation.password_too_short', params: this.limits }];
    }
    if (this.submitted() && control.hasError('maxlength')) {
      return [{ key: 'errors.validation.password_too_long', params: this.limits }];
    }
    const server = fieldErrors(this.error(), field);
    if (this.error()?.code === 'email_already_registered' && field === 'email') {
      return [{ key: 'errors.api.email_already_registered', params: {} }];
    }
    return server;
  }

  protected async submit(): Promise<void> {
    this.submitted.set(true);
    if (this.form.invalid || this.pending()) {
      return;
    }
    this.pending.set(true);
    this.error.set(null);
    try {
      const credentials = this.form.getRawValue();
      await firstValueFrom(this.auth.register(credentials));
      this.registeredEmail.set(credentials.email);
      this.focus(this.done);
    } catch (error: unknown) {
      this.error.set(toUiError(error));
      this.focus(this.summary);
    } finally {
      this.pending.set(false);
    }
  }

  private focus(target: () => ElementRef<HTMLElement> | undefined): void {
    afterNextRender(() => target()?.nativeElement.focus(), { injector: this.injector });
  }
}
