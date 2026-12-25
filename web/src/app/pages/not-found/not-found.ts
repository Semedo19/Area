import { Component } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { Logo } from '../../shared/logo/logo';

@Component({
  selector: 'app-not-found',
  imports: [MatButtonModule, RouterLink, TranslocoPipe, Logo],
  template: `
    <section class="lost">
      <app-logo [size]="64" />
      <p class="code" aria-hidden="true">404</p>
      <h1>{{ 'notFound.title' | transloco }}</h1>
      <a mat-flat-button routerLink="/">{{ 'notFound.back' | transloco }}</a>
    </section>
  `,
  styles: `
    .lost {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 1rem;
      padding: 6rem 1.5rem;
      text-align: center;
      color: var(--area-ink);
    }
    .code {
      margin: 0;
      font-size: clamp(4rem, 12vw, 7rem);
      font-weight: 700;
      letter-spacing: -0.06em;
      line-height: 1;
      color: var(--area-accent);
    }
  `,
})
export class NotFound {}
