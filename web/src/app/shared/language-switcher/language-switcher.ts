import { Component, inject } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';
import { Language, LANGUAGES, LanguageService } from '../../core/language';

@Component({
  selector: 'app-language-switcher',
  imports: [TranslocoPipe],
  template: `
    <label for="language">{{ 'language.label' | transloco }}</label>
    <select id="language" (change)="select($event)">
      @for (lang of languages; track lang) {
        <option [value]="lang" [selected]="lang === language.current()" [attr.lang]="lang">
          {{ 'language.' + lang | transloco }}
        </option>
      }
    </select>
  `,
})
export class LanguageSwitcher {
  protected readonly language = inject(LanguageService);
  protected readonly languages = LANGUAGES;

  protected select(event: Event): void {
    this.language.use((event.target as HTMLSelectElement).value as Language);
  }
}
