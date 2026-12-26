import { Location } from '@angular/common';
import {
  afterNextRender,
  Component,
  ElementRef,
  inject,
  Injector,
  OnInit,
  signal,
  viewChild,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AuthService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import { toUiError, UiError } from '../../core/api-errors';
import { messages } from '../../core/form-errors';
import { ResendConfirmation } from '../../shared/resend-confirmation/resend-confirmation';

/** `unusable`: the link is incomplete, or the API refused it. Only a new one can help. */
type State = 'password' | 'confirmed' | 'unusable';

@Component({
  selector: 'app-confirm',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    TranslocoPipe,
    MatButtonModule,
    MatCardModule,
    MatFormFieldModule,
    MatInputModule,
    ResendConfirmation,
  ],
  template: `
    <div class="page">
      <mat-card class="card" appearance="outlined">
        <mat-card-content>
          <h1>{{ 'confirm.title' | transloco }}</h1>
          @if (errorKey(); as key) {
            <div #summary class="form-error" role="alert" tabindex="-1">{{ key | transloco }}</div>
          }
          @switch (state()) {
            @case ('password') {
              <p id="confirm-intro">{{ 'confirm.intro' | transloco }}</p>
              <form class="auth-form" [formGroup]="form" (ngSubmit)="submit()" novalidate>
                <mat-form-field appearance="outline">
                  <mat-label>{{ 'auth.password' | transloco }}</mat-label>
                  <input
                    matInput
                    id="password"
                    type="password"
                    autocomplete="current-password"
                    formControlName="password"
                    aria-describedby="confirm-intro"
                  />
                  <mat-error id="password-error">
                    @for (m of messages(form.controls.password); track m.key) {
                      {{ m.key | transloco: m.params }}
                    }
                  </mat-error>
                </mat-form-field>
                <div class="form-actions">
                  <button mat-flat-button type="submit" [disabled]="pending()">
                    {{ 'confirm.submit' | transloco }}
                  </button>
                </div>
              </form>
              <p class="card-footer">
                {{ 'confirm.unknownPassword' | transloco }}
                <a routerLink="/register">{{ 'confirm.registerAgain' | transloco }}</a>
              </p>
            }
            @case ('confirmed') {
              <div #done class="form-success" role="status" tabindex="-1">
                {{ 'confirm.confirmed' | transloco }}
              </div>
              <div class="form-actions">
                <a mat-flat-button routerLink="/login">{{ 'confirm.toLogin' | transloco }}</a>
              </div>
            }
            @case ('unusable') {
              <section aria-labelledby="resend-title">
                <h2 id="resend-title">{{ 'resend.title' | transloco }}</h2>
                <app-resend-confirmation />
              </section>
            }
          }
        </mat-card-content>
      </mat-card>
    </div>
  `,
})
export class Confirm implements OnInit {
  private readonly auth = inject(AuthService);
  private readonly route = inject(ActivatedRoute);
  private readonly location = inject(Location);
  private readonly injector = inject(Injector);
  private readonly summary = viewChild<ElementRef<HTMLElement>>('summary');
  private readonly done = viewChild<ElementRef<HTMLElement>>('done');
  /** Token of the link, kept here only: ngOnInit removes it from the address. */
  private token = '';

  protected readonly messages = messages;
  protected readonly state = signal<State>('password');
  protected readonly pending = signal(false);
  protected readonly errorKey = signal<string | null>(null);
  protected readonly form = new FormGroup({
    password: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
  });

  ngOnInit(): void {
    this.token = new URLSearchParams(this.route.snapshot.fragment ?? '').get('token') ?? '';
    this.location.replaceState('/confirm');
    if (!this.token) {
      this.state.set('unusable');
      this.errorKey.set('confirm.missing');
    }
  }

  protected async submit(): Promise<void> {
    this.form.markAllAsTouched();
    if (this.form.invalid || this.pending()) {
      return;
    }
    this.pending.set(true);
    this.errorKey.set(null);
    try {
      await firstValueFrom(
        this.auth.confirmAccount({ token: this.token, ...this.form.getRawValue() }),
      );
      this.state.set('confirmed');
      this.focus(this.done);
    } catch (error: unknown) {
      this.fail(toUiError(error));
    } finally {
      this.pending.set(false);
    }
  }

  private fail(error: UiError): void {
    const wrongPassword = error.code === 'invalid_credentials';
    const unusableLink = error.code === 'invalid_confirmation_token';
    // The page has no address field: the text of the login page would not fit.
    this.errorKey.set(wrongPassword ? 'confirm.wrongPassword' : error.key);
    if (unusableLink) {
      this.state.set('unusable');
    }
    // Any other failure says nothing about the password: it stays, ready to be sent again.
    if (wrongPassword || unusableLink) {
      this.form.reset();
    }
    this.focus(this.summary);
  }

  private focus(target: () => ElementRef<HTMLElement> | undefined): void {
    afterNextRender(() => target()?.nativeElement.focus(), { injector: this.injector });
  }
}
