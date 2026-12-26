import { Location } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { noContent, openPage, unauthorized } from '../../testing-pages';

describe('Confirm page', () => {
  /** Opens the link and submits the password: the page is left waiting for the API. */
  async function confirmWith(password: string) {
    const page = await openPage('/confirm#token=abc123');
    page.type('#password', password);
    await page.submit();
    return page;
  }

  it('confirms the account with the token of the link and the password', async () => {
    const page = await confirmWith('secret-pass');
    const req = page.backend.expectOne('/api/auth/confirm');
    expect(req.request.body).toEqual({ token: 'abc123', password: 'secret-pass' });
    req.flush(null, noContent);
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().textContent).toContain('Votre compte est confirmé.');
    });
    expect(page.root().querySelector('#password')).toBeNull();
    await vi.waitFor(() => expect(document.activeElement?.getAttribute('role')).toBe('status'));
  });

  it('removes the token from the address and waits for the password', async () => {
    const page = await openPage('/confirm#token=abc123');
    await page.settle();
    expect(TestBed.inject(Location).path(true)).toBe('/confirm');
    expect(page.root().querySelector('#password')).not.toBeNull();
    page.backend.expectNone('/api/auth/confirm');
  });

  it('describes the password field with the instructions of the page', async () => {
    const page = await openPage('/confirm#token=abc123');
    await page.settle();
    expect(page.root().querySelector('#confirm-intro')).not.toBeNull();
    expect(page.root().querySelector('#password')?.getAttribute('aria-describedby')).toContain(
      'confirm-intro',
    );
  });

  it('asks for the password without calling the API when it is empty', async () => {
    const page = await confirmWith('');
    await page.settle();
    expect(page.root().querySelector('#password-error')?.textContent).toContain(
      'Ce champ est obligatoire.',
    );
    const description = page.root().querySelector('#password')?.getAttribute('aria-describedby');
    expect(description).toContain('confirm-intro');
    expect(description).toContain('password-error');
    page.backend.expectNone('/api/auth/confirm');
  });

  it('keeps the link after a wrong password, without leaving the page', async () => {
    const page = await confirmWith('wrong-pass');
    page.backend
      .expectOne('/api/auth/confirm')
      .flush({ code: 'invalid_credentials', message: 'x' }, unauthorized);
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().querySelector('[role="alert"]')?.textContent ?? '').toContain(
        'Mot de passe incorrect.',
      );
    });
    await vi.waitFor(() => expect(document.activeElement?.getAttribute('role')).toBe('alert'));
    expect(TestBed.inject(Router).url).toContain('/confirm');
    expect((page.root().querySelector('#password') as HTMLInputElement).value).toBe('');
    expect(page.root().querySelector('a[href="/register"]')).not.toBeNull();

    page.type('#password', 'secret-pass');
    await page.submit();
    const retry = page.backend.expectOne('/api/auth/confirm');
    expect(retry.request.body).toEqual({ token: 'abc123', password: 'secret-pass' });
  });

  it('keeps the password to try again after a server error', async () => {
    const page = await confirmWith('secret-pass');
    page.backend
      .expectOne('/api/auth/confirm')
      .flush(null, { status: 500, statusText: 'Server Error' });
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().querySelector('[role="alert"]')).not.toBeNull();
    });
    expect((page.root().querySelector('#password') as HTMLInputElement).value).toBe('secret-pass');
    expect(page.root().querySelector('#resend-email')).toBeNull();

    await page.submit();
    const retry = page.backend.expectOne('/api/auth/confirm');
    expect(retry.request.body).toEqual({ token: 'abc123', password: 'secret-pass' });
  });

  it('explains an expired link and offers a new one', async () => {
    const page = await confirmWith('secret-pass');
    page.backend
      .expectOne('/api/auth/confirm')
      .flush(
        { code: 'invalid_confirmation_token', message: 'x' },
        { status: 400, statusText: 'Bad Request' },
      );
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().textContent).toContain('inconnu, expiré ou déjà utilisé');
    });
    expect(page.root().querySelector('#password')).toBeNull();
    expect(page.root().querySelector('#resend-email')).not.toBeNull();
  });

  it('describes in text an empty address in the resend form', async () => {
    const page = await openPage('/confirm');
    await page.settle();
    await page.submit('form.resend');
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().querySelector('#resend-email-error')?.textContent ?? '').toContain(
        'Ce champ est obligatoire.',
      );
    });
    expect(page.root().querySelector('#resend-email')?.getAttribute('aria-describedby')).toContain(
      'resend-email-error',
    );
  });

  it('sends a new link from the resend form', async () => {
    const page = await openPage('/confirm');
    await page.settle();
    page.type('#resend-email', 'ada@example.com');
    await page.submit('form.resend');
    const req = page.backend.expectOne('/api/auth/confirm/resend');
    expect(req.request.body).toEqual({ email: 'ada@example.com' });
    req.flush(null, noContent);
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().textContent).toContain('un nouveau lien vient');
    });
  });

  it('says the link is incomplete without a token', async () => {
    const page = await openPage('/confirm');
    await page.settle();
    expect(page.root().textContent).toContain('Ce lien de confirmation est incomplet.');
    page.backend.expectNone('/api/auth/confirm');
  });
});
