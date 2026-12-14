import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Location } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { About } from '@api';
import { authInterceptor } from '../../core/auth.interceptor';
import { translocoTesting } from '../../testing';
import { unauthorized, user } from '../../testing-pages';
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

describe('Subscription callback page', () => {
  async function open(fragment: string) {
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([{ path: 'subscriptions/callback', component: SubscriptionCallback }]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    const harness = await RouterTestingHarness.create(`/subscriptions/callback#${fragment}`);
    const backend = TestBed.inject(HttpTestingController);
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

  it('gives up without a session, and invites to sign in', async () => {
    const page = await open('service=github&state=s1&code=c1');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend
      .expectOne('/api/me')
      .flush({ code: 'unauthenticated', message: 'x' }, unauthorized);
    await page.settle();
    page.backend.expectNone('/api/subscriptions/github/complete');
    expect(page.root().textContent).toContain('Connectez-vous, puis reliez le service à nouveau.');
    expect(page.root().querySelector('a')?.getAttribute('href')).toBe(
      '/login?returnUrl=%2Fservices',
    );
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
  });

  it('refuses a malformed service id', async () => {
    const page = await open('service=..%2Fadmin&state=s1&code=c1');
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    page.backend.expectNone((r) => r.url.includes('/complete'));
    expect(page.root().textContent).toContain('erreur inattendue');
  });
});
