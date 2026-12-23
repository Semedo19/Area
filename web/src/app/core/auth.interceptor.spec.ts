import { HttpClient, HttpContext, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { SessionService } from './session';
import { authInterceptor, SKIP_LOGIN_REDIRECT } from './auth.interceptor';

describe('authInterceptor', () => {
  let http: HttpClient;
  let backend: HttpTestingController;
  let router: Router;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpClient);
    backend = TestBed.inject(HttpTestingController);
    router = TestBed.inject(Router);
    vi.spyOn(router, 'navigate').mockResolvedValue(true);
  });

  afterEach(() => backend.verify());

  it('sends the session cookie with every request', () => {
    http.get('/workflows').subscribe();
    const req = backend.expectOne('/workflows');
    expect(req.request.withCredentials).toBe(true);
    req.flush([]);
  });

  it('redirects to login on a 401 response', () => {
    let failed = false;
    http.get('/workflows').subscribe({ error: () => (failed = true) });
    backend.expectOne('/workflows').flush(null, { status: 401, statusText: 'Unauthorized' });
    expect(router.navigate).toHaveBeenCalledWith(['/login'], { queryParams: { returnUrl: '/' } });
    expect(failed).toBe(true);
  });

  it('lets other errors through without redirecting', () => {
    let failed = false;
    http.get('/workflows').subscribe({ error: () => (failed = true) });
    backend.expectOne('/workflows').flush(null, { status: 500, statusText: 'Server Error' });
    expect(router.navigate).not.toHaveBeenCalled();
    expect(failed).toBe(true);
  });

  it('does not redirect when the request asks to skip it', () => {
    let failed = false;
    const context = new HttpContext().set(SKIP_LOGIN_REDIRECT, true);
    http.get('/api/me', { context }).subscribe({ error: () => (failed = true) });
    backend.expectOne('/api/me').flush(null, { status: 401, statusText: 'Unauthorized' });
    expect(router.navigate).not.toHaveBeenCalled();
    expect(failed).toBe(true);
  });

  it('forgets the session on a 401 even when the request skips the redirect', async () => {
    const session = TestBed.inject(SessionService);
    const refreshed = session.refresh();
    backend
      .expectOne('/api/me')
      .flush({ id: 'u1', email: 'ada@example.com', created_at: '2026-12-01T10:00:00Z' });
    await refreshed;
    expect(session.signedIn()).toBe(true);
    const context = new HttpContext().set(SKIP_LOGIN_REDIRECT, true);
    http.get('/api/workflows', { context }).subscribe({ error: () => undefined });
    backend.expectOne('/api/workflows').flush(null, { status: 401, statusText: 'Unauthorized' });
    expect(session.signedIn()).toBe(false);
    expect(router.navigate).not.toHaveBeenCalled();
  });

  it('keeps the session and the page when a form gets a wrong password', async () => {
    const session = TestBed.inject(SessionService);
    const refreshed = session.refresh();
    backend
      .expectOne('/api/me')
      .flush({ id: 'u1', email: 'ada@example.com', created_at: '2026-12-01T10:00:00Z' });
    await refreshed;
    let failed = false;
    http.post('/api/auth/confirm', {}).subscribe({ error: () => (failed = true) });
    backend
      .expectOne('/api/auth/confirm')
      .flush(
        { code: 'invalid_credentials', message: 'x' },
        { status: 401, statusText: 'Unauthorized' },
      );
    expect(failed).toBe(true);
    expect(session.signedIn()).toBe(true);
    expect(router.navigate).not.toHaveBeenCalled();
  });

  it('does not redirect when already on the login page', () => {
    vi.spyOn(router, 'url', 'get').mockReturnValue('/login?returnUrl=%2Fworkflows');
    http.post('/api/auth/session', {}).subscribe({ error: () => undefined });
    backend.expectOne('/api/auth/session').flush(null, { status: 401, statusText: 'Unauthorized' });
    expect(router.navigate).not.toHaveBeenCalled();
  });
});
