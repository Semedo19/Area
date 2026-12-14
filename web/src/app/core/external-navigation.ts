import { DOCUMENT } from '@angular/common';
import { inject, Injectable } from '@angular/core';

/** Leaves the application for another site, such as an OAuth2 consent page. */
@Injectable({ providedIn: 'root' })
export class ExternalNavigation {
  private readonly document = inject(DOCUMENT);

  /** Opens url in this tab; refuses anything but an https address. */
  go(url: string): boolean {
    let target: URL;
    try {
      target = new URL(url);
    } catch {
      return false;
    }
    // The consent pages of the services are all served over https.
    if (target.protocol !== 'https:') {
      return false;
    }
    this.document.location.assign(target.href);
    return true;
  }
}
