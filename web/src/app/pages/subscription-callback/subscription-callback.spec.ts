import { provideHttpClient, withInterceptors } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import { Location } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { About } from '@api';
import { authInterceptor } from '../../core/auth.interceptor';
import { SessionService } from '../../core/session';
import { translocoTesting } from '../../testing';
import { unauthorized, user } from '../../testing-pages';
import { linkResultResolver, readLinkResult } from './link-result';
import { SubscriptionCallback } from './subscription-callback';

const about = {
  schema_version: '1.0',
  languages: ['fr', 'en'],
  services: [
    {
      id: 'github',
      name: { fr: 'GitHub', en: 'GitHub' },
      description: { fr: '', en: '' },
      subscription: 'oauth2',
      actions: [],
      reactions: [],
    },
  ],
  condition_operators: {},
} as unknown as About;

describe('readLinkResult', () => {
  it('decodes the fragment once, so a code keeps its + & = and %', () => {
    expect(readLinkResult('#service=github&state=s1&code=a%2Bb%26c%3Dd%2541')).toEqual({
      service: 'github',
      state: 's1',
      code: 'a+b&c=d%41',
      error: null,
    });
  });
});

/** The code serves once: the page says where to start over, whatever the error suggests. */
const linkAgain = 'reliez le service à nouveau depuis « Mes services »';

describe('Subscription callback page', () => {
  afterEach(() => window.history.replaceState(null, '', '/'));

  async function open(fragment: string, { signedIn = false } = {}) {
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([
          {
            path: 'subscriptions/callback',
            component: SubscriptionCallback,
            resolve: { result: linkResultResolver },
          },
          { path: 'login', component: SubscriptionCallback },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    const backend = TestBed.inject(HttpTestingController);
    if (signedIn) {
      const opened = TestBed.inject(SessionService).refresh();
      backend.expectOne('/api/me').flush(user);
      await opened;
    }
    // As in the browser: the fragment arrives encoded, as the API's callback wrote it.
    window.history.replaceState(null, '', `/subscriptions/callback#${fragment}`);
    const harness = await RouterTestingHarness.create(`/subscriptions/callback#${fragment}`);
    const root = () => harness.routeNativeElement as HTMLElement;
    // The pages chain several promises: let each one resolve before checking.
    const settle = async () => {
      for (let i = 0; i < 5; i++) {
        await harness.fixture.whenStable();
        await new Promise((resolve) => setTimeout(resolve));
        harness.detectChanges();
      }
    };
    return { backend, root, settle };
  }

  it('erases the result from the address, then completes the link with the session', async () => {
    const page = await open('service=github&state=s1&code=c1');
    expect(TestBed.inject(Location).path(true)).toBe('/subscriptions/callback');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/me').flush(user);
    await page.settle();
    const req = page.backend.expectOne('/api/subscriptions/github/complete');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ state: 's1', code: 'c1' });
    req.flush({ service: 'github', state: 'active' });
    await page.settle();
    expect(page.root().textContent).toContain('GitHub est relié.');
  });

  it('says when the user refused access, without calling the API', async () => {
    const page = await open('service=github&error=access_denied');
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    page.backend.expectNone('/api/subscriptions/github/complete');
    expect(page.root().textContent).toContain('Vous avez refusé');
  });

  it('shows an unknown provider error as a server error, never as given', async () => {
    const page = await open('service=github&error=%3Cb%3Ehello%3C%2Fb%3E');
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    expect(page.root().textContent).toContain('Le service a rencontré une erreur.');
    expect(page.root().textContent).not.toContain('hello');
  });

  // Only where the message says to try again: not after a refusal of the user, nor when the
  // administrator has to act first.
  for (const { error, again } of [
    { error: 'invalid_request', again: true },
    { error: 'server_error', again: true },
    { error: 'temporarily_unavailable', again: true },
    { error: 'access_denied', again: false },
    { error: 'unauthorized_client', again: false },
    { error: 'unsupported_response_type', again: false },
    { error: 'invalid_scope', again: false },
  ]) {
    it(`${again ? 'says' : 'does not say'} where to start over after ${error}`, async () => {
      const page = await open(`service=github&error=${error}`);
      page.backend.expectOne('/api/about.json').flush(about);
      await page.settle();
      expect(page.root().textContent?.includes(linkAgain)).toBe(again);
    });
  }

  it('gives up without a session, and invites to sign in', async () => {
    const page = await open('service=github&state=s1&code=c1');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend
      .expectOne('/api/me')
      .flush({ code: 'unauthenticated', message: 'x' }, unauthorized);
    await page.settle();
    page.backend.expectNone('/api/subscriptions/github/complete');
    expect(page.root().textContent).toContain(
      "Vous n'êtes pas connecté. Connectez-vous, puis reliez le service à nouveau.",
    );
    expect(page.root().querySelector('a')?.getAttribute('href')).toBe(
      '/login?returnUrl=%2Fservices',
    );
    // The header follows: signed out, not unknown.
    expect(TestBed.inject(SessionService).user()).toBeNull();
  });

  // #260: only a 401 means signed out. Any other failure of /me says what went wrong, and sends
  // back to the services, since the user may well be signed in.
  for (const { name, fail, message } of [
    {
      name: 'a network error',
      fail: (req: TestRequest) =>
        req.error(new ProgressEvent('error'), { status: 0, statusText: '' }),
      message: 'Le serveur est injoignable.',
    },
    {
      name: 'a gateway error',
      fail: (req: TestRequest) =>
        req.flush('<html>Bad Gateway</html>', { status: 502, statusText: 'Bad Gateway' }),
      message: 'Le serveur est injoignable.',
    },
    {
      name: 'a 500 of the API',
      fail: (req: TestRequest) =>
        req.flush(
          { code: 'internal_error', message: 'x' },
          { status: 500, statusText: 'Internal Server Error' },
        ),
      message: 'Le serveur a rencontré une erreur.',
    },
    {
      name: 'a 500 without a code of the contract',
      fail: (req: TestRequest) =>
        req.flush('boom', { status: 500, statusText: 'Internal Server Error' }),
      message: 'Une erreur inattendue est survenue.',
    },
  ]) {
    it(`reports ${name} from /me as such, not as signed out`, async () => {
      const page = await open('service=github&state=s1&code=c1');
      page.backend.expectOne('/api/about.json').flush(about);
      fail(page.backend.expectOne('/api/me'));
      await page.settle();
      page.backend.expectNone('/api/subscriptions/github/complete');
      expect(page.root().textContent).toContain(message);
      expect(page.root().textContent).not.toContain("Vous n'êtes pas connecté");
      expect(page.root().textContent).toContain(linkAgain);
      expect(page.root().querySelector('a')?.getAttribute('href')).toBe('/services');
    });
  }

  // A failure of /me says nothing about the session: it must not sign the user out. In the
  // browser, the page always opens on a full load, so the session is still unknown and the
  // header shows neither the user nor "Sign in"; it is opened first here to see it kept.
  it('keeps the user of the header when /me fails', async () => {
    const page = await open('service=github&state=s1&code=c1', { signedIn: true });
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/me').flush('', { status: 503, statusText: 'Unavailable' });
    await page.settle();
    expect(page.root().textContent).toContain('Le serveur est injoignable.');
    expect(TestBed.inject(SessionService).user()).toEqual(user);
  });

  it('sends a code holding + & = and % exactly as the provider gave it', async () => {
    const page = await open('service=github&state=s1&code=a%2Bb%26c%3Dd%2541');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/me').flush(user);
    await page.settle();
    const req = page.backend.expectOne('/api/subscriptions/github/complete');
    expect(req.request.body).toEqual({ state: 's1', code: 'a+b&c=d%41' });
  });

  it('gives up on a 401 from complete, without putting state or code in an address', async () => {
    const page = await open('service=github&state=s1&code=c1');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/me').flush(user);
    await page.settle();
    page.backend
      .expectOne('/api/subscriptions/github/complete')
      .flush({ code: 'unauthenticated', message: 'x' }, unauthorized);
    await page.settle();
    expect(page.root().textContent).toContain("Vous n'êtes pas connecté.");
    // The header must not keep showing the user as signed in.
    expect(TestBed.inject(SessionService).signedIn()).toBe(false);
    const path = TestBed.inject(Location).path(true);
    expect(path).toBe('/subscriptions/callback');
    expect(path).not.toContain('c1');
  });

  it('explains an expired or foreign state', async () => {
    const page = await open('service=github&state=s1&code=c1');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/me').flush(user);
    await page.settle();
    page.backend
      .expectOne('/api/subscriptions/github/complete')
      .flush(
        { code: 'invalid_oauth_state', message: 'x' },
        { status: 400, statusText: 'Bad Request' },
      );
    await page.settle();
    expect(page.root().textContent).toContain(
      "La liaison du service a expiré ou n'est pas la vôtre.",
    );
    expect(page.root().textContent).toContain(linkAgain);
  });

  it('refuses a malformed service id', async () => {
    const page = await open('service=..%2Fadmin&state=s1&code=c1');
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    page.backend.expectNone((r) => r.url.includes('/complete'));
    expect(page.root().textContent).toContain('erreur inattendue');
  });
});
