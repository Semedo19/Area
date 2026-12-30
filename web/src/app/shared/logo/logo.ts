import { Component, input } from '@angular/core';

/**
 * The AREA mark, "Relais" (ADR 0025): an A drawn as a small workflow. The indigo node at the
 * top is the trigger, the two nodes below are the reactions. Strokes follow the text color.
 */
@Component({
  selector: 'app-logo',
  template: `
    <svg
      [class.animated]="animated()"
      viewBox="0 0 64 64"
      [attr.width]="size()"
      [attr.height]="size()"
      [attr.role]="label() ? 'img' : null"
      [attr.aria-label]="label() || null"
      [attr.aria-hidden]="label() ? null : 'true'"
      focusable="false"
    >
      <path
        class="stroke"
        pathLength="1"
        d="M28.6 18.2 L17.4 41.8 M35.4 18.2 L46.6 41.8 M24 46 H40"
        stroke="currentColor"
        stroke-width="4"
        stroke-linecap="round"
        fill="none"
      />
      <circle class="pulse" cx="32" cy="12" r="6" fill="var(--area-accent)" />
      <circle class="trigger" cx="32" cy="12" r="6" fill="var(--area-accent)" />
      <circle cx="15" cy="47" r="5.5" stroke="currentColor" stroke-width="4" fill="none" />
      <circle cx="49" cy="47" r="5.5" stroke="currentColor" stroke-width="4" fill="none" />
    </svg>
  `,
  styles: `
    :host {
      display: inline-flex;
      line-height: 0;
    }
    svg {
      overflow: visible;
    }
    .pulse {
      opacity: 0;
    }
    /* Draws the A, then the trigger node sends one ring outwards, as a workflow starting. Over by
       3.3 s: an animation that lasts more than 5 s would need a way to stop it (WCAG 2.2.2). */
    .animated .stroke {
      stroke-dasharray: 1;
      animation: draw 900ms cubic-bezier(0.2, 0.8, 0.2, 1) both;
    }
    .animated .pulse {
      transform-origin: 32px 12px;
      animation: pulse 2.4s cubic-bezier(0.2, 0.8, 0.2, 1) 900ms;
    }
    @keyframes draw {
      from {
        stroke-dashoffset: 1;
      }
      to {
        stroke-dashoffset: 0;
      }
    }
    @keyframes pulse {
      0% {
        opacity: 0.5;
        transform: scale(1);
      }
      70%,
      100% {
        opacity: 0;
        transform: scale(2.6);
      }
    }
  `,
})
export class Logo {
  readonly size = input(32);
  /** Name read by screen readers; empty when the mark sits next to the written name. */
  readonly label = input('');
  /** Draws itself and pulses: for the home page only, never in the header. */
  readonly animated = input(false);
}
