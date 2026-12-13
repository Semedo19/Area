import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { authInterceptor } from './auth.interceptor';
import { SessionService } from './session';

const user = { id: 'u1', email: 'ada@example.com', created_at: '2026-12-01T10:00:00Z' };

describe('SessionService', () => {
  let session: SessionService;
  let backend: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    session = TestBed.inject(SessionService);
    backend = TestBed.inject(HttpTestingController);
  });

  afterEach(() => backend.verify());

  it('knows the signed-in user', async () => {
    const done = session.refresh();
    backend.expectOne('/api/me').flush(user);
    expect(await done).toEqual(user);
    expect(session.signedIn()).toBe(true);
  });

  it('treats a 401 on /me as signed out, without redirecting', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate');
    const done = session.refresh();
    backend
      .expectOne('/api/me')
      .flush(
        { code: 'unauthenticated', message: 'x' },
        { status: 401, statusText: 'Unauthorized' },
      );
    expect(await done).toBeNull();
    expect(session.known()).toBe(true);
    expect(session.signedIn()).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
  });

  it('asks /me only once when refreshed twice at the same time', async () => {
    const first = session.refresh();
    const second = session.refresh();
    backend.expectOne('/api/me').flush(user);
    expect(await first).toEqual(await second);
  });

  it('opens a session, then reads the user', async () => {
    const done = session.login({ email: user.email, password: 'secret-pass' });
    const post = backend.expectOne('/api/auth/session');
    expect(post.request.method).toBe('POST');
    expect(post.request.body).toEqual({ email: user.email, password: 'secret-pass' });
    post.flush(null, { status: 204, statusText: 'No Content' });
    await Promise.resolve();
    backend.expectOne('/api/me').flush(user);
    expect(await done).toEqual(user);
  });

  it('reads the user again after the login, even while an older /me is pending', async () => {
    const before = session.refresh();
    const done = session.login({ email: user.email, password: 'secret-pass' });
    backend.expectOne('/api/auth/session').flush(null, { status: 204, statusText: 'No Content' });
    await Promise.resolve();
    const requests = backend.match('/api/me');
    expect(requests.length).toBe(2);
    requests[0].flush(
      { code: 'unauthenticated', message: 'x' },
      { status: 401, statusText: 'Unauthorized' },
    );
    requests[1].flush(user);
    expect(await before).toBeNull();
    expect(await done).toEqual(user);
  });

  it('forgets the user on logout', async () => {
    const refreshed = session.refresh();
    backend.expectOne('/api/me').flush(user);
    await refreshed;
    const done = session.logout();
    const req = backend.expectOne('/api/auth/session');
    expect(req.request.method).toBe('DELETE');
    req.flush(null, { status: 204, statusText: 'No Content' });
    await done;
    expect(session.user()).toBeNull();
  });
});
