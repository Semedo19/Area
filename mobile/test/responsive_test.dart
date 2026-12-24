import 'package:area_api/api.dart';
import 'package:area_mobile/app.dart';
import 'package:area_mobile/layout/readable_width.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';

import 'fake_preferences.dart';
import 'fake_session.dart';

// #100: every screen of the app, on a phone and a tablet, in portrait and in
// landscape, and with text at 200 % (WCAG 1.4.4). A layout that overflows
// throws in a widget test, so each journey below fails on the first screen
// that does not fit.

/// A size of screen, in logical pixels.
class _Screen {
  const _Screen(this.name, this.width, this.height, {this.textScale = 1});

  final String name;
  final double width;
  final double height;
  final double textScale;

  bool get wide => width > readableWidth;
}

const _screens = [
  _Screen('phone portrait', 360, 780),
  _Screen('phone landscape', 780, 360),
  _Screen('tablet portrait', 800, 1280),
  _Screen('tablet landscape', 1280, 800),
  _Screen('phone landscape, text at 200 %', 780, 360, textScale: 2),
];

const _workflowId = '11111111-1111-1111-1111-111111111111';
const _runId = '22222222-2222-2222-2222-222222222222';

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
          params: [
            AboutParam(
              id: 'repo',
              type: 'string',
              required_: true,
              name: {'en': 'Repository', 'fr': 'Dépôt'},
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
          params: [
            AboutParam(
              id: 'text',
              type: 'string',
              required_: true,
              name: {'en': 'Message', 'fr': 'Message'},
            ),
          ],
        ),
      ],
    ),
  ],
);

/// A workflow with a long name, to fill the app bars and the rows.
final _workflow = Workflow(
  id: _workflowId,
  version: 1,
  name: 'Every new issue of the team repository to the Discord channel',
  active: true,
  paused: false,
  pausePolicy: PausePolicy.process,
  nextNodeSeq: 2,
  trigger: TriggerNode(
    type: 'github.issue_opened',
    params: {'repo': 'team/area'},
  ),
  reactions: [
    ReactionNode(
      id: 'node_1',
      type: 'discord.send_message',
      params: {'text': 'New issue: {{ trigger.title }}'},
    ),
  ],
  createdAt: DateTime.utc(2026, 12, 14),
  updatedAt: DateTime.utc(2026, 12, 14),
);

final _run = Run(
  id: _runId,
  workflowId: _workflowId,
  workflowName: _workflow.name,
  status: RunStatus.failed,
  createdAt: DateTime.utc(2026, 12, 17, 9),
  finishedAt: DateTime.utc(2026, 12, 17, 9, 1),
  triggerType: 'github.issue_opened',
  triggerOutputs: {'title': 'The login page is broken on small screens'},
  steps: [
    RunStep(
      nodeId: 'node_1',
      kind: RunStepKindEnum.reaction,
      nodeType: 'discord.send_message',
      status: StepStatus.failed,
      attempts: 3,
      error: StepError(
        code: StepErrorCode.forbidden,
        message: 'Missing Access: the bot cannot see this channel',
      ),
    ),
  ],
);

Future<http.Response> _server(http.Request request) async =>
    switch ((request.method, request.url.path)) {
      ('GET', '/api/workflows') => json(200, [_workflow]),
      ('GET', '/api/workflows/$_workflowId') => json(200, _workflow),
      ('GET', '/api/about.json') => json(200, _about),
      ('GET', '/api/runs') => json(
        200,
        RunPage(
          items: [
            RunSummary(
              id: _runId,
              workflowId: _workflowId,
              workflowName: _workflow.name,
              status: RunStatus.failed,
              createdAt: _run.createdAt,
            ),
          ],
          nextCursor: 'page-2',
        ),
      ),
      ('GET', '/api/runs/$_runId') => json(200, _run),
      _ => apiError(404, 'not_found'),
    };

/// The app on [screen], with [address] saved and a session when [token].
Future<void> _start(
  WidgetTester tester,
  _Screen screen, {
  String? address,
  String? token,
  Future<http.Response> Function(http.Request) server = _server,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = Size(screen.width, screen.height);
  tester.platformDispatcher.textScaleFactorTestValue = screen.textScale;
  addTearDown(tester.view.reset);
  addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
  useInMemoryPreferences({'server_address': ?address});
  final settings = await ServerSettings.load();
  await tester.pumpWidget(
    AreaApp(
      settings: settings,
      session: await fakeSession(
        settings,
        token: token,
        server: fakeServer(server),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

/// The content of [finder] is in a [ReadableWidth], whose region takes the
/// whole width of the screen up to [readableWidth], centred: on a narrow
/// screen, the content keeps the whole width, as without the region.
void _expectReadable(WidgetTester tester, _Screen screen, Finder finder) {
  final region = find.ancestor(
    of: finder.first,
    matching: find.byType(ReadableWidth),
  );
  expect(region, findsOneWidget, reason: '${screen.name}: readable region');
  final box = tester.getRect(
    find.descendant(of: region, matching: find.byType(ConstrainedBox)).first,
  );
  final width = screen.wide ? readableWidth : screen.width;
  expect(box.width, moreOrLessEquals(width), reason: screen.name);
  expect(
    (box.center.dx - screen.width / 2).abs(),
    lessThan(1),
    reason: '${screen.name}: content centred',
  );
}

void main() {
  // A tap that would miss its widget fails the test, instead of a warning.
  setUp(() => WidgetController.hitTestWarningShouldBeFatal = true);
  tearDown(() => WidgetController.hitTestWarningShouldBeFatal = false);

  for (final screen in _screens) {
    group(screen.name, () {
      testWidgets('saved address refused since, then its reason', (
        tester,
      ) async {
        await _start(tester, screen, address: 'http://area.example.com:8080');
        await tester.ensureVisible(find.text('Set the server'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Set the server'));
        await tester.pumpAndSettle();

        await tester.tap(find.text('Save'));
        await tester.pumpAndSettle();

        // The reason under the field is whole, not cut at its line limit.
        final reason = find.textContaining('http:// is only accepted');
        expect(
          tester.renderObject<RenderParagraph>(reason).didExceedMaxLines,
          isFalse,
        );
      });

      testWidgets('first start, then the settings', (tester) async {
        await _start(tester, screen);

        expect(find.text('Set the server'), findsOneWidget);
        _expectReadable(tester, screen, find.byType(FilledButton));

        await tester.tap(find.text('Set the server'));
        await tester.pumpAndSettle();

        expect(find.text('Server address'), findsOneWidget);
        _expectReadable(tester, screen, find.byType(TextFormField));
      });

      testWidgets('sign-in', (tester) async {
        await _start(tester, screen, address: 'https://area.test');

        expect(find.byType(TextFormField), findsNWidgets(2));
        _expectReadable(tester, screen, find.byType(TextFormField));
      });

      testWidgets('a list that fails to load', (tester) async {
        await _start(
          tester,
          screen,
          address: 'https://area.test',
          token: 'tok-1',
          server: (_) async => apiError(503, 'connectors_unavailable'),
        );

        expect(find.text('Retry'), findsOneWidget);
        _expectReadable(tester, screen, find.text('Retry'));
      });

      testWidgets('the workflows, a workflow, a run and its replay', (
        tester,
      ) async {
        await _start(
          tester,
          screen,
          address: 'https://area.test',
          token: 'tok-1',
        );

        _expectReadable(tester, screen, find.byType(ListTile));
        await tester.tap(find.text(_workflow.name));
        await tester.pumpAndSettle();

        _expectReadable(tester, screen, find.byType(SwitchListTile));
        await tester.scrollUntilVisible(find.text('Failed'), 200);
        // Whole on the screen: a large text can leave its centre below it.
        await tester.ensureVisible(find.text('Failed'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Failed'));
        await tester.pumpAndSettle();

        expect(find.text('What started it'), findsOneWidget);
        _expectReadable(tester, screen, find.text('What started it'));
        await tester.scrollUntilVisible(find.text('Replay'), -200);
        await tester.ensureVisible(find.text('Replay'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Replay'));
        await tester.pumpAndSettle();

        expect(find.text('Replay this run?'), findsOneWidget);
      });
    });
  }
}
