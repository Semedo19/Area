import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { About, ApiError, CatalogueService, WorkflowsService } from '@api';
import { authInterceptor } from './auth.interceptor';

describe('generated API client', () => {
  let backend: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    backend = TestBed.inject(HttpTestingController);
  });

  afterEach(() => backend.verify());

  it('calls the API under the base path of the contract, with the session cookie', () => {
    let languages: string[] = [];
    TestBed.inject(CatalogueService)
      .getAbout()
      .subscribe((about) => (languages = about.languages));
    const req = backend.expectOne('/api/about.json');
    expect(req.request.method).toBe('GET');
    expect(req.request.withCredentials).toBe(true);
    req.flush({
      schema_version: '1.0',
      languages: ['fr', 'en'],
      services: [],
      condition_operators: {},
    } satisfies About);
    expect(languages).toEqual(['fr', 'en']);
  });

  it('redirects to login when a generated service gets a 401', () => {
    const router = TestBed.inject(Router);
    vi.spyOn(router, 'navigate').mockResolvedValue(true);
    let failed = false;
    TestBed.inject(WorkflowsService)
      .listWorkflows()
      .subscribe({ error: () => (failed = true) });
    backend
      .expectOne('/api/workflows')
      .flush({ code: 'unauthenticated', message: 'no session' } satisfies ApiError, {
        status: 401,
        statusText: 'Unauthorized',
      });
    expect(router.navigate).toHaveBeenCalledWith(['/login'], { queryParams: { returnUrl: '/' } });
    expect(failed).toBe(true);
  });
});
