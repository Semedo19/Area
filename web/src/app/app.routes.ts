import { Routes } from '@angular/router';

export const routes: Routes = [
  {
    path: '',
    title: 'title.home',
    loadComponent: () => import('./pages/home/home').then((m) => m.Home),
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
    path: '**',
    title: 'title.notFound',
    loadComponent: () => import('./pages/not-found/not-found').then((m) => m.NotFound),
  },
];
