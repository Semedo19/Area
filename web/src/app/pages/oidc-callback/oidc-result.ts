import { DOCUMENT } from '@angular/common';
import { inject } from '@angular/core';
import { ResolveFn } from '@angular/router';

/** What the API's callback put in the fragment of the address (contract, ADR 0029). */
export interface OidcResult {
  readonly state: string | null;
  readonly code: string | null;
  readonly error: string | null;
}

/**
 * Reads the fragment from the browser before the router rewrites the address: the router's
 * own fragment is already decoded, and decoding it again would change the code.
 */
export const oidcResultResolver: ResolveFn<OidcResult> = () => {
  const params = new URLSearchParams(inject(DOCUMENT).location.hash.replace(/^#/, ''));
  return { state: params.get('state'), code: params.get('code'), error: params.get('error') };
};
