import 'package:area_api/api.dart';
import 'package:area_mobile/app.dart';
import 'package:area_mobile/runs/run_api.dart';
import 'package:area_mobile/runs/run_labels.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';

import 'dart:async';

import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';

import 'fake_preferences.dart';
import 'fake_session.dart';

const _workflowId = '11111111-1111-1111-1111-111111111111';
const _failedId = '22222222-2222-2222-2222-222222222222';
const _succeededId = '33333333-3333-3333-3333-333333333333';
const _olderId = '44444444-4444-4444-4444-444444444444';

/// The catalogue of the server, built from the generated models.
final _about = About(
  schemaVersion: '1.0',
  languages: ['en', 'fr'],
  services: [
    AboutService(
      id: 'github',
      name: {'en': 'GitHub', 'fr': 'GitHub'},
      subscription: 'oauth2',
      actions: [
        AboutNodeType(
          id: 'github.issue_opened',
          name: {'en': 'New issue', 'fr': 'Nouvelle issue'},
          deprecated: false,
          outputs: [
            AboutOutput(
              id: 'title',
              type: 'string',
              optional: false,
              name: {'en': 'Title', 'fr': 'Titre'},
            ),
            AboutOutput(
              id: 'created_at',
              type: 'datetime',
              optional: false,
              name: {'en': 'Opened at', 'fr': 'Ouverte le'},
            ),
          ],
        ),
      ],
    ),
    AboutService(
      id: 'discord',
      name: {'en': 'Discord', 'fr': 'Discord'},
      subscription: 'oauth2',
      reactions: [
        AboutNodeType(
          id: 'discord.send_message',
          name: {'en': 'Send a message', 'fr': 'Envoyer un message'},
          deprecated: false,
          outputs: [
            AboutOutput(
              id: 'message_id',
              type: 'string',
              optional: false,
              name: {'en': 'Message id', 'fr': 'Identifiant du message'},
            ),
          ],
        ),
      ],
    ),
  ],
);

final _workflow = Workflow(
  id: _workflowId,
  version: 1,
  name: 'Issues to Discord',
  active: true,
  paused: false,
  pausePolicy: PausePolicy.process,
  nextNodeSeq: 2,
  trigger: TriggerNode(type: 'github.issue_opened', params: {}),
  reactions: [
    ReactionNode(id: 'node_1', type: 'discord.send_message', params: {}),
  ],
  createdAt: DateTime.utc(2026, 12, 14),
  updatedAt: DateTime.utc(2026, 12, 14),
);

RunSummary _summary(String id, RunStatus status, DateTime createdAt) =>
    RunSummary(
      id: id,
      workflowId: _workflowId,
      workflowName: 'Issues to Discord',
      status: status,
      createdAt: createdAt,
    );

/// A run whose only step failed, or succeeded with a message sent.
Run _run(String id, RunStatus status) => Run(
  id: id,
  workflowId: _workflowId,
  workflowName: 'Issues to Discord',
  status: status,
  createdAt: DateTime.utc(2026, 12, 17, 9),
  finishedAt: DateTime.utc(2026, 12, 17, 9, 1),
  triggerType: 'github.issue_opened',
  triggerOutputs: {
    'title': 'Login page broken',
    'created_at': '2026-12-17T08:59:00Z',
  },
  steps: [
    status == RunStatus.failed
        ? RunStep(
            nodeId: 'node_1',
            kind: RunStepKindEnum.reaction,
            nodeType: 'discord.send_message',
            status: StepStatus.failed,
            attempts: 3,
            error: StepError(
              code: StepErrorCode.forbidden,
              message: 'Missing Access',
            ),
          )
        : RunStep(
            nodeId: 'node_1',
            kind: RunStepKindEnum.reaction,
            nodeType: 'discord.send_message',
            status: StepStatus.succeeded,
            attempts: 1,
            outputs: {'message_id': '987654321'},
          ),
  ],
);

/// A fake server holding one workflow and its runs, the newest first.
/// [pages] answers GET /runs, by cursor; [replay] answers the replay.
class _Server {
  _Server({
    Map<String?, RunPage>? pages,
    Map<String, Run>? runs,
    this.replay,
    this.first,
  }) : pages =
           pages ??
           {
             null: RunPage(
               items: [
                 _summary(
                   _failedId,
                   RunStatus.failed,
                   DateTime.utc(2026, 12, 17, 9),
                 ),
                 _summary(
                   _succeededId,
                   RunStatus.succeeded,
                   DateTime.utc(2026, 12, 16, 9),
                 ),
               ],
             ),
           },
       runs =
           runs ??
           {
             _failedId: _run(_failedId, RunStatus.failed),
             _succeededId: _run(_succeededId, RunStatus.succeeded),
           };

  final Map<String?, RunPage> pages;
  final Map<String, Run> runs;
  final Future<http.Response> Function()? replay;

  /// Answers a request before the rules below, when it returns an answer.
  final Future<http.Response?> Function(http.Request request)? first;
  final requests = <http.Request>[];

  Future<http.Response> call(http.Request request) async {
    requests.add(request);
    if (await first?.call(request) case final answer?) return answer;
    final path = request.url.path;
    return switch ((request.method, path)) {
      ('GET', '/api/workflows') => json(200, [_workflow]),
      ('GET', '/api/workflows/$_workflowId') => json(200, _workflow),
      ('GET', '/api/about.json') => json(200, _about),
      ('GET', '/api/runs') => _page(request.url.queryParameters),
      ('POST', '/api/runs/$_failedId/replay') => await _replay(),
      ('GET', _) when path.startsWith('/api/runs/') => _detail(
        path.substring('/api/runs/'.length),
      ),
      _ => apiError(404, 'not_found'),
    };
  }

  http.Response _page(Map<String, String> query) {
    final page = query['workflow_id'] == _workflowId
        ? pages[query['cursor']]
        : null;
    return page == null ? apiError(400, 'bad_request') : json(200, page);
  }

  http.Response _detail(String id) {
    final run = runs[id];
    return run == null ? apiError(404, 'not_found') : json(200, run);
  }

  Future<http.Response> _replay() async {
    final answer = replay;
    if (answer != null) return answer();
    // The server queues the run again.
    runs[_failedId] = _run(_failedId, RunStatus.queued);
    return json(
      200,
      _summary(_failedId, RunStatus.queued, DateTime.utc(2026, 12, 17, 9)),
    );
  }

  int count(String method, String path) =>
      requests.where((r) => r.method == method && r.url.path == path).length;
}

Future<AreaApp> _app(_Server server) async {
  useInMemoryPreferences({'server_address': 'https://area.test'});
  final settings = await ServerSettings.load();
  return AreaApp(
    settings: settings,
    session: await fakeSession(
      settings,
      token: 'tok-1',
      server: fakeServer(server.call),
    ),
  );
}

/// Opens the detail of the workflow, then scrolls to its runs.
Future<void> _openWorkflow(WidgetTester tester) async {
  await tester.pumpAndSettle();
  await tester.tap(find.text('Issues to Discord'));
  await tester.pumpAndSettle();
  await tester.scrollUntilVisible(find.text('Runs'), 200);
}

/// Opens the run whose status is [status] in the history.
Future<void> _openRun(WidgetTester tester, String status) async {
  await _openWorkflow(tester);
  await tester.scrollUntilVisible(find.text(status), 200);
  await tester.tap(find.text(status));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('the history lists the runs of the workflow, newest first', (
    tester,
  ) async {
    final server = _Server();
    await tester.pumpWidget(await _app(server));
    await _openWorkflow(tester);
    await tester.scrollUntilVisible(find.text('Succeeded'), 200);

    final failed = tester.getTopLeft(find.text('Failed')).dy;
    final succeeded = tester.getTopLeft(find.text('Succeeded')).dy;
    expect(failed, lessThan(succeeded));
    final request = server.requests.firstWhere(
      (r) => r.url.path == '/api/runs',
    );
    expect(request.url.queryParameters, {
      'workflow_id': _workflowId,
      'limit': '$runsPerPage',
    });
  });

  testWidgets('a workflow that never ran says so', (tester) async {
    await tester.pumpWidget(await _app(_Server(pages: {null: RunPage()})));
    await _openWorkflow(tester);
    await tester.scrollUntilVisible(
      find.text('This workflow has not run yet.'),
      200,
    );

    expect(find.text('This workflow has not run yet.'), findsOneWidget);
    expect(find.text('Show older runs'), findsNothing);
  });

  testWidgets('older runs load with the cursor of the previous page', (
    tester,
  ) async {
    final server = _Server(
      pages: {
        null: RunPage(
          items: [
            _summary(_failedId, RunStatus.failed, DateTime.utc(2026, 12, 17)),
          ],
          nextCursor: 'page-2',
        ),
        'page-2': RunPage(
          items: [
            _summary(_olderId, RunStatus.held, DateTime.utc(2026, 12, 10)),
          ],
        ),
      },
    );
    await tester.pumpWidget(await _app(server));
    await _openWorkflow(tester);
    await tester.scrollUntilVisible(find.text('Show older runs'), 200);
    await tester.tap(find.text('Show older runs'));
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Waiting: reconnect a service on the web'),
      200,
    );

    // Both pages stay shown, and the last one has no button.
    expect(find.text('Failed', skipOffstage: false), findsOneWidget);
    expect(find.text('Show older runs'), findsNothing);
  });

  testWidgets('a history that fails can be retried', (tester) async {
    var calls = 0;
    final server = _Server(
      first: (request) async => request.url.path == '/api/runs' && ++calls == 1
          ? apiError(503, 'connectors_unavailable')
          : null,
    );
    await tester.pumpWidget(await _app(server));
    await _openWorkflow(tester);
    await tester.scrollUntilVisible(find.text('Retry'), 200);

    expect(find.text('Something went wrong. Try again.'), findsOneWidget);
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(find.text('Succeeded'), 200);

    expect(find.text('Failed'), findsOneWidget);
  });

  testWidgets('a run shows what started it and what each step did', (
    tester,
  ) async {
    await tester.pumpWidget(await _app(_Server()));
    await _openRun(tester, 'Failed');

    expect(find.text('What started it'), findsOneWidget);
    expect(find.text('GitHub · New issue'), findsOneWidget);
    expect(find.text('Title'), findsOneWidget);
    expect(find.text('Login page broken'), findsOneWidget);
    expect(find.text('Discord · Send a message'), findsOneWidget);
    expect(find.text('3 attempts'), findsOneWidget);
    // The code is translated; the message of the server is shown as is.
    expect(find.text('The service refused access.'), findsOneWidget);
    expect(find.text('Missing Access'), findsOneWidget);
  });

  testWidgets('a succeeded run shows its values and cannot be replayed', (
    tester,
  ) async {
    await tester.pumpWidget(await _app(_Server()));
    await _openRun(tester, 'Succeeded');

    expect(find.text('Message id'), findsOneWidget);
    expect(find.text('987654321'), findsOneWidget);
    expect(find.text('Replay'), findsNothing);
  });

  testWidgets('a failed run is replayed after confirmation', (tester) async {
    final server = _Server();
    await tester.pumpWidget(await _app(server));
    await _openRun(tester, 'Failed');

    await tester.tap(find.text('Replay'));
    await tester.pumpAndSettle();
    expect(find.text('Replay this run?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Replay').last);
    await tester.pumpAndSettle();

    expect(server.count('POST', '/api/runs/$_failedId/replay'), 1);
    expect(find.text('The run is queued again.'), findsOneWidget);
    // Read again: the run is queued, and no longer offers a replay.
    expect(find.text('Queued'), findsOneWidget);
    expect(find.text('Replay'), findsNothing);
  });

  testWidgets('a cancelled replay calls nothing', (tester) async {
    final server = _Server();
    await tester.pumpWidget(await _app(server));
    await _openRun(tester, 'Failed');

    await tester.tap(find.text('Replay'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();

    expect(server.count('POST', '/api/runs/$_failedId/replay'), 0);
    expect(find.text('Replay'), findsOneWidget);
  });

  testWidgets('a replay refused by the server says why', (tester) async {
    final server = _Server(
      replay: () async => apiError(409, 'workflow_inactive'),
    );
    await tester.pumpWidget(await _app(server));
    await _openRun(tester, 'Failed');

    await tester.tap(find.text('Replay'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Replay').last);
    await tester.pumpAndSettle();

    expect(
      find.text('Turn the workflow on before replaying this run.'),
      findsOneWidget,
    );
    expect(find.text('Replay'), findsOneWidget);
  });

  testWidgets('a run deleted since the list says so', (tester) async {
    final server = _Server(runs: {});
    await tester.pumpWidget(await _app(server));
    await _openRun(tester, 'Failed');

    expect(find.text('This run no longer exists.'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);
  });

  testWidgets('an expired session on a run goes back to sign-in', (
    tester,
  ) async {
    final server = _Server(
      first: (request) async => request.url.path == '/api/runs/$_failedId'
          ? apiError(401, 'unauthenticated')
          : null,
    );
    await tester.pumpWidget(await _app(server));
    await _openRun(tester, 'Failed');

    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
    expect(find.text('What started it'), findsNothing);
  });

  testWidgets('the history and a run are in French', (tester) async {
    tester.platformDispatcher.localesTestValue = const [Locale('fr')];
    addTearDown(tester.platformDispatcher.clearLocalesTestValue);
    await tester.pumpWidget(await _app(_Server()));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Issues to Discord'));
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(find.text('En échec'), 200);
    await tester.tap(find.text('En échec'));
    await tester.pumpAndSettle();

    expect(find.text("Ce qui l'a déclenché"), findsOneWidget);
    expect(find.text('Rejouer'), findsOneWidget);
    expect(find.text("Le service a refusé l'accès."), findsOneWidget);
  });

  testWidgets('a run meets the accessibility guidelines', (tester) async {
    final handle = tester.ensureSemantics();
    try {
      await tester.pumpWidget(await _app(_Server()));
      await _openRun(tester, 'Failed');

      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      await expectLater(tester, meetsGuideline(textContrastGuideline));
      expect(
        tester
            .getSemantics(find.text('Steps'))
            .getSemanticsData()
            .flagsCollection
            .isHeader,
        isTrue,
      );
    } finally {
      handle.dispose();
    }
  });

  testWidgets('a run keeps its contrast in the dark theme', (tester) async {
    tester.platformDispatcher.platformBrightnessTestValue = Brightness.dark;
    addTearDown(tester.platformDispatcher.clearPlatformBrightnessTestValue);
    final handle = tester.ensureSemantics();
    try {
      await tester.pumpWidget(await _app(_Server()));
      await _openRun(tester, 'Failed');

      await expectLater(tester, meetsGuideline(textContrastGuideline));
    } finally {
      handle.dispose();
    }
  });

  testWidgets('a published date is shown as the dates of the run', (
    tester,
  ) async {
    await tester.pumpWidget(await _app(_Server()));
    await _openRun(tester, 'Failed');

    expect(find.text('Opened at'), findsOneWidget);
    expect(
      find.text(runDate('en', DateTime.utc(2026, 12, 17, 8, 59))),
      findsOneWidget,
    );
    expect(find.text('2026-12-17T08:59:00Z'), findsNothing);
  });

  testWidgets('a condition step is told by its kind', (tester) async {
    final run = _run(_succeededId, RunStatus.succeeded);
    run.steps = [
      RunStep(
        nodeId: 'node_2',
        kind: RunStepKindEnum.condition,
        status: StepStatus.succeeded,
        attempts: 1,
        branch: RunStepBranchEnum.else_,
      ),
    ];
    await tester.pumpWidget(await _app(_Server(runs: {_succeededId: run})));
    await _openRun(tester, 'Succeeded');

    expect(find.text('Condition'), findsOneWidget);
    expect(find.text('Branch taken: Otherwise'), findsOneWidget);
  });

  testWidgets('back from a run keeps the pages read so far', (tester) async {
    final server = _Server(
      pages: {
        null: RunPage(
          items: [
            _summary(_failedId, RunStatus.failed, DateTime.utc(2026, 12, 17)),
          ],
          nextCursor: 'page-2',
        ),
        'page-2': RunPage(
          items: [
            _summary(
              _succeededId,
              RunStatus.succeeded,
              DateTime.utc(2026, 12, 10),
            ),
          ],
        ),
      },
    );
    await tester.pumpWidget(await _app(server));
    await _openWorkflow(tester);
    await tester.scrollUntilVisible(find.text('Show older runs'), 200);
    await tester.tap(find.text('Show older runs'));
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(find.text('Succeeded'), 200);
    await tester.tap(find.text('Succeeded'));
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();

    // Nothing changed: the history is not read again.
    expect(server.count('GET', '/api/runs'), 2);
    expect(find.text('Succeeded', skipOffstage: false), findsOneWidget);
    expect(find.text('Failed', skipOffstage: false), findsOneWidget);
  });

  testWidgets('a replayed run is updated in the history, alone', (
    tester,
  ) async {
    final server = _Server();
    await tester.pumpWidget(await _app(server));
    await _openRun(tester, 'Failed');
    await tester.tap(find.text('Replay'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Replay').last);
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();

    expect(server.count('GET', '/api/runs'), 1);
    expect(find.text('Queued', skipOffstage: false), findsOneWidget);
    expect(find.text('Failed', skipOffstage: false), findsNothing);
    expect(find.text('Succeeded', skipOffstage: false), findsOneWidget);
  });

  testWidgets('a run pulled down is read again', (tester) async {
    final server = _Server();
    await tester.pumpWidget(await _app(server));
    await _openRun(tester, 'Failed');
    // The worker ran it again in the meantime.
    server.runs[_failedId] = _run(_failedId, RunStatus.succeeded);

    await tester.fling(
      find.text('What started it'),
      const Offset(0, 400),
      1000,
    );
    await tester.pumpAndSettle();

    expect(find.text('Succeeded'), findsWidgets);
    expect(find.text('Replay'), findsNothing);
  });

  testWidgets('an older page that answers after a reload is ignored', (
    tester,
  ) async {
    final olderPage = Completer<http.Response>();
    final server = _Server(
      pages: {
        null: RunPage(
          items: [
            _summary(_failedId, RunStatus.failed, DateTime.utc(2026, 12, 17)),
          ],
          nextCursor: 'page-2',
        ),
      },
      first: (request) async =>
          request.url.queryParameters['cursor'] == 'page-2'
          ? olderPage.future
          : null,
    );
    await tester.pumpWidget(await _app(server));
    await _openWorkflow(tester);
    await tester.scrollUntilVisible(find.text('Show older runs'), 200);
    await tester.tap(find.text('Show older runs'));
    await tester.pump();

    // A pull reads the first page again while the older one is still asked.
    // The clock moves by hand: settling would reach the timeout of the
    // pending request.
    await tester.fling(find.text('Trigger'), const Offset(0, 600), 1000);
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(server.count('GET', '/api/runs'), 3);
    olderPage.complete(
      json(
        200,
        RunPage(
          items: [
            _summary(_olderId, RunStatus.held, DateTime.utc(2026, 12, 10)),
          ],
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(
      find.text('Waiting: reconnect a service on the web', skipOffstage: false),
      findsNothing,
    );
    // The cursor of the reloaded first page is kept.
    expect(find.text('Show older runs', skipOffstage: false), findsOneWidget);
  });

  testWidgets('an expired session on the workflow and its runs leaves once', (
    tester,
  ) async {
    final server = _Server(
      first: (request) async =>
          request.url.path == '/api/workflows/$_workflowId' ||
              request.url.path == '/api/runs'
          ? apiError(401, 'unauthenticated')
          : null,
    );
    await tester.pumpWidget(await _app(server));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Issues to Discord'));
    await tester.pumpAndSettle();

    // Back to sign-in: one pop only, the first route is still there.
    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  test('only a failed run can be replayed', () {
    for (final status in RunStatus.values) {
      expect(canReplay(status), status == RunStatus.failed, reason: '$status');
    }
  });
}
