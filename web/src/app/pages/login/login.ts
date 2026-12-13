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
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { toUiError, UiError } from '../../core/api-errors';
import { safeReturnUrl } from '../../core/return-url';
import { SessionService } from '../../core/session';
import { FieldErrors } from '../../shared/field-errors/field-errors';
import { ResendConfirmation } from '../../shared/resend-confirmation/resend-confirmation';

@Component({
  selector: 'app-login',
  imports: [ReactiveFormsModule, RouterLink, TranslocoPipe, FieldErrors, ResendConfirmation],
  template: `
    <h1>{{ 'login.title' | transloco }}</h1>
    <form class="auth-form" [formGroup]="form" (ngSubmit)="submit()" novalidate>
      @if (error(); as err) {
        <div #summary class="form-error" role="alert" tabindex="-1">{{ err.key | transloco }}</div>
      }
      <label for="email">{{ 'auth.email' | transloco }}</label>
      <input
        id="email"
        type="email"
        autocomplete="email"
        formControlName="email"
        [attr.aria-invalid]="missing('email')"
        [attr.aria-describedby]="missing('email') ? 'email-error' : null"
      />
      <app-field-errors fieldId="email" [errors]="missing('email') ? required : []" />

      <label for="password">{{ 'auth.password' | transloco }}</label>
      <input
        id="password"
        type="password"
        autocomplete="current-password"
        formControlName="password"
        [attr.aria-invalid]="missing('password')"
        [attr.aria-describedby]="missing('password') ? 'password-error' : null"
      />
      <app-field-errors fieldId="password" [errors]="missing('password') ? required : []" />

      <button type="submit" [disabled]="pending()">{{ 'login.submit' | transloco }}</button>
    </form>

    @if (error()?.code === 'account_not_confirmed') {
      <section aria-labelledby="resend-title">
        <h2 id="resend-title">{{ 'resend.title' | transloco }}</h2>
        <app-resend-confirmation [initialEmail]="form.controls.email.value" />
      </section>
    }

    <p>
      {{ 'login.noAccount' | transloco }}
      <a routerLink="/register">{{ 'login.toRegister' | transloco }}</a>
    </p>
  `,
})
export class Login {
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly injector = inject(Injector);
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');

  protected readonly required = [{ key: 'errors.required', params: {} }];
  protected readonly pending = signal(false);
  protected readonly error = signal<UiError | null>(null);
  protected readonly submitted = signal(false);
  protected readonly form = new FormGroup({
    email: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    password: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
  });

  protected missing(field: 'email' | 'password'): boolean {
    return this.submitted() && this.form.controls[field].invalid;
  }

  protected async submit(): Promise<void> {
    this.submitted.set(true);
    if (this.form.invalid || this.pending()) {
      return;
    }
    this.pending.set(true);
    this.error.set(null);
    try {
      const user = await this.session.login(this.form.getRawValue());
      if (!user) {
        this.fail({ code: 'unexpected', key: 'errors.sessionNotKept', fields: [] });
        return;
      }
      const returnUrl = this.route.snapshot.queryParamMap.get('returnUrl');
      await this.router.navigateByUrl(safeReturnUrl(returnUrl));
    } catch (error: unknown) {
      this.fail(toUiError(error));
    } finally {
      this.pending.set(false);
    }
  }

  private fail(error: UiError): void {
    this.error.set(error);
    this.form.controls.password.reset();
    this.focus(this.summary);
  }

  private focus(target: () => ElementRef<HTMLElement> | undefined): void {
    afterNextRender(() => target()?.nativeElement.focus(), { injector: this.injector });
  }
}
