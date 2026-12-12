import { Location } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { noContent, openPage } from '../../testing-pages';

describe('Confirm page', () => {
  it('confirms the account with the token of the link, then removes it from the address', async () => {
    const page = await openPage('/confirm#token=abc123');
    const req = await vi.waitFor(() => page.backend.expectOne('/api/auth/confirm'));
    expect(req.request.body).toEqual({ token: 'abc123' });
    expect(TestBed.inject(Location).path(true)).toBe('/confirm');
    req.flush(null, noContent);
    await page.settle();
    expect(page.root().textContent).toContain('Votre compte est confirmé.');
  });

  it('explains an expired link and offers a new one', async () => {
    const page = await openPage('/confirm#token=old');
    const req = await vi.waitFor(() => page.backend.expectOne('/api/auth/confirm'));
    req.flush(
      { code: 'invalid_confirmation_token', message: 'x' },
      { status: 400, statusText: 'Bad Request' },
    );
    await page.settle();
    expect(page.root().textContent).toContain('inconnu, expiré ou déjà utilisé');
    expect(page.root().querySelector('#resend-email')).not.toBeNull();
  });

  it('says the link is incomplete without a token', async () => {
    const page = await openPage('/confirm');
    await page.settle();
    expect(page.root().textContent).toContain('Ce lien de confirmation est incomplet.');
    page.backend.expectNone('/api/auth/confirm');
  });
});
