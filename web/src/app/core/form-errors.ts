import { AbstractControl, FormGroup } from '@angular/forms';
import { UiError } from './api-errors';

export interface Message {
  readonly key: string;
  readonly params: Readonly<Record<string, string>>;
}

export const PASSWORD_LIMITS = { min: '8', max: '128' } as const;

export function messages(control: AbstractControl): readonly Message[] {
  const errors = control.errors;
  if (!errors) {
    return [];
  }
  if (errors['required']) {
    return [{ key: 'errors.required', params: {} }];
  }
  if (errors['minlength']) {
    return [{ key: 'errors.validation.password_too_short', params: PASSWORD_LIMITS }];
  }
  if (errors['maxlength']) {
    return [{ key: 'errors.validation.password_too_long', params: PASSWORD_LIMITS }];
  }
  if (errors['message']) {
    return [errors['message'] as Message];
  }
  return (errors['server'] as readonly Message[] | undefined) ?? [];
}

export function applyServerErrors(form: FormGroup, error: UiError): void {
  const byField = new Map<string, Message[]>();
  for (const field of error.fields) {
    byField.set(field.path, [...(byField.get(field.path) ?? []), field]);
  }
  if (error.code === 'email_already_registered') {
    byField.set('email', [{ key: 'errors.api.email_already_registered', params: {} }]);
  }
  for (const [path, list] of byField) {
    const control = form.get(path);
    control?.setErrors({ server: list });
    control?.markAsTouched();
  }
}
