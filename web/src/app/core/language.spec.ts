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

  it('ignores an unknown saved value', () => {
    localStorage.setItem('area.lang', 'de');
    const service = TestBed.inject(LanguageService);
    service.init();
    expect(['fr', 'en']).toContain(service.current());
  });
});
