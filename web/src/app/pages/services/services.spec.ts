import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { About, Subscription } from '@api';
import { authInterceptor } from '../../core/auth.interceptor';
import { ExternalNavigation } from '../../core/external-navigation';
import { translocoTesting } from '../../testing';
import { Services } from './services';

const about = {
  schema_version: '1.0',
  languages: ['fr', 'en'],
  services: [
    {
      id: 'github',
      name: { fr: 'GitHub', en: 'GitHub' },
      description: { fr: 'Dépôts et issues', en: 'Repositories and issues' },
      subscription: 'oauth2',
      actions: [],
      reactions: [],
    },
    {
      id: 'timer',
      name: { fr: 'Minuteur', en: 'Timer' },
      description: { fr: "À l'heure dite", en: 'At a given time' },
      subscription: 'none',
      actions: [],
      reactions: [],
    },
  ],
  condition_operators: {},
} as unknown as About;

const failure = { status: 503, statusText: 'Service Unavailable' };

describe('Services page', () => {
  let go: ReturnType<typeof vi.fn>;

  async function open() {
    go = vi.fn(() => true);
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([{ path: 'services', component: Services }]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
        { provide: ExternalNavigation, useValue: { go } },
      ],
    });
    const harness = await RouterTestingHarness.create('/services');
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

  async function ready(subscriptions: Subscription[] = []) {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/subscriptions').flush(subscriptions);
    await page.settle();
    return page;
  }

  const buttons = (root: HTMLElement) =>
    [...root.querySelectorAll('button')].map((b) => b.textContent?.replace(/\s+/g, ' ').trim());

  it('lists the services of the catalogue, with a link button only for OAuth2', async () => {
    const page = await ready();
    const text = page.root().textContent ?? '';
    expect(text).toContain('GitHub');
    expect(text).toContain('Dépôts et issues');
    expect(text).toContain('Non relié');
    expect(text).toContain('Minuteur');
    expect(text).toContain('Sans liaison');
    expect(buttons(page.root())).toEqual(['Relier GitHub']);
  });

  it('names a service by its id when the catalogue has neither the language nor English', async () => {
    const page = await open();
    const unnamed = structuredClone(about) as About;
    unnamed.services[0].name = { de: 'GitHub' };
    page.backend.expectOne('/api/about.json').flush(unnamed);
    page.backend.expectOne('/api/subscriptions').flush([]);
    await page.settle();
    expect(page.root().querySelector('h2')?.textContent?.trim()).toBe('github');
    expect(buttons(page.root())).toEqual(['Relier github']);
  });

  it('counts the linked services among those a user links', async () => {
    const page = await ready([{ service: 'github', state: 'active' }]);
    // The timer needs no link: it is not counted.
    expect(page.root().querySelector('.summary')?.textContent).toContain('1 service relié sur 1');
  });

  it('lists what each service can do, read from the catalogue', async () => {
    const page = await open();
    const rich = structuredClone(about) as About;
    rich.services[0].actions = [
      {
        id: 'github.issue_opened',
        name: { fr: 'Nouvelle issue', en: 'New issue' },
        description: {},
        deprecated: false,
        params: [],
        outputs: [],
      },
      {
        id: 'github.old',
        name: { fr: 'Ancienne', en: 'Old' },
        description: {},
        deprecated: true,
        params: [],
        outputs: [],
      },
    ] as unknown as About['services'][0]['actions'];
    rich.services[0].reactions = [
      {
        id: 'github.comment_issue',
        name: { fr: 'Commenter une issue', en: 'Comment' },
        description: {},
        deprecated: false,
        params: [],
        outputs: [],
      },
    ] as unknown as About['services'][0]['reactions'];
    page.backend.expectOne('/api/about.json').flush(rich);
    page.backend.expectOne('/api/subscriptions').flush([]);
    await page.settle();
    const tags = [...page.root().querySelectorAll('.tags li')].map((li) => li.textContent?.trim());
    expect(tags).toEqual(['Nouvelle issue', 'Commenter une issue']);
  });

  it('shows a linked service without a button', async () => {
    const page = await ready([{ service: 'github', state: 'active' }]);
    expect(page.root().textContent).toContain('Relié');
    expect(buttons(page.root())).toEqual([]);
  });

  it('offers to reconnect a service whose access was refused', async () => {
    const page = await ready([{ service: 'github', state: 'needs_reconnect' }]);
    expect(page.root().textContent).toContain('À reconnecter');
    expect(buttons(page.root())).toEqual(['Reconnecter GitHub']);
  });

  it('asks the API for the consent page, then opens it', async () => {
    const page = await ready();
    page.root().querySelector('button')?.click();
    const req = page.backend.expectOne('/api/subscriptions/github/authorize');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ client: 'web' });
    req.flush({ authorization_url: 'https://github.com/login/oauth/authorize?state=s' });
    await page.settle();
    expect(go).toHaveBeenCalledWith('https://github.com/login/oauth/authorize?state=s');
  });

  it('enables the button again when the browser restores the page after the consent page', async () => {
    const page = await ready();
    const button = () => page.root().querySelector('button') as HTMLButtonElement;
    button().click();
    page.backend
      .expectOne('/api/subscriptions/github/authorize')
      .flush({ authorization_url: 'https://github.com/login/oauth/authorize?state=s' });
    await page.settle();
    expect(button().disabled).toBe(true);
    window.dispatchEvent(new Event('pageshow'));
    await page.settle();
    expect(button().disabled).toBe(false);
  });

  it('explains why the consent page could not be prepared', async () => {
    const page = await ready();
    page.root().querySelector('button')?.click();
    page.backend
      .expectOne('/api/subscriptions/github/authorize')
      .flush({ code: 'connectors_unavailable', message: 'x' }, failure);
    await page.settle();
    expect(go).not.toHaveBeenCalled();
    expect(page.root().querySelector('[role="status"] .form-error')).not.toBeNull();
    expect(page.root().querySelector('button')?.disabled).toBe(false);
  });

  it('says when this server cannot link the service', async () => {
    const page = await ready();
    page.root().querySelector('button')?.click();
    page.backend
      .expectOne('/api/subscriptions/github/authorize')
      .flush({ code: 'not_found', message: 'x' }, { status: 404, statusText: 'Not Found' });
    await page.settle();
    expect(page.root().textContent).toContain('Ce serveur ne sait pas encore relier ce service.');
  });

  it('says when the catalogue cannot be read, and tries again', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(null, failure);
    page.backend.expectOne('/api/subscriptions').flush([]);
    await page.settle();
    expect(page.root().textContent).toContain('La liste des services est indisponible');
    page.root().querySelector('button')?.click();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/subscriptions').flush([]);
    await page.settle();
    expect(page.root().textContent).toContain('GitHub');
  });
});
