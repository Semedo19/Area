import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { TRANSLOCO_LOADER, TranslocoService, TranslocoTestingModule } from '@jsverse/transloco';
import { map, of, timer } from 'rxjs';
import en from '../../../../public/i18n/en.json';
import fr from '../../../../public/i18n/fr.json';
import { RouterTestingHarness } from '@angular/router/testing';
import { About } from '@api';
import { authInterceptor } from '../../core/auth.interceptor';
import { translocoTesting } from '../../testing';
import { Builder } from './builder';

@Component({ template: '<h1>list</h1>' })
class List {}

const text = (fr: string, en = fr) => ({ fr, en });
const param = (id: string, type: string, name: string) => ({
  id,
  type,
  required: true,
  name: text(name),
  description: text(''),
});

/** The shape of the real catalogue of the MVP. */
const about = {
  schema_version: '1.0',
  languages: ['fr', 'en'],
  services: [
    {
      id: 'discord',
      name: text('Discord'),
      description: text(''),
      subscription: 'oauth2',
      actions: [],
      reactions: [
        {
          id: 'discord.send_message',
          name: text('Envoyer un message'),
          description: text(''),
          deprecated: false,
          params: [param('channel', 'string', 'Salon'), param('text', 'string', 'Texte')],
          outputs: [{ id: 'message_url', type: 'string', optional: false, name: text('Lien') }],
        },
      ],
    },
    {
      id: 'github',
      name: text('GitHub'),
      description: text(''),
      subscription: 'oauth2',
      actions: [
        {
          id: 'github.issue_opened',
          name: text('Nouvelle issue'),
          description: text(''),
          deprecated: false,
          params: [param('repo', 'string', 'Dépôt')],
          outputs: [
            { id: 'title', type: 'string', optional: false, name: text('Titre') },
            { id: 'labels', type: 'string_list', optional: false, name: text('Labels') },
            { id: 'number', type: 'number', optional: false, name: text('Numéro') },
          ],
        },
        {
          id: 'github.old_trigger',
          name: text('Ancien déclencheur'),
          description: text(''),
          deprecated: true,
          params: [],
          outputs: [],
        },
      ],
      reactions: [
        {
          id: 'github.comment_issue',
          name: text('Commenter une issue'),
          description: text(''),
          deprecated: false,
          params: [
            param('repo', 'string', 'Dépôt'),
            param('number', 'number', 'Numéro'),
            param('text', 'string', 'Texte'),
          ],
          outputs: [],
        },
      ],
    },
  ],
  condition_operators: {
    string: [{ id: 'contains', operand: true, name: text('contient'), description: text('') }],
    string_list: [
      { id: 'contains', operand: true, name: text('contient'), description: text('') },
      { id: 'is_empty', operand: false, name: text('est vide'), description: text('') },
    ],
  },
} as unknown as About;

/** Only French is loaded up front; English comes a moment after it is asked for, as over HTTP. */
const lateEnglish = [
  TranslocoTestingModule.forRoot({
    langs: { fr },
    translocoConfig: {
      availableLangs: ['fr', 'en'],
      defaultLang: 'fr',
      reRenderOnLangChange: true,
    },
    preloadLangs: true,
  }),
];
const lateEnglishLoader = {
  provide: TRANSLOCO_LOADER,
  useValue: {
    getTranslation: (lang: string) => (lang === 'en' ? timer(20).pipe(map(() => en)) : of(fr)),
  },
};

describe('Builder page', () => {
  async function open(url = '/workflows/new', i18n: unknown[] = [translocoTesting]) {
    const late = i18n[0] !== translocoTesting;
    TestBed.configureTestingModule({
      imports: i18n as never[],
      providers: [
        ...(late ? [lateEnglishLoader] : []),
        provideRouter([
          { path: 'workflows/new', component: Builder },
          { path: 'workflows/:id/edit', component: Builder },
          { path: 'workflows', component: List },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    const harness = await RouterTestingHarness.create(url);
    const backend = TestBed.inject(HttpTestingController);
    const root = () => harness.routeNativeElement as HTMLElement;
    const settle = async () => {
      for (let i = 0; i < 4; i++) {
        await harness.fixture.whenStable();
        await new Promise((resolve) => setTimeout(resolve));
        harness.detectChanges();
      }
    };
    const field = (id: string) => root().querySelector(`#${id}`) as HTMLInputElement;
    const type = async (id: string, value: string) => {
      field(id).value = value;
      field(id).dispatchEvent(new Event('input'));
      await settle();
    };
    // Types, data and operators are Material lists: open one, then click the option, which
    // opens in an overlay outside the page.
    // The panel of the list just opened: a closed one may still fade out in the overlay.
    const open = async (id: string) => {
      (root().querySelector(`#${id} .mat-mdc-select-trigger`) as HTMLElement).click();
      await settle();
      const panels = document.querySelectorAll('.mat-mdc-select-panel');
      return panels[panels.length - 1];
    };
    const close = async (id: string) => {
      root()
        .querySelector(`#${id}`)
        ?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await settle();
    };
    const choose = async (id: string, value: string) => {
      const panel = await open(id);
      const option = panel?.querySelector(`mat-option[data-value="${CSS.escape(value)}"]`);
      if (!option) {
        await close(id);
        throw new Error(`no choice "${value}" in ${id}`);
      }
      (option as HTMLElement).click();
      await settle();
    };
    const options = async (id: string) => {
      const panel = await open(id);
      const values = [...(panel?.querySelectorAll('mat-option') ?? [])].map((o) =>
        o.getAttribute('data-value'),
      );
      await close(id);
      return values;
    };
    // The headings of the groups of a list, as shown.
    const groups = async (id: string) => {
      const panel = await open(id);
      const labels = [...(panel?.querySelectorAll('.mat-mdc-optgroup-label') ?? [])].map((l) =>
        l.textContent?.trim(),
      );
      await close(id);
      return labels;
    };
    const click = async (label: string) => {
      const button = [...root().querySelectorAll('button')].find(
        (b) => b.textContent?.trim() === label,
      );
      if (!button) {
        throw new Error(`no button "${label}"`);
      }
      button.click();
      await settle();
    };
    const submit = async () => {
      root().querySelector('form')?.dispatchEvent(new Event('submit'));
      await settle();
    };
    return { harness, backend, root, settle, type, choose, options, groups, click, submit };
  }

  async function ready(i18n: unknown[] = [translocoTesting]) {
    const page = await open('/workflows/new', i18n);
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    return page;
  }

  it('offers the types of the catalogue, without the deprecated ones', async () => {
    const page = await ready();
    expect(await page.options('trigger-type')).toEqual(['github.issue_opened']);
    expect(await page.options('node_1-type')).toEqual([
      'discord.send_message',
      'github.comment_issue',
    ]);
  });

  it('creates the MVP workflow: issue, condition on its labels, Discord and a comment', async () => {
    const page = await ready();
    await page.type('workflow-name', 'Issues urgentes');
    await page.choose('trigger-type', 'github.issue_opened');
    await page.type('trigger-repo', 'octo/demo');
    await page.choose('node_1-type', 'discord.send_message');
    await page.type('node_1-channel', '123');
    await page.type('node_1-text', 'Nouvelle issue : {{ trigger.title }}');

    await page.click('Ajouter une condition');
    expect(await page.options('condition-left')).toEqual([
      '{{ trigger.title }}',
      '{{ trigger.labels }}',
      '{{ trigger.number }}',
      '{{ node_1.message_url }}',
    ]);
    await page.choose('condition-left', '{{ trigger.labels }}');
    expect(await page.options('condition-operator')).toEqual(['contains', 'is_empty']);
    await page.choose('condition-operator', 'contains');
    await page.type('condition-right', 'urgent');
    await page.choose('node_3-type', 'github.comment_issue');
    await page.type('node_3-repo', 'octo/demo');
    await page.type('node_3-number', '{{ trigger.number }}');
    await page.type('node_3-text', 'Pris en compte.');

    await page.submit();
    const req = page.backend.expectOne('/api/workflows');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({
      name: 'Issues urgentes',
      trigger: { type: 'github.issue_opened', params: { repo: 'octo/demo' } },
      reactions: [
        {
          id: 'node_1',
          type: 'discord.send_message',
          params: { channel: '123', text: 'Nouvelle issue : {{ trigger.title }}' },
        },
      ],
      condition: {
        id: 'node_2',
        params: { left: '{{ trigger.labels }}', operator: 'contains', right: 'urgent' },
        then_reactions: [
          {
            id: 'node_3',
            type: 'github.comment_issue',
            params: { repo: 'octo/demo', number: '{{ trigger.number }}', text: 'Pris en compte.' },
          },
        ],
        else_reactions: [],
      },
    });
    req.flush({}, { status: 201, statusText: 'Created' });
    await page.settle();
    expect(TestBed.inject(Router).url).toBe('/workflows');
  });

  /** The ids of the reactions of the main chain, in the order sent to the API. */
  async function chainSent(page: Awaited<ReturnType<typeof ready>>): Promise<string[]> {
    await page.type('workflow-name', 'Ordre');
    await page.choose('trigger-type', 'github.issue_opened');
    await page.type('trigger-repo', 'octo/demo');
    for (const id of ['node_1', 'node_2', 'node_3']) {
      if (page.root().querySelector(`#${id}-type`)) {
        await page.choose(`${id}-type`, 'discord.send_message');
        await page.type(`${id}-channel`, '1');
        await page.type(`${id}-text`, id);
      }
    }
    await page.submit();
    const req = page.backend.expectOne('/api/workflows');
    const ids = (req.request.body.reactions as { id: string }[]).map((r) => r.id);
    req.flush({}, { status: 201, statusText: 'Created' });
    await page.settle();
    return ids;
  }

  const button = (root: HTMLElement, id: string) =>
    root.querySelector(`#${id}`) as HTMLButtonElement;

  it('moves a reaction up and down with buttons, keeping the focus on it', async () => {
    const page = await ready();
    await page.click('Ajouter une réaction');
    await page.click('Ajouter une réaction');
    // The first cannot go up, the last cannot go down.
    expect(button(page.root(), 'node_1-up').disabled).toBe(true);
    expect(button(page.root(), 'node_3-down').disabled).toBe(true);

    button(page.root(), 'node_3-up').click();
    await page.settle();
    expect(document.activeElement?.id).toBe('node_3-up');
    expect(page.root().querySelector('[role="status"].moved')?.textContent).toContain(
      'Réaction déplacée : Réaction 2 · node_3',
    );

    button(page.root(), 'node_1-down').click();
    await page.settle();
    expect(await chainSent(page)).toEqual(['node_3', 'node_1', 'node_2']);
  });

  it('keeps the focus on the other button when the moved reaction reaches an end', async () => {
    const page = await ready();
    await page.click('Ajouter une réaction');
    button(page.root(), 'node_2-up').click();
    await page.settle();
    expect(document.activeElement?.id).toBe('node_2-down');
  });

  it('moves a reaction inside its branch only', async () => {
    const page = await ready();
    await page.click('Ajouter une condition');
    await page.click('Ajouter une réaction si vrai');
    expect(button(page.root(), 'node_3-up').disabled).toBe(true);
    button(page.root(), 'node_4-up').click();
    await page.settle();
    const thenIds = [...page.root().querySelectorAll('#then-title ~ * [id$="-type"]')].map((e) =>
      e.id.replace('-type', ''),
    );
    expect(thenIds).toEqual(['node_4', 'node_3']);
  });

  it('reorders a reaction dropped by the mouse', async () => {
    const page = await ready();
    await page.click('Ajouter une réaction');
    await page.click('Ajouter une réaction');
    const list = page.harness.fixture.debugElement.query(
      (e) => e.nativeElement?.id === 'chain-list',
    );
    list.triggerEventHandler('cdkDropListDropped', { previousIndex: 0, currentIndex: 2 });
    await page.settle();
    expect(await chainSent(page)).toEqual(['node_2', 'node_3', 'node_1']);
  });

  it('inserts a key path where the caret was in the last field used, then gives it the focus back', async () => {
    const page = await ready();
    await page.choose('trigger-type', 'github.issue_opened');
    await page.choose('node_1-type', 'discord.send_message');
    await page.type('node_1-text', 'Issue  ouverte');
    const text = page.root().querySelector('#node_1-text') as HTMLInputElement;
    text.focus();
    text.setSelectionRange(6, 6);
    text.dispatchEvent(new Event('blur'));
    await page.settle();
    const insert = page.root().querySelector('#node_1-insert-trigger-title') as HTMLButtonElement;
    // The field is the visible line the button points to, read by screen readers with it.
    const target = page.root().querySelector('#' + insert.getAttribute('aria-describedby'));
    expect(target?.textContent).toContain('Texte');
    insert.click();
    await page.settle();
    expect(text.value).toBe('Issue {{ trigger.title }} ouverte');
    expect(document.activeElement).toBe(text);
    expect(text.selectionStart).toBe('Issue {{ trigger.title }}'.length);
  });

  // The target is never guessed: the first parameter is often an identifier (a channel, a repository).
  it('offers no insertion before a field is used, and says where to start', async () => {
    const page = await ready();
    await page.choose('trigger-type', 'github.issue_opened');
    await page.choose('node_1-type', 'discord.send_message');
    expect(page.root().querySelector('[id^="node_1-insert-"]')).toBeNull();
    expect(page.root().textContent).toContain("Placez-vous d'abord dans un paramètre");
  });

  it('shows the field the data go into, to everyone', async () => {
    const page = await ready();
    await page.choose('trigger-type', 'github.issue_opened');
    await page.choose('node_1-type', 'discord.send_message');
    (page.root().querySelector('#node_1-text') as HTMLInputElement).dispatchEvent(
      new Event('blur'),
    );
    await page.settle();
    const target = page.root().querySelector('#node_1-target');
    expect(target?.textContent?.replace(/\s+/g, ' ').trim()).toBe(
      "Les données s'insèrent dans : Texte",
    );
    expect(target?.classList.contains('visually-hidden')).toBe(false);
  });

  // A number parameter takes a lone key path of type number (contract): nothing around it.
  it('replaces a number parameter with a number key path, and offers only those', async () => {
    const page = await ready();
    await page.choose('trigger-type', 'github.issue_opened');
    await page.choose('node_1-type', 'github.comment_issue');
    await page.type('node_1-number', '12');
    const number = page.root().querySelector('#node_1-number') as HTMLInputElement;
    number.setSelectionRange(2, 2);
    number.dispatchEvent(new Event('blur'));
    await page.settle();
    expect(page.root().querySelector('#node_1-insert-trigger-title')).toBeNull();
    (page.root().querySelector('#node_1-insert-trigger-number') as HTMLButtonElement).click();
    await page.settle();
    expect(number.value).toBe('{{ trigger.number }}');
  });

  it('checks the form before calling the API', async () => {
    const page = await ready();
    await page.submit();
    page.backend.expectNone('/api/workflows');
    const summary = page.root().querySelector('[role="alert"]')?.textContent ?? '';
    expect(summary).toContain('Nom du workflow : Ce champ est obligatoire.');
    expect(summary).toContain('Réaction 1 · node_1 : Type : Ce champ est obligatoire.');
  });

  it('puts each error of the server under its field, and names the node in the summary', async () => {
    const page = await ready();
    await page.type('workflow-name', 'Demo');
    await page.choose('trigger-type', 'github.issue_opened');
    await page.type('trigger-repo', 'octo/demo');
    await page.choose('node_1-type', 'discord.send_message');
    await page.type('node_1-channel', '123');
    await page.type('node_1-text', '{{ node_9.x }}');
    await page.submit();
    page.backend.expectOne('/api/workflows').flush(
      {
        errors: [{ code: 'unknown_node', path: 'node_1.params.text', args: { ref: 'node_9.x' } }],
      },
      { status: 422, statusText: 'Unprocessable Entity' },
    );
    await page.settle();
    const summary = page.root().querySelector('[role="alert"]')?.textContent ?? '';
    expect(summary).toContain('Réaction 1 · node_1 :');
    expect(summary).toContain('node_9.x');
    const error = page.root().querySelector('#node_1-text')?.closest('mat-form-field');
    expect(error?.textContent).toContain('node_9.x');
    expect(TestBed.inject(Router).url).toBe('/workflows/new');
  });

  async function demo() {
    const page = await ready();
    await page.type('workflow-name', 'Demo');
    await page.choose('trigger-type', 'github.issue_opened');
    await page.type('trigger-repo', 'octo/demo');
    await page.choose('node_1-type', 'discord.send_message');
    await page.type('node_1-channel', '123');
    await page.type('node_1-text', 'Salut');
    return page;
  }

  const unprocessable = { status: 422, statusText: 'Unprocessable Entity' };

  it('sends again after an error of the server, even if its field did not change', async () => {
    const page = await demo();
    await page.submit();
    page.backend.expectOne('/api/workflows').flush(
      {
        errors: [{ code: 'unknown_key', path: 'node_1.params.text', args: { ref: 'trigger.x' } }],
      },
      unprocessable,
    );
    await page.settle();
    await page.submit();
    page.backend.expectOne('/api/workflows').flush({}, { status: 201, statusText: 'Created' });
    await page.settle();
    expect(TestBed.inject(Router).url).toBe('/workflows');
  });

  it('shows the reason the server gives for a refused value', async () => {
    const page = await demo();
    await page.submit();
    page.backend.expectOne('/api/workflows').flush(
      {
        errors: [
          {
            code: 'invalid_param_value',
            path: 'trigger.params.repo',
            args: { reason: 'expected owner/repo' },
          },
        ],
      },
      unprocessable,
    );
    await page.settle();
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
      'Déclencheur : Valeur refusée : expected owner/repo',
    );
  });

  it('clears the comparison when the node it reads is removed', async () => {
    const page = await demo();
    await page.click('Ajouter une condition');
    await page.click('Ajouter une réaction');
    await page.choose('node_4-type', 'discord.send_message');
    await page.choose('condition-left', '{{ node_4.message_url }}');
    await page.choose('condition-operator', 'contains');
    await page.click('Retirer : Réaction 2 · node_4');
    // The select shows nothing either way: what matters is what would be sent.
    await page.submit();
    page.backend.expectNone('/api/workflows');
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
      'Condition : Donnée comparée : Ce champ est obligatoire.',
    );
  });

  it('asks for the value when the operator takes one', async () => {
    const page = await demo();
    await page.click('Ajouter une condition');
    await page.choose('condition-left', '{{ trigger.title }}');
    await page.choose('condition-operator', 'contains');
    await page.choose('node_3-type', 'discord.send_message');
    await page.type('node_3-channel', '1');
    await page.type('node_3-text', 'x');
    await page.submit();
    page.backend.expectNone('/api/workflows');
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
      'Condition : Valeur : Ce champ est obligatoire.',
    );
  });

  it('counts the name in characters, as the server does', async () => {
    const page = await demo();
    await page.type('workflow-name', '😀'.repeat(101));
    await page.submit();
    page.backend.expectNone('/api/workflows');
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain('au plus 100');
    await page.type('workflow-name', '😀'.repeat(100));
    await page.submit();
    page.backend.expectOne('/api/workflows').flush({}, { status: 201, statusText: 'Created' });
  });

  it('names the groups of the compared data in the language just chosen', async () => {
    const page = await ready([lateEnglish]);
    await page.choose('trigger-type', 'github.issue_opened');
    await page.choose('node_1-type', 'discord.send_message');
    await page.click('Ajouter une condition');
    expect(await page.groups('condition-left')).toEqual([
      'Déclencheur',
      'node_1 · Envoyer un message',
    ]);

    TestBed.inject(TranslocoService).setActiveLang('en');
    await new Promise((resolve) => setTimeout(resolve, 50));
    await page.settle();

    expect((await page.groups('condition-left'))[0]).toBe('Trigger');
  });

  it('asks before removing a condition that has reactions in its branches', async () => {
    const page = await demo();
    await page.click('Ajouter une condition');
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    await page.click('Retirer la condition');
    expect(confirm).toHaveBeenCalled();
    expect(page.root().querySelector('#condition-left')).not.toBeNull();
    confirm.mockReturnValue(true);
    await page.click('Retirer la condition');
    expect(page.root().querySelector('#condition-left')).toBeNull();
    confirm.mockRestore();
  });

  it('never reuses the id of a removed node', async () => {
    const page = await ready();
    await page.click('Ajouter une réaction');
    expect(page.root().querySelector('#node_2-type')).not.toBeNull();
    await page.click('Retirer : Réaction 2 · node_2');
    await page.click('Ajouter une réaction');
    expect(page.root().querySelector('#node_2-type')).toBeNull();
    expect(page.root().querySelector('#node_3-type')).not.toBeNull();
  });

  it('says when the catalogue cannot be read, and tries again', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(
      { code: 'connectors_unavailable', message: 'x' },
      {
        status: 503,
        statusText: 'Service Unavailable',
      },
    );
    await page.settle();
    expect(page.root().textContent).toContain('La liste des services est indisponible');
    await page.click('Réessayer');
    page.backend.expectOne('/api/about.json').flush(about);
    await page.settle();
    expect(page.root().querySelector('#trigger-type')).not.toBeNull();
  });

  describe('editing a workflow', () => {
    afterEach(() => vi.restoreAllMocks());

    const stored = {
      id: 'w1',
      version: 3,
      name: 'Issues urgentes',
      active: false,
      paused: false,
      pause_policy: 'process',
      next_node_seq: 5,
      created_at: '2026-12-14T10:00:00Z',
      updated_at: '2026-12-14T10:00:00Z',
      trigger: { type: 'github.issue_opened', params: { repo: 'octo/demo' } },
      reactions: [
        { id: 'node_1', type: 'discord.send_message', params: { channel: '123', text: 'Salut' } },
      ],
      condition: {
        id: 'node_2',
        params: { left: '{{ trigger.labels }}', operator: 'contains', right: 'urgent' },
        then_reactions: [
          {
            id: 'node_4',
            type: 'github.comment_issue',
            params: { repo: 'octo/demo', number: '{{ trigger.number }}', text: 'Ok' },
          },
        ],
        else_reactions: [],
      },
    };

    async function edit(workflow: object = stored) {
      const page = await open('/workflows/w1/edit');
      page.backend.expectOne('/api/about.json').flush(about);
      await page.settle();
      page.backend.expectOne('/api/workflows/w1').flush(workflow);
      await page.settle();
      return page;
    }

    // The value of a text field, by its id.
    const value = (root: HTMLElement, id: string) =>
      (root.querySelector(`#${id}`) as HTMLInputElement).value;
    // A Material list shows the name of its choice, not its value.
    const shown = (root: HTMLElement, id: string) =>
      root.querySelector(`#${id} .mat-mdc-select-value-text`)?.textContent?.trim();

    it('fills the builder with the stored workflow, keeping the ids of its nodes', async () => {
      const page = await edit();
      expect(page.root().querySelector('h1')?.textContent).toContain('Modifier le workflow');
      expect(value(page.root(), 'workflow-name')).toBe('Issues urgentes');
      expect(value(page.root(), 'trigger-repo')).toBe('octo/demo');
      expect(value(page.root(), 'node_1-text')).toBe('Salut');
      expect(shown(page.root(), 'condition-left')).toBe('Labels');
      expect(value(page.root(), 'condition-right')).toBe('urgent');
      expect(value(page.root(), 'node_4-number')).toBe('{{ trigger.number }}');
    });

    it('saves with PUT and the version read, and numbers a new node from next_node_seq', async () => {
      const page = await edit();
      await page.type('node_1-text', 'Bonjour');
      await page.click('Ajouter une réaction');
      await page.choose('node_5-type', 'discord.send_message');
      await page.type('node_5-channel', '456');
      await page.type('node_5-text', 'Encore');
      await page.submit();
      const req = page.backend.expectOne('/api/workflows/w1');
      expect(req.request.method).toBe('PUT');
      expect(req.request.body.version).toBe(3);
      expect(req.request.body.reactions.map((r: { id: string }) => r.id)).toEqual([
        'node_1',
        'node_5',
      ]);
      expect(req.request.body.reactions[0].params.text).toBe('Bonjour');
      expect(req.request.body.condition.then_reactions[0].id).toBe('node_4');
      req.flush(stored);
      await page.settle();
      expect(TestBed.inject(Router).url).toBe('/workflows');
    });

    it('does not let an active workflow be saved, and offers to turn it off', async () => {
      const page = await edit({ ...stored, active: true });
      expect(page.root().textContent).toContain('Ce workflow est actif');
      const save = () =>
        [...page.root().querySelectorAll('button')].find((b) =>
          b.textContent?.includes('Enregistrer'),
        );
      expect(save()?.disabled).toBe(true);
      await page.click('Désactiver le workflow');
      const off = page.backend.expectOne('/api/workflows/w1/deactivate');
      expect(off.request.method).toBe('POST');
      off.flush({ ...stored, active: false });
      await page.settle();
      page.backend.expectOne('/api/workflows/w1').flush({ ...stored, active: false });
      await page.settle();
      expect(page.root().textContent).toContain('le workflow reste désactivé');
      expect(save()?.disabled).toBe(false);
    });

    it('puts an error of the server under the field of a node found by its id', async () => {
      const page = await edit();
      await page.submit();
      page.backend.expectOne('/api/workflows/w1').flush(
        {
          errors: [
            { code: 'invalid_param_value', path: 'node_4.params.repo', args: { reason: 'bad' } },
          ],
        },
        unprocessable,
      );
      await page.settle();
      const field = page.root().querySelector('#node_4-repo')?.closest('mat-form-field');
      expect(field?.textContent).toContain('Valeur refusée : bad');
      expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
        'Si vrai · réaction 1 · node_4 : Valeur refusée : bad',
      );
    });

    it('says when a run of the workflow is not finished', async () => {
      const page = await edit();
      await page.submit();
      page.backend
        .expectOne('/api/workflows/w1')
        .flush(
          { code: 'workflow_has_running_runs', message: 'x' },
          { status: 409, statusText: 'Conflict' },
        );
      await page.settle();
      expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
        "Une exécution de ce workflow n'est pas terminée.",
      );
    });

    it('offers to reload a workflow changed elsewhere since it was read', async () => {
      const page = await edit();
      await page.submit();
      page.backend
        .expectOne('/api/workflows/w1')
        .flush(
          { code: 'workflow_modified', message: 'x' },
          { status: 409, statusText: 'Conflict' },
        );
      await page.settle();
      expect(page.root().textContent).toContain('Le workflow a changé entre-temps.');
      await page.click('Recharger le workflow (vos changements non enregistrés seront perdus)');
      page.backend.expectOne('/api/workflows/w1').flush({ ...stored, version: 4, name: 'Neuf' });
      await page.settle();
      expect(value(page.root(), 'workflow-name')).toBe('Neuf');
    });

    it('says when the workflow does not exist', async () => {
      const page = await open('/workflows/w1/edit');
      page.backend.expectOne('/api/about.json').flush(about);
      await page.settle();
      page.backend
        .expectOne('/api/workflows/w1')
        .flush({ code: 'not_found', message: 'x' }, { status: 404, statusText: 'Not Found' });
      await page.settle();
      expect(page.root().querySelector('[role="alert"]')?.textContent).toContain('introuvable');
    });
  });
});
