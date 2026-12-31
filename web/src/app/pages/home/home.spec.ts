import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { About } from '@api';
import { authInterceptor } from '../../core/auth.interceptor';
import { translocoTesting } from '../../testing';
import { Home } from './home';

const about = {
  schema_version: '1.0',
  languages: ['fr', 'en'],
  services: [
    {
      id: 'discord',
      name: { fr: 'Discord', en: 'Discord' },
      description: {},
      subscription: 'oauth2',
      actions: [],
      reactions: [],
    },
    {
      id: 'github',
      name: { fr: 'GitHub', en: 'GitHub' },
      description: {},
      subscription: 'oauth2',
      actions: [],
      reactions: [],
    },
  ],
  condition_operators: {},
} as unknown as About;

describe('Home page', () => {
  async function open() {
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([{ path: '', component: Home }]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    const harness = await RouterTestingHarness.create('/');
    const backend = TestBed.inject(HttpTestingController);
    const root = () => harness.routeNativeElement as HTMLElement;
    const settle = async () => {
      for (let i = 0; i < 3; i++) {
        await harness.fixture.whenStable();
        await new Promise((resolve) => setTimeout(resolve));
        harness.detectChanges();
      }
    };
    return { backend, root, settle };
  }

  it('shows the three steps of a workflow, the trigger first', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    const steps = [...page.root().querySelectorAll('.step h3')].map((h) => h.textContent?.trim());
    expect(steps).toEqual(['Un déclencheur', 'Une condition', 'Des réactions']);
  });

  it('lists the services read from the catalogue, never written in the page', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    const services = [...page.root().querySelectorAll('.services li')].map((li) =>
      li.textContent?.trim(),
    );
    expect(services).toEqual(['Discord', 'GitHub']);
  });

  it('hides the services when the catalogue cannot be read', async () => {
    const page = await open();
    page.backend
      .expectOne('/api/about.json')
      .flush(
        { code: 'connectors_unavailable', message: 'x' },
        { status: 503, statusText: 'Unavailable' },
      );
    await page.settle();
    expect(page.root().querySelector('.services')).toBeNull();
    expect(page.root().querySelector('h1')).not.toBeNull();
  });
});
