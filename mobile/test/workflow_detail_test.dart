import 'package:area_api/api.dart';
import 'package:area_mobile/app.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';

import 'fake_preferences.dart';
import 'fake_session.dart';

const _id = '11111111-1111-1111-1111-111111111111';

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
          params: [
            AboutParam(
              id: 'repo',
              type: 'string',
              required_: true,
              name: {'en': 'Repository', 'fr': 'Dépôt'},
            ),
          ],
          outputs: [
            AboutOutput(
              id: 'labels',
              type: 'string_list',
              optional: false,
              name: {'en': 'Labels', 'fr': 'Labels'},
            ),
          ],
        ),
      ],
      reactions: [
        AboutNodeType(
          id: 'github.comment_issue',
          name: {'en': 'Comment on an issue', 'fr': 'Commenter une issue'},
          deprecated: false,
          params: [
            AboutParam(
              id: 'text',
              type: 'string',
              required_: true,
              name: {'en': 'Comment', 'fr': 'Commentaire'},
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
              id: 'channel',
              type: 'string',
              required_: true,
              name: {'en': 'Channel id', 'fr': 'Identifiant du salon'},
            ),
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
  conditionOperators: {
    'string_list': [
      ConditionOperator(
        id: 'contains',
        operand: true,
        name: {'en': 'contains', 'fr': 'contient'},
      ),
    ],
  },
);

/// A workflow of the contract: a trigger, one reaction and, when asked, a
/// condition whose "otherwise" branch is empty unless [withElse].
Workflow _workflow({
  bool active = false,
  bool withCondition = false,
  bool withElse = false,
}) => Workflow(
  id: _id,
  version: 1,
  name: 'Issues to Discord',
  active: active,
  paused: false,
  pausePolicy: PausePolicy.process,
  nextNodeSeq: 4,
  trigger: TriggerNode(
    type: 'github.issue_opened',
    params: {'repo': 'team/area'},
  ),
  reactions: [
    ReactionNode(
      id: 'node_1',
      type: 'discord.send_message',
      // Not in the order of the catalogue, as the server encodes them.
      params: {
        'zone': 'eu',
        'text': 'New issue',
        'channel': '123456789012345678',
      },
    ),
  ],
  condition: withCondition
      ? ConditionNode(
          id: 'node_2',
          params: ConditionParams(
            left: '{{ trigger.labels }}',
            operator_: 'contains',
            right: 'bug',
          ),
          thenReactions: [
            ReactionNode(
              id: 'node_3',
              type: 'github.comment_issue',
              params: {'text': 'Thanks {{ trigger.author }}'},
            ),
          ],
          elseReactions: withElse
              ? [
                  ReactionNode(
                    id: 'node_4',
                    type: 'github.comment_issue',
                    params: {'text': 'Not a bug'},
                  ),
                ]
              : [],
        )
      : null,
  createdAt: DateTime.utc(2026, 12, 14),
  updatedAt: DateTime.utc(2026, 12, 14),
);

/// A fake server holding [workflows], with [about] as its catalogue answer.
Future<http.Response> Function(http.Request) _server(
  List<Workflow> workflows, {
  Future<http.Response> Function()? about,
  Workflow? detail,
}) =>
    (request) async => switch ((request.method, request.url.path)) {
      ('GET', '/api/workflows') => json(200, workflows),
      ('GET', '/api/workflows/$_id') =>
        detail == null ? apiError(404, 'not_found') : json(200, detail),
      ('GET', '/api/about.json') => about == null ? json(200, _about) : about(),
      // No run yet: the history is tested in run_history_test.dart.
      ('GET', '/api/runs') => json(200, RunPage(items: [])),
      _ => apiError(404, 'not_found'),
    };

Future<AreaApp> _app(
  Future<http.Response> Function(http.Request) handler,
) async {
  useInMemoryPreferences({'server_address': 'https://area.test'});
  final settings = await ServerSettings.load();
  return AreaApp(
    settings: settings,
    session: await fakeSession(
      settings,
      token: 'tok-1',
      server: fakeServer(handler),
    ),
  );
}

/// Opens the detail of the only workflow of the list.
Future<void> _open(WidgetTester tester) async {
  await tester.pumpAndSettle();
  await tester.tap(find.text('Issues to Discord'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('a workflow without condition shows its trigger and reactions', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(await _app(_server([stored], detail: stored)));
    await _open(tester);

    expect(find.text('Trigger'), findsOneWidget);
    expect(find.text('GitHub · New issue'), findsOneWidget);
    expect(find.text('Repository'), findsOneWidget);
    expect(find.text('team/area'), findsOneWidget);
    expect(find.text('Reaction 1'), findsOneWidget);
    expect(find.text('Discord · Send a message'), findsOneWidget);
    expect(find.text('Channel id'), findsOneWidget);
    expect(find.text('Condition'), findsNothing);
  });

  testWidgets('parameters follow the catalogue, then the unknown ones', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(await _app(_server([stored], detail: stored)));
    await _open(tester);

    final channel = tester.getTopLeft(find.text('Channel id')).dy;
    final message = tester.getTopLeft(find.text('Message')).dy;
    final unknown = tester.getTopLeft(find.text('zone')).dy;
    expect(channel, lessThan(message));
    expect(message, lessThan(unknown));
  });

  testWidgets('reactions are numbered along the path of a run', (tester) async {
    final stored = _workflow(withCondition: true, withElse: true);
    await tester.pumpWidget(await _app(_server([stored], detail: stored)));
    await _open(tester);
    await tester.scrollUntilVisible(find.text('Not a bug'), 200);

    // The chain has one reaction: each branch goes on with the second one.
    expect(find.text('Reaction 1', skipOffstage: false), findsOneWidget);
    expect(find.text('Reaction 2', skipOffstage: false), findsNWidgets(2));
  });

  testWidgets('a condition shows its comparison and its two branches', (
    tester,
  ) async {
    final stored = _workflow(withCondition: true);
    await tester.pumpWidget(await _app(_server([stored], detail: stored)));
    await _open(tester);
    await tester.scrollUntilVisible(find.text('Otherwise'), 200);

    expect(find.text('Condition'), findsOneWidget);
    expect(find.text('{{ trigger.labels }} contains bug'), findsOneWidget);
    expect(find.text('If true'), findsOneWidget);
    expect(find.text('GitHub · Comment on an issue'), findsOneWidget);
    // A key path is shown as stored, never replaced.
    expect(find.text('Thanks {{ trigger.author }}'), findsOneWidget);
    expect(find.text('No reaction'), findsOneWidget);
  });

  testWidgets('a type the catalogue does not know shows its raw identifier', (
    tester,
  ) async {
    final stored = _workflow();
    stored.reactions = [
      ReactionNode(id: 'node_1', type: 'gmail.send', params: {'to': 'a@b.c'}),
    ];
    await tester.pumpWidget(await _app(_server([stored], detail: stored)));
    await _open(tester);

    expect(find.text('gmail · gmail.send'), findsOneWidget);
    expect(find.text('to'), findsOneWidget);
  });

  testWidgets('a workflow deleted on the web sends back to the list', (
    tester,
  ) async {
    var workflows = [_workflow()];
    await tester.pumpWidget(
      await _app((request) {
        final answer = _server(workflows)(request);
        // Deleted on the web while the list was shown.
        if (request.url.path == '/api/workflows/$_id') workflows = [];
        return answer;
      }),
    );
    await _open(tester);

    expect(find.text('This workflow no longer exists.'), findsOneWidget);
    expect(find.text('Workflows'), findsOneWidget);
    expect(
      find.text('No workflow yet. Create one on the web.'),
      findsOneWidget,
    );
  });

  testWidgets('a catalogue that fails can be retried', (tester) async {
    final stored = _workflow();
    var calls = 0;
    await tester.pumpWidget(
      await _app(
        _server(
          [stored],
          detail: stored,
          about: () async => ++calls == 1
              ? apiError(503, 'connectors_unavailable')
              : json(200, _about),
        ),
      ),
    );
    await _open(tester);

    expect(find.text('Something went wrong. Try again.'), findsOneWidget);
    // The workflow is known: its state and its switch stay shown.
    expect(find.text('Inactive'), findsOneWidget);
    expect(find.byType(Switch), findsOneWidget);

    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();

    expect(find.text('GitHub · New issue'), findsOneWidget);
  });

  testWidgets('a catalogue route missing is not a deleted workflow', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(
      await _app(
        _server(
          [stored],
          detail: stored,
          about: () async => apiError(404, 'not_found'),
        ),
      ),
    );
    await _open(tester);

    expect(find.text('Trigger'), findsNothing);
    expect(find.text('Retry'), findsOneWidget);
    expect(find.byType(Switch), findsOneWidget);
    expect(find.text('Workflows'), findsNothing);
  });

  testWidgets('an unreachable server on the detail can be retried', (
    tester,
  ) async {
    final stored = _workflow();
    var calls = 0;
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path == '/api/workflows/$_id' && ++calls == 1) {
          throw http.ClientException('offline');
        }
        return _server([stored], detail: stored)(request);
      }),
    );
    await _open(tester);

    expect(
      find.text(
        'The server cannot be reached. Check the address and your connection.',
      ),
      findsOneWidget,
    );

    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();

    expect(find.text('GitHub · New issue'), findsOneWidget);
  });

  testWidgets('an expired session on the detail goes back to sign-in', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path == '/api/workflows/$_id') {
          return apiError(401, 'unauthenticated');
        }
        return _server([stored], detail: stored)(request);
      }),
    );
    await _open(tester);

    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
    expect(find.text('Trigger'), findsNothing);
  });

  testWidgets('a session expired while switching goes back to sign-in', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path.endsWith('/activate')) {
          return apiError(401, 'unauthenticated');
        }
        return _server([stored], detail: stored)(request);
      }),
    );
    await _open(tester);

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();

    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
    expect(find.text('Trigger'), findsNothing);
  });

  testWidgets('a catalogue of an unknown major version asks for an update', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(
      await _app(
        _server(
          [stored],
          detail: stored,
          about: () async => json(200, About(schemaVersion: '2.0')),
        ),
      ),
    );
    await _open(tester);

    expect(
      find.text('This server is newer than the app. Update the app.'),
      findsOneWidget,
    );
    expect(find.text('Trigger'), findsNothing);
    expect(find.byType(Switch), findsOneWidget);
  });

  testWidgets('turning a workflow off from the detail', (tester) async {
    var stored = _workflow(active: true);
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path.endsWith('/deactivate')) {
          stored = _workflow();
          return json(200, stored);
        }
        return _server([stored], detail: stored)(request);
      }),
    );
    await _open(tester);

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();

    expect(tester.widget<Switch>(find.byType(Switch)).value, isFalse);
    expect(find.text('Inactive'), findsOneWidget);
  });

  testWidgets('an activation refused on the detail says which service', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path.endsWith('/activate')) {
          return json(
            422,
            ValidationErrors(
              errors: [
                ValidationError(
                  code: ValidationErrorCode.serviceNotLinked,
                  path: 'trigger',
                  args: {'service': 'github'},
                ),
              ],
            ),
          );
        }
        return _server([stored], detail: stored)(request);
      }),
    );
    await _open(tester);

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();

    expect(
      find.text('Link github on the web before turning this workflow on.'),
      findsOneWidget,
    );
    expect(tester.widget<Switch>(find.byType(Switch)).value, isFalse);
  });

  testWidgets('turning a workflow on from the detail updates the list', (
    tester,
  ) async {
    var stored = _workflow();
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path.endsWith('/activate')) {
          stored = _workflow(active: true);
          return json(200, stored);
        }
        return _server([stored], detail: stored)(request);
      }),
    );
    await _open(tester);

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();
    expect(tester.widget<Switch>(find.byType(Switch)).value, isTrue);
    expect(find.text('Active'), findsOneWidget);

    await tester.pageBack();
    await tester.pumpAndSettle();

    expect(find.text('Workflows'), findsOneWidget);
    expect(tester.widget<Switch>(find.byType(Switch)).value, isTrue);
  });

  testWidgets('the switch of the list does not open the detail', (
    tester,
  ) async {
    final stored = _workflow();
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path.endsWith('/activate')) {
          return json(200, _workflow(active: true));
        }
        return _server([stored], detail: stored)(request);
      }),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();

    expect(find.text('Workflows'), findsOneWidget);
    expect(find.text('Trigger'), findsNothing);
  });

  testWidgets('the detail follows a French device', (tester) async {
    tester.platformDispatcher.localesTestValue = const [Locale('fr')];
    addTearDown(tester.platformDispatcher.clearLocalesTestValue);
    final stored = _workflow(withCondition: true);
    await tester.pumpWidget(await _app(_server([stored], detail: stored)));
    await _open(tester);

    expect(find.text('GitHub · Nouvelle issue'), findsOneWidget);
    expect(find.text('Dépôt'), findsOneWidget);

    await tester.scrollUntilVisible(find.text('Sinon'), 200);

    expect(find.text('{{ trigger.labels }} contient bug'), findsOneWidget);
    expect(find.text('Aucune réaction'), findsOneWidget);
  });

  testWidgets('the detail meets the accessibility guidelines', (tester) async {
    final handle = tester.ensureSemantics();
    try {
      final stored = _workflow(withCondition: true);
      await tester.pumpWidget(await _app(_server([stored], detail: stored)));
      await _open(tester);

      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      await expectLater(tester, meetsGuideline(textContrastGuideline));
      // A parameter is read with its label, as one node.
      expect(
        tester.getSemantics(find.text('team/area')),
        matchesSemantics(label: 'Repository\nteam/area'),
      );
      // Headings expose their level.
      expect(
        tester
            .getSemantics(find.text('Trigger'))
            .getSemanticsData()
            .headingLevel,
        1,
      );
      expect(
        tester
            .getSemantics(find.text('Reaction 1'))
            .getSemanticsData()
            .headingLevel,
        2,
      );
    } finally {
      handle.dispose();
    }
  });

  testWidgets('the detail keeps its contrast in the dark theme', (
    tester,
  ) async {
    tester.platformDispatcher.platformBrightnessTestValue = Brightness.dark;
    addTearDown(tester.platformDispatcher.clearPlatformBrightnessTestValue);
    final handle = tester.ensureSemantics();
    try {
      final stored = _workflow(withCondition: true);
      await tester.pumpWidget(await _app(_server([stored], detail: stored)));
      await _open(tester);

      await expectLater(tester, meetsGuideline(textContrastGuideline));
    } finally {
      handle.dispose();
    }
  });
}
