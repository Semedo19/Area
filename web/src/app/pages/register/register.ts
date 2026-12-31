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
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { RouterLink } from '@angular/router';
import { AuthService } from '@api';
import { Logo } from '../../shared/logo/logo';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { applyServerErrors, messages, PASSWORD_LIMITS } from '../../core/form-errors';
import { codePointLength } from '../../core/validators';
import { OidcButton } from '../../shared/oidc-button/oidc-button';
import { ResendConfirmation } from '../../shared/resend-confirmation/resend-confirmation';

@Component({
  selector: 'app-register',
  imports: [
    Logo,
    ReactiveFormsModule,
    RouterLink,
    TranslocoPipe,
    MatButtonModule,
    MatCardModule,
    MatFormFieldModule,
    MatInputModule,
    ResendConfirmation,
    OidcButton,
  ],
  template: `
    <div class="page">
      <mat-card class="card" appearance="outlined">
        <mat-card-content>
          <app-logo class="card-mark" [size]="44" />
          <h1>{{ 'register.title' | transloco }}</h1>
          @if (registeredEmail(); as email) {
            <div #done class="form-success" role="status" tabindex="-1">
              {{ 'register.checkEmail' | transloco: { email } }}
            </div>
            <section aria-labelledby="resend-title">
              <h2 id="resend-title">{{ 'resend.title' | transloco }}</h2>
              <app-resend-confirmation [initialEmail]="email" />
            </section>
            <p class="card-footer">
              <a routerLink="/login">{{ 'register.toLogin' | transloco }}</a>
            </p>
          } @else {
            @if (error(); as err) {
              <div #summary class="form-error" role="alert" tabindex="-1">
                {{ err.key | transloco }}
              </div>
            }
            <form class="auth-form" [formGroup]="form" (ngSubmit)="submit()" novalidate>
              <mat-form-field appearance="outline">
                <mat-label>{{ 'auth.email' | transloco }}</mat-label>
                <input
                  matInput
                  id="email"
                  type="email"
                  autocomplete="email"
                  formControlName="email"
                />
                <mat-error id="email-error">
                  @for (m of messages(form.controls.email); track m.key) {
                    {{ m.key | transloco: m.params }}
                  }
                </mat-error>
              </mat-form-field>

              <mat-form-field appearance="outline">
                <mat-label>{{ 'auth.password' | transloco }}</mat-label>
                <input
                  matInput
                  id="password"
                  type="password"
                  autocomplete="new-password"
                  formControlName="password"
                />
                <mat-hint>{{ 'register.passwordHint' | transloco: limits }}</mat-hint>
                <mat-error id="password-error">
                  @for (m of messages(form.controls.password); track m.key) {
                    {{ m.key | transloco: m.params }}
                  }
                </mat-error>
              </mat-form-field>

              <div class="form-actions">
                <button mat-flat-button type="submit" [disabled]="pending()">
                  {{ 'register.submit' | transloco }}
                </button>
              </div>
            </form>
            <app-oidc-button />
            <p class="card-footer">
              {{ 'register.haveAccount' | transloco }}
              <a routerLink="/login">{{ 'register.toLogin' | transloco }}</a>
            </p>
          }
        </mat-card-content>
      </mat-card>
    </div>
  `,
})
export class Register {
  private readonly auth = inject(AuthService);
  private readonly injector = inject(Injector);
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');
  private readonly done = viewChild<ElementRef<HTMLElement>>('done');

  protected readonly messages = messages;
  protected readonly limits = PASSWORD_LIMITS;
  protected readonly pending = signal(false);
  protected readonly error = signal<UiError | null>(null);
  protected readonly registeredEmail = signal<string | null>(null);
  protected readonly form = new FormGroup({
    email: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    password: new FormControl('', {
      nonNullable: true,
      validators: [
        Validators.required,
        codePointLength(Number(PASSWORD_LIMITS.min), Number(PASSWORD_LIMITS.max)),
      ],
    }),
  });

  protected async submit(): Promise<void> {
    this.form.markAllAsTouched();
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
      const uiError = toUiError(error);
      this.error.set(uiError);
      applyServerErrors(this.form, uiError);
      this.focus(this.summary);
    } finally {
      this.pending.set(false);
    }
  }

  private focus(target: () => ElementRef<HTMLElement> | undefined): void {
    afterNextRender(() => target()?.nativeElement.focus(), { injector: this.injector });
  }
}
