import { computed, inject, Injectable, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { About, AboutNodeType, AboutService, CatalogueService, ConditionOperator } from '@api';
import { TranslocoService } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';

type Texts = Readonly<Record<string, string>>;

@Injectable({ providedIn: 'root' })
export class Catalogue {
  private readonly api = inject(CatalogueService);
  private readonly lang = toSignal(inject(TranslocoService).langChanges$, { requireSync: true });
  private readonly about = signal<About | null>(null);
  private readonly names = computed(() => indexNames(this.about()));
  private loading: Promise<boolean> | null = null;

  /** The services of the catalogue, empty until it is loaded. */
  readonly services = computed<readonly AboutService[]>(() => this.about()?.services ?? []);
  private readonly nodeTypes = computed(() => indexNodeTypes(this.about()));

  /** The declaration of an Action or a REAction, if the catalogue has it. */
  nodeType(id: string): AboutNodeType | undefined {
    return this.nodeTypes().get(id);
  }

  /** The operators a condition may apply to a key of this type. */
  operators(type: string): readonly ConditionOperator[] {
    return this.about()?.condition_operators[type] ?? [];
  }

  /** Loads the catalogue once; resolves to false when it could not be read. */
  load(): Promise<boolean> {
    this.loading ??= firstValueFrom(this.api.getAbout())
      .then((about) => {
        this.about.set(about);
        return true;
      })
      .catch(() => {
        this.loading = null;
        return false;
      });
    return this.loading;
  }

  /** The name of a service or node type, or its id when the catalogue does not know it. */
  name(id: string): string {
    const texts = this.names().get(id);
    return (texts && this.text(texts)) || id;
  }

  /** A text of the catalogue in the current language, else in English. */
  text(texts: Texts): string {
    return texts[this.lang()] ?? texts['en'] ?? '';
  }
}

function indexNames(about: About | null): ReadonlyMap<string, Texts> {
  const names = new Map<string, Texts>();
  for (const service of about?.services ?? []) {
    names.set(service.id, service.name);
    for (const node of [...service.actions, ...service.reactions]) {
      names.set(node.id, node.name);
    }
  }
  return names;
}

function indexNodeTypes(about: About | null): ReadonlyMap<string, AboutNodeType> {
  const types = new Map<string, AboutNodeType>();
  for (const service of about?.services ?? []) {
    for (const node of [...service.actions, ...service.reactions]) {
      types.set(node.id, node);
    }
  }
  return types;
}
