import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { App } from './app';
import { LanguageService } from './core/language';
import { translocoTesting } from './testing';

describe('App', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [App, translocoTesting],
      providers: [provideRouter([])],
    }).compileComponents();
  });

  it('shows the navigation in French by default', () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    const nav = fixture.nativeElement.querySelector('nav') as HTMLElement;
    expect(nav.getAttribute('aria-label')).toBe('Navigation principale');
    expect(nav.textContent).toContain('Accueil');
  });

  it('switches language without reloading the page', async () => {
    const fixture = TestBed.createComponent(App);
    fixture.detectChanges();
    TestBed.inject(LanguageService).use('en');
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    expect(root.querySelector('nav')?.textContent).toContain('Home');
    expect(document.documentElement.lang).toBe('en');
  });
});
