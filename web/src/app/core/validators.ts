import { AbstractControl, ValidationErrors, ValidatorFn } from '@angular/forms';

/**
 * Length in Unicode code points, as the contract and the server count it:
 * Validators.minLength counts UTF-16 units, so one emoji would count twice.
 */
export function codePointLength(min: number, max: number): ValidatorFn {
  return (control: AbstractControl): ValidationErrors | null => {
    const value = typeof control.value === 'string' ? control.value : '';
    if (value === '') {
      return null;
    }
    const length = [...value].length;
    if (length < min) {
      return { minlength: { requiredLength: min, actualLength: length } };
    }
    if (length > max) {
      return { maxlength: { requiredLength: max, actualLength: length } };
    }
    return null;
  };
}
