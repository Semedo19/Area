import { Component, inject } from '@angular/core';
import { MatButtonToggleChange, MatButtonToggleModule } from '@angular/material/button-toggle';
import { TranslocoPipe } from '@jsverse/transloco';
import { Language, LANGUAGES, LanguageService } from '../../core/language';

@Component({
  selector: 'app-language-switcher',
  imports: [MatButtonToggleModule, TranslocoPipe],
  template: `
    <mat-button-toggle-group
      hideSingleSelectionIndicator
      [attr.aria-label]="'language.label' | transloco"
      [value]="language.current()"
      (change)="select($event)"
    >
      @for (lang of languages; track lang) {
        <mat-button-toggle
          [value]="lang"
          [attr.lang]="lang"
          [aria-label]="lang.toUpperCase() + ', ' + ('language.' + lang | transloco)"
        >
          {{ lang.toUpperCase() }}
        </mat-button-toggle>
      }
    </mat-button-toggle-group>
  `,
  styles: `
    mat-button-toggle-group {
      --mat-button-toggle-height: 30px;
      --mat-button-toggle-shape: 999px;
      --mat-button-toggle-label-text-size: 0.75rem;
      --mat-button-toggle-label-text-weight: 600;
      border-color: var(--area-hairline);
    }
  `,
})
export class LanguageSwitcher {
  protected readonly language = inject(LanguageService);
  protected readonly languages = LANGUAGES;

  protected select(event: MatButtonToggleChange): void {
    this.language.use(event.value as Language);
  }
}
