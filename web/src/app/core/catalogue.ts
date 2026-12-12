import { inject, Injectable, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { About, CatalogueService } from '@api';
import { TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';

type Texts = Readonly<Record<string, string>>;

@Injectable({ providedIn: 'root' })
export class Catalogue {
  private readonly api = inject(CatalogueService);
  private readonly lang = toSignal(inject(TranslocoService).langChanges$, { initialValue: 'fr' });
  private readonly names = signal<ReadonlyMap<string, Texts>>(new Map());
  private loading: Promise<void> | null = null;

  load(): Promise<void> {
    this.loading ??= firstValueFrom(this.api.getAbout())
      .then((about) => this.names.set(indexNames(about)))
      .catch(() => {
        this.loading = null;
      });
    return this.loading;
  }

  name(id: string): string {
    const texts = this.names().get(id);
    return texts?.[this.lang()] ?? texts?.['en'] ?? id;
  }
}

function indexNames(about: About): ReadonlyMap<string, Texts> {
  const names = new Map<string, Texts>();
  for (const service of about.services) {
    names.set(service.id, service.name);
    for (const node of [...service.actions, ...service.reactions]) {
      names.set(node.id, node.name);
    }
  }
  return names;
}
