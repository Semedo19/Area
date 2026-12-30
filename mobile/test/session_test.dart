import 'package:area_api/api.dart';
import 'package:area_mobile/api/api_failure.dart';
import 'package:area_mobile/session/session.dart';
import 'package:area_mobile/session/token_store.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;

import 'fake_preferences.dart';
import 'fake_session.dart';

Future<ServerSettings> _settings() {
  useInMemoryPreferences({'server_address': 'https://area.test'});
  return ServerSettings.load();
}

void main() {
  test('signing in keeps the token and sends it as a bearer', () async {
    final requests = <http.Request>[];
    final store = MemoryTokenStore();
    final session = await fakeSession(
      await _settings(),
      store: store,
      server: fakeServer((request) async {
        requests.add(request);
        return switch (request.url.path) {
          '/api/auth/token' => json(200, SessionToken(token: 'tok-1')),
          '/api/workflows' => json(200, <Object>[]),
          _ => apiError(404, 'not_found'),
        };
      }),
    );
    var notified = 0;
    session.addListener(() => notified++);

    await session.signIn('user@example.com', 'secret-password');
    await session.call((api, _) => WorkflowsApi(api).listWorkflows());

    expect(session.signedIn, isTrue);
    expect(store.token, 'tok-1');
    expect(notified, 1);
    expect(requests.first.headers.containsKey('authorization'), isFalse);
    expect(requests.last.headers['authorization'], 'Bearer tok-1');
  });

  test('wrong credentials keep the session closed', () async {
    final store = MemoryTokenStore();
    final session = await fakeSession(
      await _settings(),
      store: store,
      server: fakeServer((_) async => apiError(401, 'invalid_credentials')),
    );

    await expectLater(
      session.signIn('user@example.com', 'wrong'),
      throwsA(
        isA<ServerError>().having((f) => f.code, 'code', 'invalid_credentials'),
      ),
    );
    expect(session.signedIn, isFalse);
    expect(store.token, isNull);
  });

  test('a server changed while signing in never gives its session', () async {
    final settings = await _settings();
    final store = MemoryTokenStore();
    final session = await fakeSession(
      settings,
      store: store,
      server: fakeServer((_) async {
        await settings.setAddress('https://other.test');
        return json(200, SessionToken(token: 'tok-1'));
      }),
    );

    await expectLater(
      session.signIn('user@example.com', 'secret-password'),
      throwsA(isA<ServerChanged>()),
    );
    expect(session.signedIn, isFalse);
    expect(store.token, isNull);
  });

  test('a session the server rejects signs out', () async {
    final store = MemoryTokenStore('expired');
    final session = await fakeSession(
      await _settings(),
      store: store,
      server: fakeServer((_) async => apiError(401, 'unauthenticated')),
    );

    await expectLater(
      session.call((api, _) => WorkflowsApi(api).listWorkflows()),
      throwsA(isA<ServerError>()),
    );
    expect(session.signedIn, isFalse);
    expect(store.token, isNull);
  });

  test('signing out tells the server, then forgets the token', () async {
    http.Request? sent;
    final store = MemoryTokenStore('tok-1');
    final session = await fakeSession(
      await _settings(),
      store: store,
      server: fakeServer((request) async {
        sent = request;
        return http.Response('', 204);
      }),
    );

    await session.signOut();

    expect(sent!.method, 'DELETE');
    expect(sent!.url.path, '/api/auth/session');
    expect(sent!.headers['authorization'], 'Bearer tok-1');
    expect(session.signedIn, isFalse);
    expect(store.token, isNull);
  });

  test('signing out works without the server', () async {
    final store = MemoryTokenStore('tok-1');
    final session = await fakeSession(
      await _settings(),
      store: store,
      server: fakeServer((_) async => throw http.ClientException('offline')),
    );

    await session.signOut();

    expect(session.signedIn, isFalse);
    expect(store.token, isNull);
  });

  test('changing the server address signs out', () async {
    final settings = await _settings();
    final store = MemoryTokenStore('tok-1');
    final session = await fakeSession(settings, store: store);

    await settings.setAddress('https://other.test');
    await pumpEventQueue();

    expect(session.signedIn, isFalse);
    expect(store.token, isNull);
  });

  test('a storage that cannot be read starts signed out', () async {
    final session = await Session.load(await _settings(), _BrokenStore());

    expect(session.signedIn, isFalse);
  });
}

class _BrokenStore implements TokenStore {
  @override
  Future<String?> read() => Future.error(Exception('keystore unavailable'));

  @override
  Future<void> write(String token) async {}

  @override
  Future<void> delete() async {}
}
