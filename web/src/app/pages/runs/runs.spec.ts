import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { About, Run, RunStatus, RunSummary, StepErrorCode, StepStatus } from '@api';
import { TranslocoService } from '@jsverse/transloco';
import en from '../../../../public/i18n/en.json';
import fr from '../../../../public/i18n/fr.json';
import { authInterceptor } from '../../core/auth.interceptor';
import { translocoTesting } from '../../testing';
import { Target } from '../../testing-pages';
import { RunDetail } from './run-detail';
import { formatDate, formatValue, publishedValues } from './run-format';
import { WorkflowRuns } from './workflow-runs';

const about = {
  schema_version: '1.0',
  languages: ['fr', 'en'],
  services: [
    {
      id: 'github',
      name: { fr: 'GitHub', en: 'GitHub' },
      actions: [
        {
          id: 'github.issue_opened',
          name: { fr: 'Nouvelle issue', en: 'New issue' },
          outputs: [
            { id: 'title', type: 'string', optional: false, name: { fr: 'Titre', en: 'Title' } },
            { id: 'labels', type: 'string_list', optional: false, name: { fr: 'Labels' } },
            { id: 'body', type: 'string', optional: true, name: { fr: 'Description' } },
          ],
        },
      ],
      reactions: [
        { id: 'github.comment_issue', name: { fr: 'Commenter', en: 'Comment' }, outputs: [] },
      ],
    },
    {
      id: 'discord',
      name: { fr: 'Discord', en: 'Discord' },
      actions: [],
      reactions: [{ id: 'discord.send_message', name: { fr: 'Envoyer un message' }, outputs: [] }],
    },
  ],
  condition_operators: {},
} as unknown as About;

function summary(id: string, overrides: Partial<RunSummary> = {}): RunSummary {
  return {
    id,
    workflow_id: 'w1',
    workflow_name: 'Issue vers Discord',
    status: 'succeeded',
    created_at: '2026-12-17T10:42:00Z',
    finished_at: '2026-12-17T10:42:03Z',
    ...overrides,
  };
}

/** A run stopped at its second reaction: the third step was not run. */
const failedRun: Run = {
  ...summary('r1', { status: 'failed' }),
  trigger_type: 'github.issue_opened',
  trigger_outputs: { labels: ['bug', 'web'], title: '<b>Crash</b>', later: true },
  steps: [
    {
      node_id: 'node_1',
      kind: 'reaction',
      node_type: 'github.comment_issue',
      status: 'succeeded',
      attempts: 1,
      missing_values: ['trigger.body', 'node_9.gone'],
    },
    { node_id: 'node_2', kind: 'condition', status: 'succeeded', attempts: 1, branch: 'then' },
    {
      node_id: 'node_3',
      kind: 'reaction',
      node_type: 'discord.send_message',
      status: 'failed',
      attempts: 2,
      error: { code: 'not_found', message: 'Unknown Channel' },
    },
    {
      node_id: 'node_4',
      kind: 'reaction',
      node_type: 'gone.type',
      status: 'skipped',
      attempts: 0,
    },
  ],
};

const notFound = { status: 404, statusText: 'Not Found' };
const serverError = { status: 500, statusText: 'Internal Server Error' };

async function open(url: string) {
  TestBed.configureTestingModule({
    imports: [translocoTesting],
    providers: [
      provideRouter([
        { path: 'workflows/:id/runs', component: WorkflowRuns },
        { path: 'runs/:id', component: RunDetail },
        { path: 'login', component: Target },
      ]),
      provideHttpClient(withInterceptors([authInterceptor])),
      provideHttpClientTesting(),
    ],
  });
  const harness = await RouterTestingHarness.create(url);
  const root = () => harness.routeNativeElement as HTMLElement;
  return {
    backend: TestBed.inject(HttpTestingController),
    root,
    text: () => (root().textContent ?? '').replace(/\s+/g, ' '),
    button: (label: string) =>
      [...root().querySelectorAll('button')].find((b) => b.textContent?.includes(label)),
    settle: async () => {
      for (let i = 0; i < 3; i++) {
        await harness.fixture.whenStable();
        await new Promise((resolve) => setTimeout(resolve));
        harness.detectChanges();
      }
    },
  };
}

describe('Runs of a workflow', () => {
  const firstPage = '/api/runs?workflow_id=w1';

  it('lists the runs with their status, each linking to its detail', async () => {
    const page = await open('/workflows/w1/runs');
    page.backend.expectOne('/api/workflows/w1').flush({ name: 'Issue vers Discord' });
    page.backend.expectOne(firstPage).flush({
      items: [
        summary('r2', { status: 'running', finished_at: undefined }),
        summary('r1', { status: 'failed' }),
      ],
    });
    await page.settle();
    expect(page.text()).toContain('« Issue vers Discord »');
    const items = [...page.root().querySelectorAll('li')].map((li) => li.textContent);
    expect(items[0]).toContain('En cours');
    expect(items[0]).toContain('Pas encore terminée');
    expect(items[1]).toContain('Échouée');
    const links = [...page.root().querySelectorAll('a.run')].map((a) => a.getAttribute('href'));
    expect(links).toEqual(['/runs/r2', '/runs/r1']);
    expect(page.button('Afficher les suivantes')).toBeUndefined();
  });

  it('adds the next page with the cursor as given, and focuses the first run added', async () => {
    const page = await open('/workflows/w1/runs');
    page.backend.expectOne('/api/workflows/w1').flush({ name: 'x' });
    page.backend.expectOne(firstPage).flush({ items: [summary('r2')], next_cursor: 'a+b/c=' });
    await page.settle();
    page.button('Afficher les suivantes')?.click();
    const next = page.backend.expectOne((r) => r.url === '/api/runs');
    expect(new URL(next.request.urlWithParams, 'http://x').searchParams.get('cursor')).toBe(
      'a+b/c=',
    );
    expect(next.request.urlWithParams).toContain('workflow_id=w1');
    next.flush({ items: [summary('r1')] });
    await page.settle();
    expect(page.root().querySelectorAll('li').length).toBe(2);
    expect(page.button('Afficher les suivantes')).toBeUndefined();
    expect(document.activeElement?.getAttribute('href')).toBe('/runs/r1');
  });

  it('keeps the runs shown when the next page fails, and lets the user ask again', async () => {
    const page = await open('/workflows/w1/runs');
    page.backend.expectOne('/api/workflows/w1').flush({ name: 'x' });
    page.backend.expectOne(firstPage).flush({ items: [summary('r2')], next_cursor: 'c' });
    await page.settle();
    page.button('Afficher les suivantes')?.click();
    page.backend
      .expectOne((r) => r.url === '/api/runs')
      .flush({ code: 'internal_error', message: 'x' }, serverError);
    await page.settle();
    expect(page.root().querySelectorAll('li').length).toBe(1);
    expect(page.root().querySelector('[role="alert"]')?.textContent).toContain('Le serveur a');
    expect(page.button('Afficher les suivantes')).toBeDefined();
  });

  it('explains an empty history', async () => {
    const page = await open('/workflows/w1/runs');
    page.backend.expectOne('/api/workflows/w1').flush({ name: 'x' });
    page.backend.expectOne(firstPage).flush({ items: [] });
    await page.settle();
    expect(page.text()).toContain("n'a pas encore été exécuté");
  });

  it('tells a deleted workflow from an empty history', async () => {
    const page = await open('/workflows/w1/runs');
    page.backend
      .expectOne('/api/workflows/w1')
      .flush({ code: 'not_found', message: 'x' }, notFound);
    page.backend.expectOne(firstPage).flush({ items: [] });
    await page.settle();
    expect(page.text()).toContain("Ce workflow n'existe pas ou a été supprimé.");
    expect(page.text()).not.toContain("n'a pas encore été exécuté");
  });

  it('says that a workflow with a malformed id does not exist', async () => {
    const page = await open('/workflows/abc/runs');
    const badRequest = { status: 400, statusText: 'Bad Request' };
    page.backend
      .expectOne('/api/workflows/abc')
      .flush({ code: 'invalid_request', message: 'x' }, badRequest);
    page.backend
      .expectOne('/api/runs?workflow_id=abc')
      .flush({ code: 'invalid_request', message: 'x' }, badRequest);
    await page.settle();
    expect(page.text()).toContain("Ce workflow n'existe pas ou a été supprimé.");
  });

  it('loads again after a failure', async () => {
    const page = await open('/workflows/w1/runs');
    page.backend.expectOne('/api/workflows/w1').flush({ name: 'x' });
    page.backend.expectOne(firstPage).flush({ code: 'internal_error', message: 'x' }, serverError);
    await page.settle();
    expect(page.root().querySelector('[role="alert"]')).not.toBeNull();
    page.button('Actualiser')?.click();
    page.backend.expectOne('/api/workflows/w1').flush({ name: 'x' });
    page.backend.expectOne(firstPage).flush({ items: [summary('r1')] });
    await page.settle();
    expect(page.root().querySelector('[role="alert"]')).toBeNull();
    expect(page.root().querySelectorAll('li').length).toBe(1);
  });
});

describe('Run detail', () => {
  async function openRun(run: Run) {
    const page = await open('/runs/r1');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/runs/r1').flush(run);
    await page.settle();
    const steps = [...page.root().querySelectorAll('ol > li')].map((li) =>
      (li.textContent ?? '').replace(/\s+/g, ' '),
    );
    return { ...page, steps };
  }

  // The criterion of #94.
  it('shows the success or the failure of each node', async () => {
    const { steps } = await openRun(failedRun);
    expect(steps.length).toBe(5);
    expect(steps[0]).toContain('Nouvelle issue');
    expect(steps[1]).toContain('Commenter');
    expect(steps[1]).toContain('Réussie');
    expect(steps[1]).toContain('1 essai');
    expect(steps[2]).toContain('Branche suivie : si vrai');
    expect(steps[3]).toContain('Échouée');
    expect(steps[3]).toContain('2 essais');
    expect(steps[3]).toContain("L'élément visé n'existe pas");
    expect(steps[3]).toContain('not_found: Unknown Channel');
    expect(steps[4]).toContain('Non exécutée');
    expect(steps[4]).not.toContain('essai');
  });

  it('shows the id of a node type that left the catalogue', async () => {
    const { steps } = await openRun(failedRun);
    expect(steps[4]).toContain('gone.type');
  });

  it('shows the published data as text, never as markup', async () => {
    const { root, steps } = await openRun(failedRun);
    expect(steps[0]).toContain('<b>Crash</b>');
    expect(root().querySelector('dd b')).toBeNull();
    const names = [...root().querySelectorAll('dt')].map((dt) => dt.textContent);
    expect(names).toEqual(['Titre', 'Labels', 'later']);
  });

  it('names the data that were missing, by their key path when the catalogue cannot', async () => {
    const { steps } = await openRun(failedRun);
    expect(steps[1]).toContain('remplacées par un texte vide : Description, node_9.gone');
  });

  it('names the node of each list of published data for screen readers', async () => {
    const { root } = await openRun({
      ...failedRun,
      steps: [{ ...failedRun.steps[0], outputs: { comment_url: 'https://x' } }],
    });
    const hidden = [...root().querySelectorAll('summary .visually-hidden')].map((e) =>
      e.textContent?.trim(),
    );
    expect(hidden).toEqual(['Nouvelle issue', 'Commenter']);
  });

  it('says when the failed step of a run will be tried again', async () => {
    const retrying = { ...failedRun, status: 'retrying' as const, finished_at: undefined };
    const { steps, text } = await openRun(retrying);
    expect(text()).toContain('Nouvel essai prévu');
    expect(steps[3]).toContain('Un nouvel essai est prévu.');
    expect(steps[1]).not.toContain('Un nouvel essai est prévu.');
  });

  it('does not announce a new try for a run that failed for good', async () => {
    const { text } = await openRun(failedRun);
    expect(text()).not.toContain('Un nouvel essai est prévu.');
  });

  it('sends to the services when the service refused access', async () => {
    const { root, steps } = await openRun({
      ...failedRun,
      steps: [
        {
          node_id: 'node_1',
          kind: 'reaction',
          node_type: 'github.comment_issue',
          status: 'failed',
          attempts: 1,
          error: { code: 'forbidden', message: 'x' },
        },
      ],
    });
    expect(steps[1]).toContain("ou il n'est pas relié");
    expect(root().querySelectorAll('a[href="/services"]').length).toBe(1);
  });

  it('sends to the services when a token was refused', async () => {
    const { root, text } = await openRun({
      ...failedRun,
      status: 'held',
      finished_at: undefined,
      steps: [
        {
          node_id: 'node_1',
          kind: 'reaction',
          node_type: 'github.comment_issue',
          status: 'failed',
          attempts: 1,
          error: { code: 'token_rejected', message: 'x' },
        },
      ],
    });
    expect(text()).toContain('En attente');
    expect(root().querySelectorAll('a[href="/services"]').length).toBe(2);
  });

  it('stays readable without the catalogue', async () => {
    const page = await open('/runs/r1');
    page.backend.expectOne('/api/about.json').flush({}, notFound);
    page.backend.expectOne('/api/runs/r1').flush(failedRun);
    await page.settle();
    expect(page.text()).toContain('discord.send_message');
    expect(page.text()).not.toContain("n'existe pas ou a été supprimée");
  });

  // A malformed id in the address gets a 400 from the API: for the user, that run does not exist.
  it('says that a run with a malformed id does not exist', async () => {
    const page = await open('/runs/abc');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend
      .expectOne('/api/runs/abc')
      .flush({ code: 'invalid_request', message: 'x' }, { status: 400, statusText: 'Bad Request' });
    await page.settle();
    expect(page.text()).toContain("Cette exécution n'existe pas");
  });

  it('says when the run does not exist', async () => {
    const page = await open('/runs/r1');
    page.backend.expectOne('/api/about.json').flush(about);
    page.backend.expectOne('/api/runs/r1').flush({ code: 'not_found', message: 'x' }, notFound);
    await page.settle();
    expect(page.text()).toContain("Cette exécution n'existe pas");
  });

  it('follows a change of language', async () => {
    const page = await openRun(failedRun);
    TestBed.inject(TranslocoService).setActiveLang('en');
    await page.settle();
    expect(page.text()).toContain('New issue');
    expect(page.text()).toContain('December 17, 2026');
  });
});

describe('Run formatting', () => {
  const words = { yes: 'Oui', no: 'Non', empty: '(vide)' };
  const show = (value: unknown, type?: string) => formatValue({ value, type }, 'fr', words);

  it('writes each type of value of the contract', () => {
    expect(show(true)).toBe('Oui');
    expect(show(false)).toBe('Non');
    expect(show(0)).toBe('0');
    expect(show(3.5)).toBe('3,5');
    expect(show(1234)).toBe('1234');
    expect(show(['a', 'b'])).toBe('a, b');
    expect(show([])).toBe('(vide)');
    expect(show('')).toBe('(vide)');
    expect(show('2026-12-17T10:42:00Z', 'datetime')).toContain('17 décembre 2026');
    expect(show('2026-12-17T10:42:00Z', 'string')).toBe('2026-12-17T10:42:00Z');
  });

  it('gives back a date it cannot read', () => {
    expect(formatDate('soon', 'fr')).toBe('soon');
  });

  it('has nothing to show for a node that published nothing', () => {
    expect(publishedValues(undefined, undefined, () => '')).toEqual([]);
  });
});

describe('Run translations', () => {
  for (const [lang, file] of Object.entries({ fr, en })) {
    it(`cover every status and error code of the contract in ${lang}`, () => {
      const missing = [
        ...Object.values(RunStatus).filter((status) => !(status in file.runs.status)),
        ...Object.values(StepStatus).filter((status) => !(status in file.runs.step)),
        ...Object.values(StepErrorCode).filter((code) => !(code in file.runs.errors)),
      ];
      expect(missing).toEqual([]);
    });
  }
});
