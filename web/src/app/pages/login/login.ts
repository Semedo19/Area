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
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { Logo } from '../../shared/logo/logo';
import { TranslocoPipe } from '@jsverse/transloco';
import { toUiError, UiError } from '../../core/api-errors';
import { messages } from '../../core/form-errors';
import { safeReturnUrl } from '../../core/return-url';
import { SessionService } from '../../core/session';
import { OidcButton } from '../../shared/oidc-button/oidc-button';
import { ResendConfirmation } from '../../shared/resend-confirmation/resend-confirmation';

@Component({
  selector: 'app-login',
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
          <h1>{{ 'login.title' | transloco }}</h1>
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
                autocomplete="current-password"
                formControlName="password"
              />
              <mat-error id="password-error">
                @for (m of messages(form.controls.password); track m.key) {
                  {{ m.key | transloco: m.params }}
                }
              </mat-error>
            </mat-form-field>

            <div class="form-actions">
              <button mat-flat-button type="submit" [disabled]="pending()">
                {{ 'login.submit' | transloco }}
              </button>
            </div>
          </form>
          <app-oidc-button />

          @if (error()?.code === 'account_not_confirmed') {
            <section aria-labelledby="resend-title">
              <h2 id="resend-title">{{ 'resend.title' | transloco }}</h2>
              <app-resend-confirmation [initialEmail]="form.controls.email.value" />
            </section>
          }

          <p class="card-footer">
            {{ 'login.noAccount' | transloco }}
            <a routerLink="/register">{{ 'login.toRegister' | transloco }}</a>
          </p>
        </mat-card-content>
      </mat-card>
    </div>
  `,
})
export class Login {
  private readonly session = inject(SessionService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly injector = inject(Injector);
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');

  protected readonly messages = messages;
  protected readonly pending = signal(false);
  protected readonly error = signal<UiError | null>(null);
  protected readonly form = new FormGroup({
    email: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    password: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
  });

  protected async submit(): Promise<void> {
    this.form.markAllAsTouched();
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
      // No address, or one that is refused: the same page either way.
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
    afterNextRender(() => this.summary()?.nativeElement.focus(), { injector: this.injector });
  }
}
