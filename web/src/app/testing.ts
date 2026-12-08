import { TranslocoTestingModule } from '@jsverse/transloco';
import en from '../../public/i18n/en.json';
import fr from '../../public/i18n/fr.json';

export const translocoTesting = TranslocoTestingModule.forRoot({
  langs: { fr, en },
  translocoConfig: { availableLangs: ['fr', 'en'], defaultLang: 'fr', reRenderOnLangChange: true },
  preloadLangs: true,
});
