import { Component, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { filter } from 'rxjs';
import { TranslocoPipe } from '@jsverse/transloco';
import { SessionService } from './core/session';
import { LanguageSwitcher } from './shared/language-switcher/language-switcher';

@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, TranslocoPipe, LanguageSwitcher],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {
  protected readonly session = inject(SessionService);
  private readonly router = inject(Router);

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
