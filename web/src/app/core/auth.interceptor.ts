import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject, Injector } from '@angular/core';
import { Router } from '@angular/router';
import { catchError, throwError } from 'rxjs';
import { toUiError } from './api-errors';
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
      // A 401 means the server holds no session for this browser: the header must follow,
      // whether or not the request asked to skip the redirect. Except invalid_credentials, which
      // refuses the password typed in a form (login, confirmation) and says nothing of the session.
      const sessionLost =
        error instanceof HttpErrorResponse &&
        error.status === 401 &&
        toUiError(error).code !== 'invalid_credentials';
      if (sessionLost) {
        injector.get(SessionService).forget();
      }
      if (sessionLost && !req.context.get(SKIP_LOGIN_REDIRECT) && !onLoginPage) {
        void router.navigate(['/login'], { queryParams: { returnUrl: router.url } });
      }
      return throwError(() => error);
    }),
  );
};
