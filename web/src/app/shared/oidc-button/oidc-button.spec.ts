import { openPage } from '../../testing-pages';
import { OIDC_RETURN_URL_KEY, OPEN_URL } from './oidc-button';

describe('Button to continue with Google', () => {
  afterEach(() => sessionStorage.clear());

  async function open(url: string) {
    const opened: string[] = [];
    const page = await openPage(url, [
      { provide: OPEN_URL, useValue: (u: string) => opened.push(u) },
    ]);
    await page.settle();
    const click = async () => {
      (page.root().querySelector('#oidc') as HTMLButtonElement).click();
      await page.settle();
    };
    return { ...page, opened, click };
  }

  it('opens the screen of the provider, and keeps where to come back to', async () => {
    const page = await open('/login?returnUrl=%2Fservices');
    await page.click();
    const req = page.backend.expectOne('/api/auth/oidc/authorize');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ client: 'web' });
    req.flush({ authorization_url: 'https://accounts.google.com/o/oauth2/v2/auth?state=s1' });
    await vi.waitFor(() =>
      expect(page.opened).toEqual(['https://accounts.google.com/o/oauth2/v2/auth?state=s1']),
    );
    expect(sessionStorage.getItem(OIDC_RETURN_URL_KEY)).toBe('/services');
  });

  it('is also offered on the sign up page', async () => {
    const page = await open('/register');
    expect(page.root().querySelector('#oidc')?.textContent).toContain('Continuer avec Google');
  });

  it('says when the server offers no connection with Google', async () => {
    const page = await open('/login');
    await page.click();
    page.backend
      .expectOne('/api/auth/oidc/authorize')
      .flush({ code: 'not_found', message: 'x' }, { status: 404, statusText: 'Not Found' });
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().querySelector('#oidc-error')?.textContent).toContain(
        "La connexion avec Google n'est pas proposée par ce serveur.",
      );
    });
    expect(page.opened).toEqual([]);
    expect(page.root().querySelector('#oidc')?.getAttribute('aria-describedby')).toBe('oidc-error');
  });

  it('never opens an address that is not a web page', async () => {
    const page = await open('/login');
    await page.click();
    page.backend
      .expectOne('/api/auth/oidc/authorize')
      .flush({ authorization_url: 'javascript:alert(1)' });
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.root().querySelector('#oidc-error')?.textContent).toContain(
        'Une erreur inattendue est survenue.',
      );
    });
    expect(page.opened).toEqual([]);
  });
});
