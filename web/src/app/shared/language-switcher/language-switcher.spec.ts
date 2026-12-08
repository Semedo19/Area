import { TestBed } from '@angular/core/testing';
import { LanguageService } from '../../core/language';
import { translocoTesting } from '../../testing';
import { LanguageSwitcher } from './language-switcher';

describe('LanguageSwitcher', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({ imports: [LanguageSwitcher, translocoTesting] });
  });

  function select(): HTMLSelectElement {
    const fixture = TestBed.createComponent(LanguageSwitcher);
    fixture.detectChanges();
    return fixture.nativeElement.querySelector('select') as HTMLSelectElement;
  }

  it('shows the active language when it is English', () => {
    TestBed.inject(LanguageService).use('en');
    expect(select().value).toBe('en');
  });

  it('switches back to French from English', () => {
    TestBed.inject(LanguageService).use('en');
    const element = select();
    element.value = 'fr';
    element.dispatchEvent(new Event('change'));
    expect(TestBed.inject(LanguageService).current()).toBe('fr');
  });
});
