import 'dart:async';
import 'dart:convert';

import 'package:area_api/api.dart';
import 'package:area_mobile/api/api_failure.dart';
import 'package:area_mobile/app.dart';
import 'package:area_mobile/session/oidc_browser.dart';
import 'package:area_mobile/session/session.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';

import 'fake_preferences.dart';
import 'fake_session.dart';

const _page = 'https://accounts.example.com/authorize?state=s-1';

Future<ServerSettings> _settings() {
  useInMemoryPreferences({'server_address': 'https://area.test'});
  return ServerSettings.load();
}

/// A server with OIDC, that keeps the [requests] it gets.
Future<http.Response> Function(http.Request) _server({
  List<http.Request>? requests,
  http.Response? authorize,
  http.Response? token,
}) => (request) async {
  requests?.add(request);
  return switch ((request.method, request.url.path)) {
    ('POST', '/api/auth/oidc/authorize') =>
      authorize ??
          json(200, OidcAuthorization(authorizationUrl: _page, binding: 'b-1')),
    ('POST', '/api/auth/oidc/token') =>
      token ?? json(200, SessionToken(token: 'tok-1')),
    ('GET', '/api/workflows') => json(200, <Object>[]),
    _ => apiError(404, 'not_found'),
  };
};

Future<Session> _session(
  FakeOidcBrowser browser, {
  MemoryTokenStore? store,
  ServerSettings? settings,
  Future<http.Response> Function(http.Request)? server,
}) async => fakeSession(
  settings ?? await _settings(),
  store: store,
  browser: browser,
  server: fakeServer(server ?? _server()),
);

void main() {
  group('the session', () {
    test('opens with the state, the code and the binding secret', () async {
      final requests = <http.Request>[];
      final store = MemoryTokenStore();
      final browser = FakeOidcBrowser.returning('state=s-1&code=c%2F1');
      final session = await _session(
        browser,
        store: store,
        server: _server(requests: requests),
      );

      await session.signInWithOidc();

      expect(browser.opened, [Uri.parse(_page)]);
      expect(jsonDecode(requests.first.body), {'client': 'mobile'});
      expect(jsonDecode(requests.last.body), {
        'state': 's-1',
        'code': 'c/1',
        'binding': 'b-1',
      });
      expect(session.signedIn, isTrue);
      expect(store.token, 'tok-1');
    });

    test('a refusal at the provider ends the sign-in there', () async {
      final requests = <http.Request>[];
      final session = await _session(
        FakeOidcBrowser.returning('error=server_error'),
        server: _server(requests: requests),
      );

      await expectLater(
        session.signInWithOidc(),
        throwsA(
          isA<OidcRefused>().having((f) => f.code, 'code', 'server_error'),
        ),
      );
      expect(requests, hasLength(1));
      expect(session.signedIn, isFalse);
    });

    test('a refusal by the user is a cancellation', () async {
      final session = await _session(
        FakeOidcBrowser.returning('error=access_denied'),
      );

      await expectLater(
        session.signInWithOidc(),
        throwsA(isA<OidcCancelled>()),
      );
    });

    for (final back in [
      'eu.area.mobile://auth/callback',
      'eu.area.mobile://auth/callback#state=s-1',
      'eu.area.mobile://auth/callback#code=c-1',
      'eu.area.mobile://auth/callback#state=%FF&code=c-1',
      'eu.area.mobile://subscriptions/callback#state=s-1&code=c-1',
      'eu.area.mobile://auth/other#state=s-1&code=c-1',
    ]) {
      test('the return $back is not completed', () async {
        final requests = <http.Request>[];
        final session = await _session(
          FakeOidcBrowser(() async => Uri.parse(back)),
          server: _server(requests: requests),
        );

        await expectLater(
          session.signInWithOidc(),
          throwsA(isA<UnexpectedAnswer>()),
        );
        expect(requests, hasLength(1));
      });
    }

    for (final (name, answer) in [
      ('without a binding secret', OidcAuthorization(authorizationUrl: _page)),
      (
        'with a page in clear',
        OidcAuthorization(
          authorizationUrl: 'http://accounts.example.com/',
          binding: 'b-1',
        ),
      ),
      (
        'with an address for another app',
        OidcAuthorization(authorizationUrl: 'intent://x', binding: 'b-1'),
      ),
    ]) {
      test('an answer $name opens no browser', () async {
        final browser = FakeOidcBrowser.returning('state=s-1&code=c-1');
        final session = await _session(
          browser,
          server: _server(authorize: json(200, answer)),
        );

        await expectLater(
          session.signInWithOidc(),
          throwsA(isA<UnexpectedAnswer>()),
        );
        expect(browser.opened, isEmpty);
      });
    }

    test('a server changed meanwhile never gives its session', () async {
      final settings = await _settings();
      final store = MemoryTokenStore();
      final requests = <http.Request>[];
      final session = await _session(
        FakeOidcBrowser(() async {
          await settings.setAddress('https://other.test');
          return Uri.parse('eu.area.mobile://auth/callback#state=s-1&code=c-1');
        }),
        settings: settings,
        store: store,
        server: _server(requests: requests),
      );

      await expectLater(
        session.signInWithOidc(),
        throwsA(isA<ServerChanged>()),
      );
      // The state and the code never leave for the other server.
      expect(requests, hasLength(1));
      expect(session.signedIn, isFalse);
      expect(store.token, isNull);
    });

    for (final (path, pages) in [
      ('/api/auth/oidc/authorize', 0),
      ('/api/auth/oidc/token', 1),
    ]) {
      test('a server changed during $path never gives its session', () async {
        final settings = await _settings();
        final store = MemoryTokenStore();
        final requests = <http.Request>[];
        final answer = _server(requests: requests);
        final browser = FakeOidcBrowser.returning('state=s-1&code=c-1');
        final session = await _session(
          browser,
          settings: settings,
          store: store,
          server: (request) async {
            if (request.url.path == path) {
              await settings.setAddress('https://other.test');
            }
            return answer(request);
          },
        );

        await expectLater(
          session.signInWithOidc(),
          throwsA(isA<ServerChanged>()),
        );
        expect(browser.opened, hasLength(pages));
        expect(requests.last.url.path, path);
        expect(session.signedIn, isFalse);
        expect(store.token, isNull);
      });
    }
  });

  group('the sign-in screen', () {
    final google = find.text('Continue with Google');

    Future<void> start(WidgetTester tester, Session session) async {
      await tester.pumpWidget(
        AreaApp(settings: await _settings(), session: session),
      );
      await tester.pumpAndSettle();
    }

    testWidgets('leads to the workflows, without an email or a password', (
      tester,
    ) async {
      await start(
        tester,
        await _session(FakeOidcBrowser.returning('state=s-1&code=c-1')),
      );

      await tester.tap(google);
      await tester.pumpAndSettle();

      expect(find.text('Workflows'), findsOneWidget);
    });

    testWidgets('lets one sign-in run at a time', (tester) async {
      final back = Completer<Uri>();
      await start(tester, await _session(FakeOidcBrowser(() => back.future)));

      await tester.tap(google);
      await tester.pump();

      expect(
        tester
            .widget<OutlinedButton>(
              find.ancestor(of: google, matching: find.byType(OutlinedButton)),
            )
            .onPressed,
        isNull,
      );
      expect(
        tester.widget<FilledButton>(find.byType(FilledButton)).onPressed,
        isNull,
      );

      back.completeError(const OidcCancelled());
      await tester.pumpAndSettle();
      expect(
        find.text('Signing in with Google was cancelled.'),
        findsOneWidget,
      );
      expect(
        tester.widget<FilledButton>(find.byType(FilledButton)).onPressed,
        isNotNull,
      );
    });

    testWidgets('explains a server without OIDC, and opens no browser', (
      tester,
    ) async {
      final browser = FakeOidcBrowser.returning('state=s-1&code=c-1');
      await start(
        tester,
        await _session(
          browser,
          server: _server(authorize: apiError(404, 'not_found')),
        ),
      );

      await tester.tap(google);
      await tester.pumpAndSettle();

      expect(
        find.textContaining(
          'This server does not offer signing in with Google.',
        ),
        findsOneWidget,
      );
      expect(browser.opened, isEmpty);
    });

    for (final (status, code, message) in [
      (409, 'email_already_registered', 'An account already uses this email'),
      (400, 'invalid_oauth_state', 'This sign-in has expired.'),
      (400, 'oauth_exchange_failed', 'Google could not confirm who you are.'),
      (
        503,
        'identity_provider_unavailable',
        'Google is temporarily unavailable.',
      ),
      (429, 'too_many_requests', 'Too many attempts.'),
    ]) {
      testWidgets('explains $code', (tester) async {
        await start(
          tester,
          await _session(
            FakeOidcBrowser.returning('state=s-1&code=c-1'),
            server: _server(token: apiError(status, code)),
          ),
        );

        await tester.tap(google);
        await tester.pumpAndSettle();

        expect(find.textContaining(message), findsOneWidget);
      });
    }

    testWidgets('explains a refusal of the provider and a missing browser', (
      tester,
    ) async {
      final failures = <Exception>[
        const OidcRefused('server_error'),
        const OidcRefused('temporarily_unavailable'),
        const OidcBrowserFailed(),
      ];
      await start(
        tester,
        await _session(FakeOidcBrowser(() async => throw failures.removeAt(0))),
      );

      for (final message in [
        'Google refused the sign-in.',
        'Google is temporarily unavailable.',
        'No browser could be opened.',
      ]) {
        await tester.tap(google);
        await tester.pumpAndSettle();
        expect(find.textContaining(message), findsOneWidget);
      }
    });
  });
}
