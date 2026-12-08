import { TestBed } from '@angular/core/testing';
import { TranslocoService } from '@jsverse/transloco';
import { translocoTesting } from '../testing';
import { LanguageService } from './language';

describe('LanguageService', () => {
  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({ imports: [translocoTesting] });
  });

  it('remembers the chosen language', () => {
    TestBed.inject(LanguageService).use('en');
    expect(localStorage.getItem('area.lang')).toBe('en');
    expect(TestBed.inject(TranslocoService).getActiveLang()).toBe('en');
  });

  it('ignores an unknown saved value and falls back to the browser language', () => {
    localStorage.setItem('area.lang', 'de');
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('en-US');
    const service = TestBed.inject(LanguageService);
    service.init();
    expect(service.current()).toBe('en');
  });

  it('uses French when the browser language is not supported', () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('de-DE');
    const service = TestBed.inject(LanguageService);
    service.init();
    expect(service.current()).toBe('fr');
  });

  it('uses English when the browser is in English', () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('en-US');
    const service = TestBed.inject(LanguageService);
    service.init();
    expect(service.current()).toBe('en');
  });
});
