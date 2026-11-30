import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'

i18n.use(initReactI18next).init({
  resources: {
    en: {
      translation: {
        title: 'Ping',
        loading: 'Loading…',
        status: 'Server status: {{status}}',
        unreachable: 'Server unreachable: {{error}}',
        switchLanguage: 'Français',
      },
    },
    fr: {
      translation: {
        title: 'Ping',
        loading: 'Chargement…',
        status: 'Statut du serveur : {{status}}',
        unreachable: 'Serveur injoignable : {{error}}',
        switchLanguage: 'English',
      },
    },
  },
  lng: 'fr',
  fallbackLng: 'en',
  interpolation: {
    escapeValue: false,
  },
})

export default i18n
