import { Component, inject, OnInit } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { RouterLink } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { Catalogue } from '../../core/catalogue';
import { SessionService } from '../../core/session';
import { Logo } from '../../shared/logo/logo';

/** The three kinds of node, in the order a workflow runs them (ADR 0007). */
const STEPS = ['trigger', 'condition', 'reactions'] as const;

@Component({
  selector: 'app-home',
  imports: [MatButtonModule, RouterLink, TranslocoPipe, Logo],
  template: `
    <section class="hero">
      <app-logo class="hero-mark" [size]="96" [animated]="true" />
      <h1>{{ 'home.title' | transloco }}</h1>
      <p class="intro">{{ 'home.intro' | transloco }}</p>
      @if (session.signedIn()) {
        <div class="actions">
          <a mat-flat-button routerLink="/workflows">{{ 'home.toWorkflows' | transloco }}</a>
          <a mat-button routerLink="/workflows/new">{{ 'workflows.create' | transloco }}</a>
        </div>
      } @else if (session.known()) {
        <div class="actions">
          <a mat-flat-button routerLink="/register">{{ 'home.start' | transloco }}</a>
          <a mat-button routerLink="/login">{{ 'nav.login' | transloco }}</a>
        </div>
      }
    </section>

    <section class="how" aria-labelledby="how-title">
      <h2 id="how-title">{{ 'home.howTitle' | transloco }}</h2>
      <ol class="steps">
        @for (step of steps; track step; let i = $index) {
          <li class="step">
            <span class="node" [class.accent]="i === 0" aria-hidden="true"></span>
            <h3>{{ 'home.steps.' + step + '.title' | transloco }}</h3>
            <p>{{ 'home.steps.' + step + '.text' | transloco }}</p>
          </li>
        }
      </ol>
    </section>

    @if (catalogue.services().length > 0) {
      <section class="services" aria-labelledby="services-title">
        <h2 id="services-title">{{ 'home.servicesTitle' | transloco }}</h2>
        <ul>
          @for (service of catalogue.services(); track service.id) {
            <li>{{ catalogue.name(service.id) }}</li>
          }
        </ul>
      </section>
    }
  `,
  styles: `
    :host {
      display: block;
      padding: 0 1.5rem 5rem;
    }
    .hero {
      max-width: 46rem;
      margin: 0 auto;
      padding: 6rem 0 4rem;
      text-align: center;
      display: flex;
      flex-direction: column;
      align-items: center;
    }
    .hero-mark {
      color: var(--area-ink);
      margin-bottom: 2rem;
    }
    h1 {
      margin: 0;
      font-size: clamp(2.5rem, 6vw, 4.5rem);
      font-weight: 700;
      line-height: 1.05;
      letter-spacing: -0.04em;
      color: var(--area-ink);
    }
    .intro {
      margin: 1.5rem 0 2.5rem;
      max-width: 36rem;
      font-size: clamp(1.125rem, 2vw, 1.375rem);
      line-height: 1.5;
      color: var(--area-muted);
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      justify-content: center;
      gap: 0.75rem;
    }
    .actions a {
      min-height: 48px;
      padding-inline: 1.5rem;
      border-radius: 999px;
      font-size: 1rem;
    }
    h2 {
      margin: 0 0 2rem;
      text-align: center;
      font-size: clamp(1.75rem, 3.5vw, 2.5rem);
      font-weight: 700;
      letter-spacing: -0.03em;
      color: var(--area-ink);
    }
    .how,
    .services {
      max-width: 64rem;
      margin: 0 auto;
      padding: 3rem 0;
    }
    .steps {
      list-style: none;
      margin: 0;
      padding: 0;
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr));
      gap: 1.25rem;
    }
    .step {
      padding: 2rem;
      border-radius: 28px;
      background: var(--area-card);
    }
    .node {
      display: block;
      width: 1.25rem;
      height: 1.25rem;
      margin-bottom: 1.5rem;
      border-radius: 50%;
      border: 3px solid var(--area-ink);
      box-sizing: border-box;
    }
    .node.accent {
      border: none;
      background: var(--area-accent);
    }
    /* The three nodes light up in turn, once, as a run goes through the workflow. Over by 4.8 s:
       an animation that lasts more than 5 s would need a way to stop it (WCAG 2.2.2). */
    .step:nth-child(1) .node {
      animation: run 3.6s ease-in-out 0.4s;
    }
    .step:nth-child(2) .node {
      animation: run 3.6s ease-in-out 0.8s;
    }
    .step:nth-child(3) .node {
      animation: run 3.6s ease-in-out 1.2s;
    }
    @keyframes run {
      0%,
      30%,
      100% {
        box-shadow: 0 0 0 0 transparent;
      }
      12% {
        box-shadow: 0 0 0 8px color-mix(in srgb, var(--area-accent) 25%, transparent);
        border-color: var(--area-accent);
      }
    }
    h3 {
      margin: 0 0 0.5rem;
      font-size: 1.25rem;
      font-weight: 600;
      letter-spacing: -0.02em;
      color: var(--area-ink);
    }
    .step p {
      margin: 0;
      line-height: 1.55;
      color: var(--area-muted);
    }
    .services ul {
      list-style: none;
      margin: 0;
      padding: 0;
      display: flex;
      flex-wrap: wrap;
      justify-content: center;
      gap: 0.75rem;
    }
    .services li {
      padding: 0.75rem 1.5rem;
      border-radius: 999px;
      background: var(--area-card);
      font-weight: 600;
      color: var(--area-ink);
    }
  `,
})
export class Home implements OnInit {
  protected readonly session = inject(SessionService);
  protected readonly catalogue = inject(Catalogue);
  protected readonly steps = STEPS;

  ngOnInit(): void {
    // The list of services comes from the catalogue; without it, the section stays hidden.
    void this.catalogue.load();
  }
}
