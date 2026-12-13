import { HttpErrorResponse } from '@angular/common/http';
import { ApiErrorCode, ValidationErrorCode } from '@api';

export interface FieldError {
  readonly path: string;
  readonly key: string;
  readonly params: Readonly<Record<string, string>>;
}

export interface UiError {
  readonly code: ApiErrorCode | 'network' | 'validation' | 'unexpected';
  readonly key: string;
  readonly fields: readonly FieldError[];
}

const API_CODES = new Set<string>(Object.values(ApiErrorCode));
const VALIDATION_CODES = new Set<string>(Object.values(ValidationErrorCode));
const GATEWAY_STATUSES = new Set([502, 503, 504]);

export function toUiError(error: unknown): UiError {
  if (!(error instanceof HttpErrorResponse)) {
    return { code: 'unexpected', key: 'errors.unexpected', fields: [] };
  }
  const body: unknown = error.error;
  if (error.status === 0 || (GATEWAY_STATUSES.has(error.status) && !isApiError(body))) {
    return { code: 'network', key: 'errors.network', fields: [] };
  }
  if (isValidationErrors(body)) {
    return {
      code: 'validation',
      key: 'errors.validationSummary',
      fields: body.errors.map((item) => ({
        path: item.path,
        key: `errors.validation.${item.code}`,
        params: item.args ?? {},
      })),
    };
  }
  if (isApiError(body)) {
    return { code: body.code, key: `errors.api.${body.code}`, fields: [] };
  }
  return { code: 'unexpected', key: 'errors.unexpected', fields: [] };
}

export function fieldErrors(error: UiError | null, path: string): readonly FieldError[] {
  return error?.fields.filter((field) => field.path === path) ?? [];
}

function isApiError(body: unknown): body is { code: ApiErrorCode } {
  return (
    typeof body === 'object' &&
    body !== null &&
    typeof (body as { code?: unknown }).code === 'string' &&
    API_CODES.has((body as { code: string }).code)
  );
}

function isValidationErrors(
  body: unknown,
): body is { errors: { code: string; path: string; args?: Record<string, string> }[] } {
  if (typeof body !== 'object' || body === null) {
    return false;
  }
  const errors = (body as { errors?: unknown }).errors;
  return (
    Array.isArray(errors) &&
    errors.length > 0 &&
    errors.every(
      (item: unknown) =>
        typeof item === 'object' &&
        item !== null &&
        typeof (item as { path?: unknown }).path === 'string' &&
        VALIDATION_CODES.has((item as { code?: unknown }).code as string),
    )
  );
}
