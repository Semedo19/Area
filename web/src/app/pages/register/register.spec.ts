import { created, openPage, user } from '../../testing-pages';

describe('Register page', () => {
  async function fill(password = 'secret-pass') {
    const page = await openPage('/register');
    page.type('#email', user.email);
    page.type('#password', password);
    await page.submit();
    return page;
  }

  it('asks to open the confirmation link once the account is created', async () => {
    const page = await fill();
    const req = page.backend.expectOne('/api/auth/register');
    expect(req.request.body).toEqual({ email: user.email, password: 'secret-pass' });
    req.flush(null, created);
    await page.settle();
    expect(page.root().textContent).toContain(`le lien envoyé à ${user.email}`);
    expect((page.root().querySelector('#resend-email') as HTMLInputElement).value).toBe(user.email);
  });

  it('shows an email already in use on the email field', async () => {
    const page = await fill();
    page.backend
      .expectOne('/api/auth/register')
      .flush(
        { code: 'email_already_registered', message: 'x' },
        { status: 409, statusText: 'Conflict' },
      );
    await page.settle();
    expect(page.root().querySelector('#email-error')?.textContent).toContain(
      'Un compte utilise déjà cette adresse e-mail.',
    );
  });

  it('shows the validation errors of the server next to their field', async () => {
    const page = await fill();
    page.backend
      .expectOne('/api/auth/register')
      .flush(
        { errors: [{ code: 'invalid_email', path: 'email' }] },
        { status: 422, statusText: 'Unprocessable Entity' },
      );
    await page.settle();
    expect(page.root().querySelector('#email-error')?.textContent).toContain(
      'Adresse e-mail invalide.',
    );
    expect(page.root().querySelector('#email')?.getAttribute('aria-invalid')).toBe('true');
  });

  it('refuses 5 emoji as too short: the length counts characters, not UTF-16 units', async () => {
    const page = await fill('😀'.repeat(5));
    page.backend.expectNone('/api/auth/register');
  });

  it('accepts 100 emoji: the server counts 100 characters, not 200 UTF-16 units', async () => {
    const page = await fill('😀'.repeat(100));
    page.backend.expectOne('/api/auth/register').flush(null, created);
  });

  it('refuses a password that is too short before calling the API', async () => {
    const page = await fill('short');
    page.harness.detectChanges();
    expect(page.root().querySelector('#password')?.getAttribute('aria-describedby')).toBe(
      'password-hint password-error',
    );
    expect(page.root().querySelector('#password-error')?.textContent).toContain(
      'au moins 8 caractères',
    );
    page.backend.expectNone('/api/auth/register');
  });
});
