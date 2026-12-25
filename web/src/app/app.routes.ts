import { Routes } from '@angular/router';
import { authGuard } from './core/auth.guard';
import { oidcResultResolver } from './pages/oidc-callback/oidc-result';
import { linkResultResolver } from './pages/subscription-callback/link-result';

export const routes: Routes = [
  {
    path: '',
    title: 'title.home',
    loadComponent: () => import('./pages/home/home').then((m) => m.Home),
  },
  {
    // No guard: the end of a connection with Google opens the session (ADR 0029).
    path: 'login/callback',
    title: 'title.oidcCallback',
    resolve: { result: oidcResultResolver },
    loadComponent: () => import('./pages/oidc-callback/oidc-callback').then((m) => m.OidcCallback),
  },
  {
    path: 'login',
    title: 'title.login',
    loadComponent: () => import('./pages/login/login').then((m) => m.Login),
  },
  {
    path: 'register',
    title: 'title.register',
    loadComponent: () => import('./pages/register/register').then((m) => m.Register),
  },
  {
    path: 'confirm',
    title: 'title.confirm',
    loadComponent: () => import('./pages/confirm/confirm').then((m) => m.Confirm),
  },
  {
    path: 'workflows',
    title: 'title.workflows',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/workflows/workflows').then((m) => m.Workflows),
  },
  {
    path: 'workflows/new',
    title: 'title.builder',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/builder/builder').then((m) => m.Builder),
  },
  {
    path: 'workflows/:id/edit',
    title: 'title.editWorkflow',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/builder/builder').then((m) => m.Builder),
  },
  {
    path: 'workflows/:id/runs',
    title: 'title.workflowRuns',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/runs/workflow-runs').then((m) => m.WorkflowRuns),
  },
  {
    path: 'runs/:id',
    title: 'title.run',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/runs/run-detail').then((m) => m.RunDetail),
  },
  {
    path: 'profile',
    title: 'title.profile',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/profile/profile').then((m) => m.Profile),
  },
  {
    path: 'services',
    title: 'title.services',
    canActivate: [authGuard],
    loadComponent: () => import('./pages/services/services').then((m) => m.Services),
  },
  {
    // No guard: without a session, the page says to sign in, and drops the result (ADR 0016).
    path: 'subscriptions/callback',
    title: 'title.callback',
    // Read before the router rewrites the address (see linkResultResolver).
    resolve: { result: linkResultResolver },
    loadComponent: () =>
      import('./pages/subscription-callback/subscription-callback').then(
        (m) => m.SubscriptionCallback,
      ),
  },
  {
    path: '**',
    title: 'title.notFound',
    loadComponent: () => import('./pages/not-found/not-found').then((m) => m.NotFound),
  },
];
