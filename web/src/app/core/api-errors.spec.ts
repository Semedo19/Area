import { HttpErrorResponse } from '@angular/common/http';
import { ApiErrorCode, ValidationErrorCode } from '@api';
import en from '../../../public/i18n/en.json';
import fr from '../../../public/i18n/fr.json';
import { fieldErrors, toUiError } from './api-errors';

function httpError(status: number, error: unknown): HttpErrorResponse {
  return new HttpErrorResponse({ status, error });
}

describe('toUiError', () => {
  it('reports a network error when the server cannot be reached', () => {
    expect(toUiError(httpError(0, null)).key).toBe('errors.network');
  });

  it('reports a network error when a proxy answers instead of the API', () => {
    expect(toUiError(httpError(502, '<html>Bad Gateway</html>')).key).toBe('errors.network');
    expect(toUiError(httpError(504, null)).key).toBe('errors.network');
  });

  it('keeps the API error when the API itself answers 503', () => {
    expect(toUiError(httpError(503, { code: 'connectors_unavailable', message: 'x' })).key).toBe(
      'errors.api.connectors_unavailable',
    );
  });

  it('translates an API error by its code', () => {
    const error = toUiError(httpError(401, { code: 'invalid_credentials', message: 'x' }));
    expect(error.code).toBe('invalid_credentials');
    expect(error.key).toBe('errors.api.invalid_credentials');
  });

  it('keeps each validation error with its path and arguments', () => {
    const error = toUiError(
      httpError(422, {
        errors: [
          { code: 'invalid_email', path: 'email' },
          { code: 'password_too_short', path: 'password', args: { min: '8' } },
        ],
      }),
    );
    expect(error.code).toBe('validation');
    expect(fieldErrors(error, 'email').map((f) => f.key)).toEqual([
      'errors.validation.invalid_email',
    ]);
    expect(fieldErrors(error, 'password')[0].params).toEqual({ min: '8' });
  });

  it('falls back to an unexpected error for a code outside the contract', () => {
    expect(toUiError(httpError(500, { code: 'not_in_contract', message: 'x' })).key).toBe(
      'errors.unexpected',
    );
    expect(toUiError(new Error('boom')).key).toBe('errors.unexpected');
  });
});

describe('error translations', () => {
  const files = { fr, en } as const;

  for (const [lang, file] of Object.entries(files)) {
    it(`translate every API error code of the contract in ${lang}`, () => {
      const missing = Object.values(ApiErrorCode).filter((code) => !(code in file.errors.api));
      expect(missing).toEqual([]);
    });

    it(`translate every validation error code of the contract in ${lang}`, () => {
      const missing = Object.values(ValidationErrorCode).filter(
        (code) => !(code in file.errors.validation),
      );
      expect(missing).toEqual([]);
    });
  }
});
