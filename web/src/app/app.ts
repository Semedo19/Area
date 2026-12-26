import { BreakpointObserver } from '@angular/cdk/layout';
import { Component, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { MatButtonModule } from '@angular/material/button';
import { MatMenuModule } from '@angular/material/menu';
import { NavigationEnd, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { TranslocoPipe } from '@jsverse/transloco';
import { filter, map } from 'rxjs';
import { SessionService } from './core/session';
import { LanguageSwitcher } from './shared/language-switcher/language-switcher';
import { Logo } from './shared/logo/logo';

const NARROW = '(max-width: 640px)';

@Component({
  selector: 'app-root',
  imports: [
    RouterOutlet,
    RouterLink,
    RouterLinkActive,
    TranslocoPipe,
    MatButtonModule,
    MatMenuModule,
    LanguageSwitcher,
    Logo,
  ],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {
  protected readonly session = inject(SessionService);
  private readonly router = inject(Router);
  protected readonly narrow = toSignal(
    inject(BreakpointObserver)
      .observe(NARROW)
      .pipe(map((state) => state.matches)),
    { initialValue: false },
  );

  constructor() {
    this.session.refresh().catch(() => undefined);
    this.router.events
      .pipe(
        filter((event) => event instanceof NavigationEnd),
        takeUntilDestroyed(),
      )
      .subscribe(() => this.logoutFailed.set(false));
  }

  protected readonly logoutFailed = signal(false);

  /** The first letter of the e-mail, for the profile bubble. */
  protected initial(email: string): string {
    return [...email][0]?.toUpperCase() ?? '?';
  }

  protected async logout(): Promise<void> {
    this.logoutFailed.set(false);
    try {
      await this.session.logout();
    } catch {
      this.logoutFailed.set(true);
      return;
    }
    await this.router.navigateByUrl('/');
  }
}
