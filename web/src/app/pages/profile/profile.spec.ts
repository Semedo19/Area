import { Component, computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { SessionService } from '../../core/session';
import { translocoTesting } from '../../testing';
import { Profile } from './profile';

@Component({ template: '<h1>home</h1>' })
class Blank {}

describe('Profile page', () => {
  async function open(logout: () => Promise<void>) {
    const user = signal({ id: 'u1', email: 'ada@example.com', created_at: '2026-12-01T10:00:00Z' });
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([
          { path: 'profile', component: Profile },
          { path: '', component: Blank },
        ]),
        {
          provide: SessionService,
          useValue: {
            user,
            known: computed(() => true),
            signedIn: computed(() => true),
            logout,
          },
        },
      ],
    });
    const harness = await RouterTestingHarness.create('/profile');
    const root = () => harness.routeNativeElement as HTMLElement;
    const settle = async () => {
      await harness.fixture.whenStable();
      harness.detectChanges();
    };
    const logoutButton = () =>
      [...root().querySelectorAll('button')].find((b) =>
        b.textContent?.includes('Se déconnecter'),
      ) as HTMLButtonElement;
    return { root, settle, logoutButton };
  }

  it('shows the account read from the session: bubble, e-mail and creation date', async () => {
    const page = await open(() => Promise.resolve());
    expect(page.root().querySelector('.bubble')?.textContent?.trim()).toBe('A');
    expect(page.root().querySelector('.email')?.textContent).toContain('ada@example.com');
    expect(page.root().querySelector('.since')?.textContent).toContain('1 décembre 2026');
  });

  it('signs out, then goes back home', async () => {
    const logout = vi.fn(() => Promise.resolve());
    const page = await open(logout);
    page.logoutButton().click();
    await page.settle();
    expect(logout).toHaveBeenCalled();
    expect(TestBed.inject(Router).url).toBe('/');
  });

  it('says when signing out failed, and stays on the page', async () => {
    const page = await open(() => Promise.reject(new Error('network')));
    page.logoutButton().click();
    await page.settle();
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
      'La déconnexion a échoué.',
    );
    expect(TestBed.inject(Router).url).toBe('/profile');
  });
});
