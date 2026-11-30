import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

type PingResponse = {
  status: string
}

function App() {
  const { t, i18n } = useTranslation()
  const [status, setStatus] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    document.documentElement.lang = i18n.language
  }, [i18n.language])

  useEffect(() => {
    let cancelled = false

    async function ping() {
      try {
        const response = await fetch('/ping')
        if (!response.ok) {
          throw new Error(`HTTP ${response.status}`)
        }
        const data: PingResponse = await response.json()
        if (!cancelled) setStatus(data.status)
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : String(err))
        }
      }
    }

    ping()
    return () => {
      cancelled = true
    }
  }, [])

  function switchLanguage() {
    i18n.changeLanguage(i18n.language === 'fr' ? 'en' : 'fr')
  }

  return (
    <main>
      <button type="button" onClick={switchLanguage}>
        {t('switchLanguage')}
      </button>
      <h1>{t('title')}</h1>
      {error ? (
        <p role="alert">{t('unreachable', { error })}</p>
      ) : status ? (
        <p>{t('status', { status })}</p>
      ) : (
        <p>{t('loading')}</p>
      )}
    </main>
  )
}

export default App
