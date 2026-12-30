import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Location } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { authInterceptor } from '../../core/auth.interceptor';
import { SessionService } from '../../core/session';
import { OIDC_RETURN_URL_KEY } from '../../shared/oidc-button/oidc-button';
import { translocoTesting } from '../../testing';
import { noContent, Target, user } from '../../testing-pages';
import { OidcCallback } from './oidc-callback';
import { oidcResultResolver } from './oidc-result';

describe('End of a connection with Google', () => {
  afterEach(() => {
    window.history.replaceState(null, '', '/');
    sessionStorage.clear();
  });

  async function open(fragment: string) {
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([
          {
            path: 'login/callback',
            component: OidcCallback,
            resolve: { result: oidcResultResolver },
          },
          { path: 'login', component: Target },
          { path: 'services', component: Target },
          { path: 'workflows', component: Target },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    const backend = TestBed.inject(HttpTestingController);
    // As in the browser: the fragment arrives encoded, as the API's callback wrote it.
    window.history.replaceState(null, '', `/login/callback#${fragment}`);
    const harness = await RouterTestingHarness.create(`/login/callback#${fragment}`);
    const root = () => harness.routeNativeElement as HTMLElement;
    const settle = async () => {
      for (let i = 0; i < 5; i++) {
        await harness.fixture.whenStable();
        await new Promise((resolve) => setTimeout(resolve));
        harness.detectChanges();
      }
    };
    return { backend, root, settle };
  }

  function refuse(page: { backend: HttpTestingController }, status: number, code: string) {
    page.backend
      .expectOne('/api/auth/oidc/session')
      .flush({ code, message: 'x' }, { status, statusText: 'Error' });
  }

  it('erases the result from the address, opens the session, then goes back where it started', async () => {
    sessionStorage.setItem(OIDC_RETURN_URL_KEY, '/services');
    const page = await open('state=s1&code=a%2Bb');
    expect(TestBed.inject(Location).path(true)).toBe('/login/callback');
    const req = page.backend.expectOne('/api/auth/oidc/session');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ state: 's1', code: 'a+b' });
    req.flush(null, noContent);
    await vi.waitFor(() => page.backend.expectOne('/api/me').flush(user));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/services'));
    expect(TestBed.inject(SessionService).signedIn()).toBe(true);
    expect(sessionStorage.getItem(OIDC_RETURN_URL_KEY)).toBeNull();
  });

  it('opens the workflows when the kept address leaves the application', async () => {
    sessionStorage.setItem(OIDC_RETURN_URL_KEY, 'https://evil.example');
    const page = await open('state=s1&code=c1');
    page.backend.expectOne('/api/auth/oidc/session').flush(null, noContent);
    await vi.waitFor(() => page.backend.expectOne('/api/me').flush(user));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/workflows'));
  });

  it('sends to the password when the address already has an account', async () => {
    const page = await open('state=s1&code=c1');
    refuse(page, 409, 'email_already_registered');
    await page.settle();
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
      'Un compte existe déjà avec cette adresse e-mail. Connectez-vous avec votre mot de passe.',
    );
    expect(page.root().querySelector('a[href="/login"]')).not.toBeNull();
    expect(document.activeElement?.getAttribute('role')).toBe('alert');
  });

  it('explains an expired connection, or one started in another tab', async () => {
    const page = await open('state=s1&code=c1');
    refuse(page, 400, 'invalid_oauth_state');
    await page.settle();
    expect(page.root().textContent).toContain('Cette connexion a expiré');
  });

  it('says when the user cancelled at Google, without calling the API', async () => {
    const page = await open('error=access_denied');
    await page.settle();
    page.backend.expectNone('/api/auth/oidc/session');
    expect(page.root().textContent).toContain('Vous avez annulé la connexion avec Google.');
  });

  it('shows an unknown provider error as a server error, never as given', async () => {
    const page = await open('error=%3Cb%3Ehello%3C%2Fb%3E');
    await page.settle();
    expect(page.root().textContent).toContain('Google a rencontré une erreur.');
    expect(page.root().textContent).not.toContain('hello');
  });

  it('sends back to the login with the address where the connection started', async () => {
    sessionStorage.setItem(OIDC_RETURN_URL_KEY, '/services');
    const page = await open('error=access_denied');
    await page.settle();
    const back = page.root().querySelector('a[href^="/login"]');
    expect(back?.getAttribute('href')).toBe('/login?returnUrl=%2Fservices');
  });

  it('sends back to the login alone when the kept address leaves the application', async () => {
    sessionStorage.setItem(OIDC_RETURN_URL_KEY, 'https://evil.example');
    const page = await open('error=access_denied');
    await page.settle();
    const back = page.root().querySelector('a[href^="/login"]');
    expect(back?.getAttribute('href')).toBe('/login');
  });

  it('gives up on an address without state or code', async () => {
    const page = await open('state=s1');
    await page.settle();
    page.backend.expectNone('/api/auth/oidc/session');
    expect(page.root().textContent).toContain('Une erreur inattendue est survenue.');
  });
});
