import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { authGuard } from './auth.guard';

@Component({ template: '' })
class Blank {}

describe('authGuard', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'login', component: Blank },
          { path: 'workflows', component: Blank, canActivate: [authGuard] },
        ]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
  });

  it('sends a signed-out user to login, keeping the page asked for', async () => {
    const router = TestBed.inject(Router);
    const navigation = router.navigateByUrl('/workflows');
    const me = await vi.waitFor(() => TestBed.inject(HttpTestingController).expectOne('/api/me'));
    me.flush(
      { code: 'unauthenticated', message: 'x' },
      { status: 401, statusText: 'Unauthorized' },
    );
    await navigation;
    expect(router.url).toBe('/login?returnUrl=%2Fworkflows');
  });

  it('lets a signed-in user through', async () => {
    const router = TestBed.inject(Router);
    const navigation = router.navigateByUrl('/workflows');
    const me = await vi.waitFor(() => TestBed.inject(HttpTestingController).expectOne('/api/me'));
    me.flush({ id: 'u1', email: 'ada@example.com', created_at: '2026-12-01T10:00:00Z' });
    await navigation;
    expect(router.url).toBe('/workflows');
  });
});
