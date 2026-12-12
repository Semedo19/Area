import { Component, inject } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { SessionService } from '../../core/session';

@Component({
  selector: 'app-home',
  imports: [MatButtonModule, RouterLink, TranslocoPipe],
  template: `
    <section class="hero">
      <h1>{{ 'home.title' | transloco }}</h1>
      <p class="intro">{{ 'home.intro' | transloco }}</p>
      @if (session.signedIn()) {
        <div class="actions">
          <a mat-flat-button routerLink="/workflows">{{ 'home.toWorkflows' | transloco }}</a>
        </div>
      } @else if (session.known()) {
        <div class="actions">
          <a mat-flat-button routerLink="/register">{{ 'nav.register' | transloco }}</a>
          <a mat-stroked-button routerLink="/login">{{ 'nav.login' | transloco }}</a>
        </div>
      }
    </section>
  `,
  styles: `
    .hero {
      max-width: 48rem;
      margin: 0 auto;
      padding: 4rem 1.5rem;
      text-align: center;
    }
    h1 {
      font: var(--mat-sys-display-small);
      color: var(--mat-sys-on-surface);
    }
    .intro {
      font: var(--mat-sys-title-medium);
      color: var(--mat-sys-on-surface-variant);
      margin: 0 0 2rem;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      justify-content: center;
      gap: 0.75rem;
    }
  `,
})
export class Home {
  protected readonly session = inject(SessionService);
}
