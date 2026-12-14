import { DOCUMENT } from '@angular/common';
import { inject } from '@angular/core';
import { ResolveFn } from '@angular/router';

/** What the API's callback put in the fragment of the address (ADR 0016). */
export interface LinkResult {
  readonly service: string;
  readonly state: string | null;
  readonly code: string | null;
  readonly error: string | null;
}

/**
 * Splits a raw fragment, still encoded, as the server wrote it with url.Values.Encode().
 * It is decoded once here: a code holding `+`, `&`, `=` or `%` stays intact.
 */
export function readLinkResult(rawHash: string): LinkResult {
  const params = new URLSearchParams(rawHash.replace(/^#/, ''));
  return {
    service: params.get('service') ?? '',
    state: params.get('state'),
    code: params.get('code'),
    error: params.get('error'),
  };
}

/**
 * Reads the fragment from the browser before the router rewrites the address: the
 * router's own fragment is already decoded, and decoding it again would change the code.
 */
export const linkResultResolver: ResolveFn<LinkResult> = () =>
  readLinkResult(inject(DOCUMENT).location.hash);
