import { TestBed } from '@angular/core/testing';
import { LanguageService } from '../../core/language';
import { translocoTesting } from '../../testing';
import { LanguageSwitcher } from './language-switcher';

describe('LanguageSwitcher', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({ imports: [LanguageSwitcher, translocoTesting] });
  });

  function render() {
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();
    const button = (lang: string) =>
      fixture.nativeElement.querySelector(
        `mat-button-toggle[lang="${lang}"] button`,
      ) as HTMLButtonElement;
    return { fixture, button };
  }

  it('shows the active language when it is English', () => {
    TestBed.inject(LanguageService).use('en');
    const { button } = render();
    expect(button('en').getAttribute('aria-checked')).toBe('true');
    expect(button('fr').getAttribute('aria-checked')).toBe('false');
  });

  it('switches back to French from English', () => {
    TestBed.inject(LanguageService).use('en');
    const { fixture, button } = render();
    button('fr').click();
    fixture.detectChanges();
    expect(TestBed.inject(LanguageService).current()).toBe('fr');
  });

  it('names each language starting with its visible text', () => {
    const { button } = render();
    expect(button('fr').getAttribute('aria-label')).toBe('FR, Français');
    expect(button('en').getAttribute('aria-label')).toBe('EN, English');
  });
});
