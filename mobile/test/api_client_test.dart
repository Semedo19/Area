import 'dart:convert';
import 'dart:io';

import 'package:area_mobile/api/api_client.dart';
import 'package:area_mobile/api/api_failure.dart';
import 'package:area_api/api.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

// A catalogue with one service, in the shape of ADR 0012.
const _about = {
  'schema_version': '1.0',
  'languages': ['fr', 'en'],
  'services': [
    {
      'id': 'github',
      'name': {'en': 'GitHub', 'fr': 'GitHub'},
      'description': {'en': 'Code hosting', 'fr': 'Hébergement de code'},
      'subscription': 'oauth2',
      'actions': [
        {
          'id': 'github.issue_opened',
          'name': {'en': 'New issue', 'fr': 'Nouvelle issue'},
          'description': {
            'en': 'An issue is opened',
            'fr': 'Une issue est ouverte',
          },
          'deprecated': false,
          'params': [],
          'outputs': [
            {
              'id': 'title',
              'type': 'string',
              'optional': false,
              'name': {'en': 'Title', 'fr': 'Titre'},
            },
          ],
        },
      ],
      'reactions': [],
    },
  ],
  'condition_operators': {
    'string': [
      {
        'id': 'equals',
        'operand': true,
        'name': {'en': 'equals', 'fr': 'égal à'},
        'description': {'en': 'Same text', 'fr': 'Même texte'},
      },
    ],
  },
};

void main() {
  late http.Request sent;

  MockClient serverAnswering(int status, Object body) =>
      MockClient((request) async {
        sent = request;
        return http.Response(
          jsonEncode(body),
          status,
          headers: {'content-type': 'application/json; charset=utf-8'},
        );
      });

  test(
    'calls the server address under /api and decodes the catalogue',
    () async {
      final client = buildApiClient(
        'http://192.168.1.20:8080',
        httpClient: serverAnswering(200, _about),
      );

      final about = await CatalogueApi(client).getAbout();

      expect(sent.url.toString(), 'http://192.168.1.20:8080/api/about.json');
      expect(sent.headers.containsKey('authorization'), isFalse);
      expect(about!.schemaVersion, '1.0');
      expect(about.services.single.actions.single.id, 'github.issue_opened');
      expect(about.services.single.name['fr'], 'GitHub');
      expect(about.conditionOperators['string']!.single.id, 'equals');
    },
  );

  test('sends the session as a bearer token', () async {
    final client = buildApiClient(
      'https://area.example',
      sessionToken: () => 'session-token',
      httpClient: serverAnswering(200, {
        'id': '3f1c8e2a-5b7d-4c1e-9a2b-6d4e8f0a1b2c',
        'email': 'user@example.com',
        'created_at': '2026-12-08T10:00:00Z',
        'identity_linked': false,
      }),
    );

    final me = await AuthApi(client).getMe();

    expect(sent.url.toString(), 'https://area.example/api/me');
    expect(sent.headers['authorization'], 'Bearer session-token');
    expect(me!.email, 'user@example.com');
  });

  test('the default network client bounds the connection time', () {
    expect(defaultHttpClient(), isA<NoRedirectClient>());
    expect(connectingClient().connectionTimeout, connectTimeout);
  });

  // On real sockets: a mock client would not follow a redirection anyway.
  group('a redirection is an error, and its target is never called', () {
    for (final status in [301, 302, 303, 307, 308]) {
      test('$status', () async {
        final calls = <String>[];
        final target = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
        final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
        addTearDown(() async {
          await target.close(force: true);
          await server.close(force: true);
        });
        target.listen((request) {
          calls.add('target');
          request.response.close();
        });
        server.listen((request) {
          calls.add('${request.method} ${request.uri.path}');
          request.response
            ..statusCode = status
            ..headers.set('location', 'http://127.0.0.1:${target.port}/')
            ..close();
        });
        final client = buildApiClient(
          'http://127.0.0.1:${server.port}',
          sessionToken: () => 'session-token',
        );
        addTearDown(client.client.close);
        final refused = throwsA(
          isA<UnexpectedAnswer>().having((e) => e.status, 'status', status),
        );

        await expectLater(
          callApi((abort) => AuthApi(client).getMe(abortTrigger: abort)),
          refused,
        );
        // Without a body to decode, it would pass for a success.
        await expectLater(
          callApiWithoutResult(
            (abort) => AuthApi(client).deleteSession(abortTrigger: abort),
          ),
          refused,
        );

        expect(calls, ['GET /api/me', 'DELETE /api/auth/session']);
      });
    }
  });
}
