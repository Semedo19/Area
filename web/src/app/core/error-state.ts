import { Injectable } from '@angular/core';
import { AbstractControl } from '@angular/forms';
import { ErrorStateMatcher } from '@angular/material/core';

/**
 * Shows a field error once the field is touched, not after the form is sent, so
 * that a password cleared after a failed login does not say "required".
 * Consequence for every form: call markAllAsTouched() on submit, or an empty
 * field never touched shows no error.
 */
@Injectable()
export class TouchedErrorStateMatcher implements ErrorStateMatcher {
  isErrorState(control: AbstractControl | null): boolean {
    return !!control && control.invalid && control.touched;
  }
}
