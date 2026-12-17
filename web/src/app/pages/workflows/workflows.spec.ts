import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { TranslocoService } from '@jsverse/transloco';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { About, Workflow } from '@api';
import { authInterceptor } from '../../core/auth.interceptor';
import { translocoTesting } from '../../testing';
import { Workflows } from './workflows';

function workflow(overrides: Partial<Workflow> = {}): Workflow {
  return {
    id: 'w1',
    version: 1,
    name: 'Issue vers Discord',
    active: false,
    paused: false,
    pause_policy: 'process',
    next_node_seq: 3,
    trigger: { type: 'github.issue_opened', params: {} },
    reactions: [
      { id: 'node_1', type: 'discord.send_message', params: {} },
      { id: 'node_2', type: 'github.add_comment', params: {} },
    ],
    created_at: '2026-12-01T10:00:00Z',
    updated_at: '2026-12-01T10:00:00Z',
    ...overrides,
  } as Workflow;
}

const about = {
  schema_version: '1.0',
  languages: ['fr', 'en'],
  services: [
    {
      id: 'github',
      name: { fr: 'GitHub', en: 'GitHub' },
      description: { fr: '', en: '' },
      subscription: 'oauth2',
      actions: [
        {
          id: 'github.issue_opened',
          name: { fr: 'Nouvelle issue', en: 'New issue' },
          description: { fr: '', en: '' },
        },
      ],
      reactions: [],
    },
  ],
  condition_operators: {},
} as unknown as About;

describe('Workflows page', () => {
  async function open() {
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([{ path: 'workflows', component: Workflows }]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    const harness = await RouterTestingHarness.create('/workflows');
    const backend = TestBed.inject(HttpTestingController);
    const root = () => harness.routeNativeElement as HTMLElement;
    const settle = async () => {
      await harness.fixture.whenStable();
      harness.detectChanges();
    };
    return { harness, backend, root, settle };
  }

  it('lists the workflows with the translated name of their trigger', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    const text = page.root().textContent ?? '';
    expect(text).toContain('Issue vers Discord');
    expect(text).toContain('Déclencheur : Nouvelle issue');
    expect(text).toContain('2 réactions');
    const toggle = page.root().querySelector('[role="switch"]');
    expect(toggle?.getAttribute('aria-checked')).toBe('false');
    // Named by the workflow, not by its state, which aria-checked already gives.
    const name = page.root().querySelector('#' + toggle?.getAttribute('aria-labelledby'));
    expect(name?.textContent).toBe('Issue vers Discord');
  });

  it('writes one reaction in the singular, and each branch of a condition apart', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([
      workflow({
        reactions: [{ id: 'node_1', type: 'discord.send_message', params: {} }],
        condition: {
          id: 'node_2',
          params: { left: '{{ trigger.title }}', operator: 'contains', right: 'bug' },
          then_reactions: [{ id: 'node_3', type: 'discord.send_message', params: {} }],
          else_reactions: [],
        },
      } as Partial<Workflow>),
    ]);
    await page.settle();
    const text = page.root().textContent ?? '';
    expect(text).toMatch(/1 réaction\s+·/);
    expect(text).toContain('avec une condition (1 si vrai, 0 sinon)');
  });

  it('asks the catalogue again on retry when it failed before', async () => {
    const page = await open();
    page.backend
      .expectOne('/api/about.json')
      .flush({ code: 'internal_error', message: 'x' }, { status: 500, statusText: 'Error' });
    page.backend
      .expectOne('/api/workflows')
      .flush({ code: 'internal_error', message: 'x' }, { status: 500, statusText: 'Error' });
    await page.settle();
    (page.root().querySelector('[role="alert"] button') as HTMLButtonElement).click();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    expect(page.root().textContent).toContain('Déclencheur : Nouvelle issue');
  });

  it('falls back to the type id when the catalogue does not answer', async () => {
    const page = await open();
    page.backend
      .expectOne('/api/about.json')
      .flush({ code: 'internal_error', message: 'x' }, { status: 500, statusText: 'Error' });
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    expect(page.root().textContent).toContain('Déclencheur : github.issue_opened');
  });

  it('explains that there is no workflow yet', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([]);
    await page.settle();
    expect(page.root().textContent).toContain("Vous n'avez pas encore de workflow.");
  });

  it('offers to try again when the list cannot be loaded', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend
      .expectOne('/api/workflows')
      .flush({ code: 'internal_error', message: 'x' }, { status: 500, statusText: 'Error' });
    await page.settle();
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain(
      'Le serveur a rencontré une erreur.',
    );
    (page.root().querySelector('[role="alert"] button') as HTMLButtonElement).click();
    page.backend.expectNone('/api/about.json');
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    expect(page.root().textContent).toContain('Issue vers Discord');
  });

  it('turns a workflow on and shows the state returned by the API', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    (page.root().querySelector('[role="switch"]') as HTMLButtonElement).click();
    const req = page.backend.expectOne('/api/workflows/w1/activate');
    expect(req.request.method).toBe('POST');
    req.flush(workflow({ active: true }));
    await page.settle();
    expect(page.root().querySelector('[role="switch"]')?.getAttribute('aria-checked')).toBe('true');
    expect(page.root().textContent).toContain('Activé');
    expect(page.root().querySelector('.form-error')).toBeNull();
  });

  it('turns an active workflow off', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow({ active: true })]);
    await page.settle();
    (page.root().querySelector('[role="switch"]') as HTMLButtonElement).click();
    const req = page.backend.expectOne('/api/workflows/w1/deactivate');
    expect(req.request.method).toBe('POST');
    req.flush(workflow({ active: false }));
    await page.settle();
    expect(page.root().querySelector('[role="switch"]')?.getAttribute('aria-checked')).toBe(
      'false',
    );
    expect(page.root().querySelector('.form-error')).toBeNull();
  });

  it('keeps a workflow off and names the service to link when activation is refused', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    (page.root().querySelector('[role="switch"]') as HTMLButtonElement).click();
    page.backend
      .expectOne('/api/workflows/w1/activate')
      .flush(
        { errors: [{ code: 'service_not_linked', path: 'trigger', args: { service: 'github' } }] },
        { status: 422, statusText: 'Unprocessable Entity' },
      );
    await page.settle();
    expect(page.root().querySelector('[role="switch"]')?.getAttribute('aria-checked')).toBe(
      'false',
    );
    expect(page.root().textContent).toContain("Reliez d'abord le service GitHub.");
  });

  it('names the service to link in the language chosen after the error', async () => {
    const page = await open();
    const named = structuredClone(about) as About;
    named.services[0].name = { fr: 'GitHub FR', en: 'GitHub EN' };
    page.backend.expectOne('/api/about.json').flush(named);
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    (page.root().querySelector('[role="switch"]') as HTMLButtonElement).click();
    page.backend
      .expectOne('/api/workflows/w1/activate')
      .flush(
        { errors: [{ code: 'service_not_linked', path: 'trigger', args: { service: 'github' } }] },
        { status: 422, statusText: 'Unprocessable Entity' },
      );
    await page.settle();
    expect(page.root().textContent).toContain('GitHub FR');
    TestBed.inject(TranslocoService).setActiveLang('en');
    await page.settle();
    expect(page.root().textContent).toContain('GitHub EN');
    expect(page.root().textContent).not.toContain('GitHub FR');
  });

  it('names each service to link only once when several nodes use it', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    (page.root().querySelector('[role="switch"]') as HTMLButtonElement).click();
    page.backend.expectOne('/api/workflows/w1/activate').flush(
      {
        errors: [
          { code: 'service_not_linked', path: 'trigger.type', args: { service: 'github' } },
          { code: 'service_not_linked', path: 'node_1.type', args: { service: 'github' } },
          { code: 'service_not_linked', path: 'node_2.type', args: { service: 'discord' } },
        ],
      },
      { status: 422, statusText: 'Unprocessable Entity' },
    );
    await page.settle();
    const text = page.root().textContent ?? '';
    expect(text.split("Reliez d'abord le service GitHub.").length - 1).toBe(1);
    expect(text).toContain("Reliez d'abord le service discord.");
  });

  it('says when an active workflow is paused', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow({ active: true, paused: true })]);
    await page.settle();
    expect(page.root().textContent).toContain('En pause : un service utilisé est à reconnecter.');
  });

  it('warns before activation that a workflow will stay paused', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow({ active: false, paused: true })]);
    await page.settle();
    expect(page.root().textContent).toContain('ce workflow restera en pause une fois activé');
  });

  it('drops a workflow deleted elsewhere when it is turned on, and says so', async () => {
    const page = await open();
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/workflows').flush([workflow()]);
    await page.settle();
    (page.root().querySelector('[role="switch"]') as HTMLButtonElement).click();
    page.backend
      .expectOne('/api/workflows/w1/activate')
      .flush({ code: 'not_found', message: 'x' }, { status: 404, statusText: 'Not Found' });
    await page.settle();
    expect(page.root().querySelector('mat-card h2')).toBeNull();
    expect(page.root().querySelector('[role="status"].visually-hidden')?.textContent).toContain(
      "« Issue vers Discord » n'existe plus : il a été supprimé ailleurs.",
    );
    // The switch that had the focus is gone with its card: the title takes it.
    expect(document.activeElement?.tagName).toBe('H1');
  });

  describe('deleting', () => {
    afterEach(() => vi.restoreAllMocks());

    async function listed() {
      const page = await open();
      page.backend.expectOne('/api/about.json').flush(about);
      page.backend.expectOne('/api/workflows').flush([workflow()]);
      await page.settle();
      return page;
    }

    const button = (root: HTMLElement, label: string) =>
      [...root.querySelectorAll('button, a')].find((b) =>
        b.textContent?.replace(/\s+/g, ' ').trim().startsWith(label),
      ) as HTMLElement;

    it('links each workflow to its edit page, named for screen readers', async () => {
      const page = await listed();
      const edit = button(page.root(), 'Modifier');
      expect(edit.getAttribute('href')).toBe('/workflows/w1/edit');
      expect(edit.textContent).toContain('Issue vers Discord');
    });

    it('deletes a workflow once the user confirms, then drops it from the list', async () => {
      const page = await listed();
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      button(page.root(), 'Supprimer').click();
      const req = page.backend.expectOne('/api/workflows/w1');
      expect(req.request.method).toBe('DELETE');
      req.flush(null, { status: 204, statusText: 'No Content' });
      await page.settle();
      expect(page.root().querySelector('mat-card h2')).toBeNull();
      expect(page.root().querySelector('[role="status"].visually-hidden')?.textContent).toContain(
        '« Issue vers Discord » a été supprimé.',
      );
      // The button that had the focus is gone with its card: the title takes it.
      expect(document.activeElement?.tagName).toBe('H1');
      expect(confirm).toHaveBeenCalled();
    });

    it('drops the card when the workflow was already deleted elsewhere', async () => {
      const page = await listed();
      vi.spyOn(window, 'confirm').mockReturnValue(true);
      button(page.root(), 'Supprimer').click();
      page.backend
        .expectOne('/api/workflows/w1')
        .flush({ code: 'not_found', message: 'x' }, { status: 404, statusText: 'Not Found' });
      await page.settle();
      expect(page.root().querySelector('mat-card h2')).toBeNull();
      expect(page.root().querySelector('.form-error')).toBeNull();
    });

    it('does nothing when the user does not confirm', async () => {
      const page = await listed();
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
      button(page.root(), 'Supprimer').click();
      expect(confirm).toHaveBeenCalled();
      page.backend.expectNone('/api/workflows/w1');
    });

    it('explains why the server refused to delete', async () => {
      const page = await listed();
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      button(page.root(), 'Supprimer').click();
      page.backend
        .expectOne('/api/workflows/w1')
        .flush({ code: 'workflow_active', message: 'x' }, { status: 409, statusText: 'Conflict' });
      await page.settle();
      expect(page.root().textContent).toContain('Issue vers Discord');
      expect(page.root().querySelector('.form-error')?.textContent?.trim()).toBe(
        "Désactivez d'abord le workflow pour le supprimer.",
      );
      expect(confirm).toHaveBeenCalled();
    });
  });
});
