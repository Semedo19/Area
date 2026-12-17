import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { forbidden, noContent, openPage, unauthorized, user } from '../../testing-pages';

describe('Login page', () => {
  async function signIn(url: string) {
    const page = await openPage(url);
    page.type('#email', user.email);
    page.type('#password', 'secret-pass');
    await page.submit();
    return page;
  }

  it('returns to the page asked for after a successful login', async () => {
    const page = await signIn('/login?returnUrl=%2Fworkflows');
    page.backend.expectOne('/api/auth/session').flush(null, noContent);
    const me = await vi.waitFor(() => page.backend.expectOne('/api/me'));
    me.flush(user);
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/workflows'));
  });

  it('opens the workflows after a login without return address', async () => {
    const page = await signIn('/login');
    page.backend.expectOne('/api/auth/session').flush(null, noContent);
    const me = await vi.waitFor(() => page.backend.expectOne('/api/me'));
    me.flush(user);
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/workflows'));
  });

  it('ignores a return address outside the application', async () => {
    const page = await signIn('/login?returnUrl=https%3A%2F%2Fevil.example');
    page.backend.expectOne('/api/auth/session').flush(null, noContent);
    const me = await vi.waitFor(() => page.backend.expectOne('/api/me'));
    me.flush(user);
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/workflows'));
  });

  it('says the credentials are wrong and clears the password', async () => {
    const page = await signIn('/login');
    page.backend
      .expectOne('/api/auth/session')
      .flush({ code: 'invalid_credentials', message: 'x' }, unauthorized);
    await page.settle();
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
      'Adresse e-mail ou mot de passe incorrect.',
    );
    expect((page.root().querySelector('#password') as HTMLInputElement).value).toBe('');
    expect(page.root().querySelector('#password-error')).toBeNull();
    await vi.waitFor(() => expect(document.activeElement?.getAttribute('role')).toBe('alert'));
    expect(TestBed.inject(Router).url).toBe('/login');
  });

  it('treats a session the browser did not keep as a failed login', async () => {
    const page = await signIn('/login?returnUrl=%2Fworkflows');
    page.backend.expectOne('/api/auth/session').flush(null, noContent);
    const me = await vi.waitFor(() => page.backend.expectOne('/api/me'));
    me.flush({ code: 'unauthenticated', message: 'x' }, unauthorized);
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().querySelector('[role="alert"]')?.textContent ?? '').toContain(
        "Votre navigateur n'a pas gardé la session.",
      );
    });
    expect(TestBed.inject(Router).url).toBe('/login?returnUrl=%2Fworkflows');
  });

  it('offers a new confirmation link to an unconfirmed account', async () => {
    const page = await signIn('/login');
    page.backend
      .expectOne('/api/auth/session')
      .flush({ code: 'account_not_confirmed', message: 'x' }, forbidden);
    await page.settle();
    const resend = page.root().querySelector('#resend-email') as HTMLInputElement;
    expect(resend).not.toBeNull();
    expect(resend.value).toBe(user.email);
  });

  it('asks for the empty fields without calling the API', async () => {
    const page = await openPage('/login');
    await page.submit();
    await page.settle();
    expect(page.root().querySelectorAll('mat-error').length).toBe(2);
    const email = page.root().querySelector('#email') as HTMLInputElement;
    expect(email.getAttribute('aria-describedby')).toContain('email-error');
    expect(email.getAttribute('aria-required')).toBe('true');
    page.backend.expectNone('/api/auth/session');
  });
});
