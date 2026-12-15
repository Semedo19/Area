import { computed, Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { App } from './app';
import { LanguageService } from './core/language';
import { SessionService } from './core/session';
import { translocoTesting } from './testing';

@Component({ template: '' })
class Blank {}

describe('App', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [App, translocoTesting],
      providers: [provideRouter([{ path: 'other', component: Blank }])],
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

  it('reports a failed logout, then hides the alert on the next page', async () => {
    const user = signal({ id: 'u1', email: 'ada@example.com', created_at: '2026-12-01T10:00:00Z' });
    TestBed.overrideProvider(SessionService, {
      useValue: {
        user,
        known: computed(() => true),
        signedIn: computed(() => true),
        refresh: () => Promise.resolve(user()),
        logout: () => Promise.reject(new Error('network')),
      },
    });
    const fixture = TestBed.createComponent(App);
    const root = fixture.nativeElement as HTMLElement;
    await fixture.whenStable();
    // The profile bubble shows the first letter of the e-mail and opens the account menu.
    const bubble = root.querySelector('button.avatar') as HTMLButtonElement;
    expect(bubble.textContent?.trim()).toBe('A');
    expect(bubble.getAttribute('aria-label')).toBe('Mon compte (ada@example.com)');
    bubble.click();
    await fixture.whenStable();
    // The menu opens in an overlay, outside the component.
    const logout = [...document.querySelectorAll('.account-menu button')].find((b) =>
      b.textContent?.includes('Se déconnecter'),
    ) as HTMLButtonElement;
    logout.click();
    await fixture.whenStable();
    expect(root.querySelector('[role="alert"]')?.textContent).toContain('La déconnexion a échoué.');
    await TestBed.inject(Router).navigateByUrl('/other');
    await fixture.whenStable();
    expect(root.querySelector('[role="alert"]')).toBeNull();
  });
});
