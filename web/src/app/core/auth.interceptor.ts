import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject, Injector } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, throwError } from 'rxjs';
import { SessionService } from './session';
import { SKIP_LOGIN_REDIRECT } from './skip-login-redirect';

export { SKIP_LOGIN_REDIRECT } from './skip-login-redirect';

export const authInterceptor: HttpInterceptorFn = (req, next) => {
  const injector = inject(Injector);
  return next(req.clone({ withCredentials: true })).pipe(
    catchError((error: unknown) => {
      // Resolved here, not with inject() above: the translation loader goes through this
      // interceptor while the Router is still being built (Router -> TitleStrategy -> Transloco
      // -> HttpClient), and injecting it eagerly throws NG0200 (circular dependency).
      const router = injector.get(Router);
      const onLoginPage = router.url.split(/[?#]/)[0] === '/login';
      // Any 401 means the server holds no session for this browser: the header must follow,
      // whether or not the request asked to skip the redirect.
      if (error instanceof HttpErrorResponse && error.status === 401) {
        injector.get(SessionService).forget();
      }
      if (
        error instanceof HttpErrorResponse &&
        error.status === 401 &&
        !req.context.get(SKIP_LOGIN_REDIRECT) &&
        !onLoginPage
      ) {
        void router.navigate(['/login'], { queryParams: { returnUrl: router.url } });
      }
      return throwError(() => error);
    }),
  );
};
