import { provideHttpClient, withInterceptors } from '@angular/common/http';
import {
  ApplicationConfig,
  inject,
  Injector,
  isDevMode,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
} from '@angular/core';
import { createCloseScrollStrategy } from '@angular/cdk/overlay';
import { ErrorStateMatcher } from '@angular/material/core';
import { MAT_SELECT_SCROLL_STRATEGY } from '@angular/material/select';
import { provideRouter, TitleStrategy } from '@angular/router';
import { provideTransloco } from '@jsverse/transloco';
import { routes } from './app.routes';
import { authInterceptor } from './core/auth.interceptor';
import { TouchedErrorStateMatcher } from './core/error-state';
import { LANGUAGES, LanguageService } from './core/language';
import { TranslatedTitleStrategy } from './core/title-strategy';
import { TranslocoHttpLoader } from './core/transloco-loader';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideRouter(routes),
    { provide: TitleStrategy, useClass: TranslatedTitleStrategy },
    provideHttpClient(withInterceptors([authInterceptor])),
    { provide: ErrorStateMatcher, useClass: TouchedErrorStateMatcher },
    // An open list closes when the page scrolls, instead of following it across the screen.
    {
      provide: MAT_SELECT_SCROLL_STRATEGY,
      useFactory: () => {
        const injector = inject(Injector);
        return () => createCloseScrollStrategy(injector);
      },
    },
    provideTransloco({
      config: {
        availableLangs: [...LANGUAGES],
        defaultLang: 'fr',
        fallbackLang: 'fr',
        reRenderOnLangChange: true,
        prodMode: !isDevMode(),
        missingHandler: { logMissingKey: true },
      },
      loader: TranslocoHttpLoader,
    }),
    provideAppInitializer(() => inject(LanguageService).init()),
  ],
};
