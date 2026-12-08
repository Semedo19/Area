import { DOCUMENT } from '@angular/common';
import { inject, Injectable } from '@angular/core';
import { TranslocoService } from '@jsverse/transloco';

export const LANGUAGES = ['fr', 'en'] as const;
export type Language = (typeof LANGUAGES)[number];

const STORAGE_KEY = 'area.lang';

@Injectable({ providedIn: 'root' })
export class LanguageService {
  private readonly transloco = inject(TranslocoService);
  private readonly document = inject(DOCUMENT);

  init(): void {
    this.use(this.saved() ?? this.fromBrowser());
  }

  current(): Language {
    return this.transloco.getActiveLang() as Language;
  }

  use(lang: Language): void {
    this.transloco.setActiveLang(lang);
    this.document.documentElement.lang = lang;
    try {
      localStorage.setItem(STORAGE_KEY, lang);
    } catch {
      return;
    }
  }

  private saved(): Language | null {
    try {
      const value = localStorage.getItem(STORAGE_KEY);
      return isLanguage(value) ? value : null;
    } catch {
      return null;
    }
  }

  private fromBrowser(): Language {
    const value = this.document.defaultView?.navigator.language.slice(0, 2) ?? null;
    return isLanguage(value) ? value : 'fr';
  }
}

function isLanguage(value: string | null): value is Language {
  return LANGUAGES.includes(value as Language);
}
