import 'package:area_api/api.dart';
import 'package:area_mobile/app.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';

import 'fake_preferences.dart';
import 'fake_session.dart';

final _github = workflow(
  '11111111-1111-1111-1111-111111111111',
  'Issues to Discord',
);
final _gmail = workflow(
  '22222222-2222-2222-2222-222222222222',
  'Mails to calendar',
  active: true,
);
final _paused = workflow(
  '33333333-3333-3333-3333-333333333333',
  'Liked songs',
  active: true,
  paused: true,
);

/// The app signed in or not, on a fake server answering [handler].
Future<AreaApp> _app(
  Future<http.Response> Function(http.Request) handler, {
  String? token = 'tok-1',
}) async {
  useInMemoryPreferences({'server_address': 'https://area.test'});
  final settings = await ServerSettings.load();
  return AreaApp(
    settings: settings,
    session: await fakeSession(
      settings,
      token: token,
      server: fakeServer(handler),
    ),
  );
}

Future<http.Response> _list(
  List<Workflow> workflows,
  http.Request request,
) async => switch ((request.method, request.url.path)) {
  ('GET', '/api/workflows') => json(200, workflows),
  _ => apiError(404, 'not_found'),
};

void main() {
  testWidgets('signing in shows the workflows', (tester) async {
    await tester.pumpWidget(
      await _app(
        token: null,
        (request) async => switch (request.url.path) {
          '/api/auth/token' => json(200, SessionToken(token: 'tok-1')),
          _ => _list([_github], request),
        },
      ),
    );
    await tester.pumpAndSettle();

    await tester.enterText(
      find.byType(TextFormField).first,
      'user@example.com',
    );
    await tester.enterText(find.byType(TextFormField).last, 'secret-password');
    await tester.tap(find.widgetWithText(FilledButton, 'Sign in'));
    await tester.pumpAndSettle();

    expect(find.text('Workflows'), findsOneWidget);
    expect(find.text('Issues to Discord'), findsOneWidget);
  });

  testWidgets('wrong credentials show a translated error', (tester) async {
    await tester.pumpWidget(
      await _app(
        token: null,
        (_) async => apiError(401, 'invalid_credentials'),
      ),
    );
    await tester.pumpAndSettle();

    await tester.enterText(
      find.byType(TextFormField).first,
      'user@example.com',
    );
    await tester.enterText(find.byType(TextFormField).last, 'wrong');
    await tester.tap(find.widgetWithText(FilledButton, 'Sign in'));
    await tester.pumpAndSettle();

    expect(find.text('Wrong email or password.'), findsOneWidget);
    expect(find.text('Workflows'), findsNothing);
  });

  testWidgets('empty fields are refused before any call', (tester) async {
    await tester.pumpWidget(
      await _app(
        token: null,
        (_) async => throw StateError('no call expected'),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.widgetWithText(FilledButton, 'Sign in'));
    await tester.pumpAndSettle();

    expect(find.text('Enter your email.'), findsOneWidget);
    expect(find.text('Enter your password.'), findsOneWidget);
  });

  testWidgets('the list shows each workflow and its state', (tester) async {
    await tester.pumpWidget(
      await _app((request) => _list([_github, _gmail, _paused], request)),
    );
    await tester.pumpAndSettle();

    expect(find.text('Inactive'), findsOneWidget);
    expect(find.text('Active'), findsOneWidget);
    expect(find.text('Paused: reconnect a service on the web'), findsOneWidget);
  });

  testWidgets('the switch activates a workflow', (tester) async {
    http.Request? activation;
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path.endsWith('/activate')) {
          activation = request;
          return json(200, workflow(_github.id, _github.name, active: true));
        }
        return _list([_github], request);
      }),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();

    expect(activation!.method, 'POST');
    expect(activation!.url.path, '/api/workflows/${_github.id}/activate');
    expect(tester.widget<Switch>(find.byType(Switch)).value, isTrue);
    expect(find.text('Active'), findsOneWidget);
  });

  testWidgets('the switch deactivates a workflow', (tester) async {
    await tester.pumpWidget(
      await _app((request) async {
        if (request.url.path.endsWith('/deactivate')) {
          return json(200, workflow(_gmail.id, _gmail.name));
        }
        return _list([_gmail], request);
      }),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();

    expect(tester.widget<Switch>(find.byType(Switch)).value, isFalse);
  });

  testWidgets('an activation refused for an unlinked service says which one', (
    tester,
  ) async {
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
        return _list([_github], request);
      }),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byType(Switch));
    await tester.pumpAndSettle();

    expect(
      find.text('Link github on the web before turning this workflow on.'),
      findsOneWidget,
    );
    expect(tester.widget<Switch>(find.byType(Switch)).value, isFalse);
  });

  testWidgets('an unreachable server can be retried', (tester) async {
    var calls = 0;
    await tester.pumpWidget(
      await _app((request) async {
        calls++;
        if (calls == 1) throw http.ClientException('offline');
        return _list([_github], request);
      }),
    );
    await tester.pumpAndSettle();

    expect(
      find.text(
        'The server cannot be reached. Check the address and your connection.',
      ),
      findsOneWidget,
    );

    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();

    expect(find.text('Issues to Discord'), findsOneWidget);
  });

  testWidgets('an empty list says where workflows are made', (tester) async {
    await tester.pumpWidget(await _app((request) => _list([], request)));
    await tester.pumpAndSettle();

    expect(
      find.text('No workflow yet. Create one on the web.'),
      findsOneWidget,
    );
  });

  testWidgets('an expired session goes back to sign-in', (tester) async {
    await tester.pumpWidget(
      await _app((_) async => apiError(401, 'unauthenticated')),
    );
    await tester.pumpAndSettle();

    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
  });

  testWidgets('signing out goes back to sign-in', (tester) async {
    await tester.pumpWidget(
      await _app((request) async {
        if (request.method == 'DELETE') return http.Response('', 204);
        return _list([_github], request);
      }),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byTooltip('Sign out'));
    await tester.pumpAndSettle();

    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
  });

  testWidgets('the list follows a French device', (tester) async {
    tester.platformDispatcher.localesTestValue = const [Locale('fr')];
    addTearDown(tester.platformDispatcher.clearLocalesTestValue);
    await tester.pumpWidget(
      await _app((request) => _list([_github, _paused], request)),
    );
    await tester.pumpAndSettle();

    expect(find.text('Inactif'), findsOneWidget);
    expect(
      find.text('En pause : reconnectez un service sur le web'),
      findsOneWidget,
    );
  });

  testWidgets('the list meets the accessibility guidelines', (tester) async {
    final handle = tester.ensureSemantics();
    try {
      await tester.pumpWidget(
        await _app((request) => _list([_github, _gmail, _paused], request)),
      );
      await tester.pumpAndSettle();

      await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
      await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
      await expectLater(tester, meetsGuideline(textContrastGuideline));
    } finally {
      handle.dispose();
    }
  });
}
