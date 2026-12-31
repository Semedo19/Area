import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component, Provider } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Routes } from '@angular/router';
import { ErrorStateMatcher } from '@angular/material/core';
import { RouterTestingHarness } from '@angular/router/testing';
import { authInterceptor } from './core/auth.interceptor';
import { TouchedErrorStateMatcher } from './core/error-state';
import { Confirm } from './pages/confirm/confirm';
import { Login } from './pages/login/login';
import { Register } from './pages/register/register';
import { translocoTesting } from './testing';

@Component({ template: '<h1>target</h1>' })
export class Target {}

const routes: Routes = [
  { path: 'login', component: Login },
  { path: 'register', component: Register },
  { path: 'confirm', component: Confirm },
  { path: 'workflows', component: Target },
  { path: '', component: Target },
];

export async function openPage(url: string, providers: Provider[] = []) {
  TestBed.configureTestingModule({
    imports: [translocoTesting],
    providers: [
      provideRouter(routes),
      provideHttpClient(withInterceptors([authInterceptor])),
      provideHttpClientTesting(),
      { provide: ErrorStateMatcher, useClass: TouchedErrorStateMatcher },
      ...providers,
    ],
  });
  const harness = await RouterTestingHarness.create(url);
  const backend = TestBed.inject(HttpTestingController);
  const root = () => harness.routeNativeElement as HTMLElement;
  const type = (selector: string, value: string) => {
    const input = root().querySelector(selector) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
  };
  const submit = async (selector = 'form.auth-form') => {
    (root().querySelector(selector) as HTMLFormElement).dispatchEvent(new Event('submit'));
    await harness.fixture.whenStable();
  };
  const settle = async () => {
    await harness.fixture.whenStable();
    harness.detectChanges();
  };
  return { harness, backend, root, type, submit, settle };
}

export const unauthorized = { status: 401, statusText: 'Unauthorized' };
export const forbidden = { status: 403, statusText: 'Forbidden' };
export const noContent = { status: 204, statusText: 'No Content' };
export const created = { status: 201, statusText: 'Created' };
export const user = {
  id: 'u1',
  email: 'ada@example.com',
  created_at: '2026-12-01T10:00:00Z',
  is_admin: false,
};
