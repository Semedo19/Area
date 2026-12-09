import 'dart:async';
import 'dart:convert';

import 'package:area_api/api.dart';
import 'package:area_mobile/api/api_client.dart';
import 'package:area_mobile/api/api_failure.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

const _json = {'content-type': 'application/json; charset=utf-8'};

ApiClient clientOf(MockClient server) =>
    buildApiClient('https://area.example', httpClient: server);

/// A server that answers [status] with [body], as JSON like the real one.
MockClient answering(int status, Object body, {Map<String, String>? headers}) =>
    MockClient(
      (_) async => http.Response.bytes(
        utf8.encode(body is String ? body : jsonEncode(body)),
        status,
        headers: headers ?? _json,
      ),
    );

/// Calls GET /me through [callApi] against [server], and returns the failure.
Future<ApiFailure> failureOf(MockClient server, {Duration? timeout}) async {
  try {
    await callApi(
      (abort) => AuthApi(clientOf(server)).getMe(abortTrigger: abort),
      timeout: timeout ?? responseTimeout,
    );
  } on ApiFailure catch (failure) {
    return failure;
  }
  fail('the call should have failed');
}

void main() {
  group('error answers', () {
    test('a network failure is unreachable, not a 400 of the server', () async {
      final failure = await failureOf(
        MockClient((_) async => throw http.ClientException('no route to host')),
      );

      expect(failure, isA<ServerUnreachable>());
    });

    test('no answer within the timeout is unreachable', () async {
      final failure = await failureOf(
        MockClient((_) async {
          await Future<void>.delayed(const Duration(seconds: 1));
          return http.Response('{}', 200, headers: _json);
        }),
        timeout: const Duration(milliseconds: 20),
      );

      expect(failure, isA<ServerUnreachable>());
    });

    test('a call past the timeout aborts its request', () async {
      final abort = Completer<Future<void>>();

      await expectLater(
        callApi<Object>((trigger) {
          abort.complete(trigger);
          return Completer<Object?>().future;
        }, timeout: const Duration(milliseconds: 20)),
        throwsA(isA<ServerUnreachable>()),
      );
      await expectLater(await abort.future, completes);
    });

    test('a call answered in time is not aborted', () async {
      var aborted = false;

      await callApi<Object>((trigger) {
        unawaited(trigger.then((_) => aborted = true));
        return Future.value(Object());
      });
      await Future<void>.delayed(Duration.zero);

      expect(aborted, isFalse);
    });

    test('an ApiError keeps its status, code and message', () async {
      final failure = await failureOf(
        answering(401, {'code': 'unauthenticated', 'message': 'no session'}),
      );

      expect(
        failure,
        isA<ServerError>()
            .having((f) => f.status, 'status', 401)
            .having((f) => f.code, 'code', 'unauthenticated')
            .having((f) => f.message, 'message', 'no session'),
      );
    });

    test('a code unknown to this build still decodes', () async {
      final failure = await failureOf(
        answering(409, {'code': 'added_by_a_newer_server', 'message': ''}),
      );

      expect(
        failure,
        isA<ServerError>().having(
          (f) => f.code,
          'code',
          'added_by_a_newer_server',
        ),
      );
    });

    test('a 422 lists every broken rule, accents included', () async {
      final failure = await failureOf(
        answering(422, {
          'errors': [
            {
              'code': 'unknown_key',
              'path': 'node_2.params.text',
              'args': {'ref': 'trigger.été'},
            },
            {'code': 'name_empty', 'path': 'name'},
          ],
        }),
      );

      expect(failure, isA<RequestRejected>());
      final errors = (failure as RequestRejected).errors;
      expect(errors.map((e) => e.code), ['unknown_key', 'name_empty']);
      expect(errors.first.path, 'node_2.params.text');
      expect(errors.first.args, {'ref': 'trigger.été'});
      expect(errors.last.args, isEmpty);
    });

    test('a 422 without any readable error is unexpected', () async {
      final failure = await failureOf(
        answering(422, {
          'errors': [
            {'what': 'is this'},
          ],
        }),
      );

      expect(
        failure,
        isA<UnexpectedAnswer>().having((f) => f.status, 'status', 422),
      );
    });

    test(
      'an answer outside the contract is unexpected, with its status',
      () async {
        final failure = await failureOf(
          answering(
            404,
            '404 page not found',
            headers: {'content-type': 'text/plain'},
          ),
        );

        expect(
          failure,
          isA<UnexpectedAnswer>().having((f) => f.status, 'status', 404),
        );
      },
    );

    test('a decoding failure reported as a 500 is not a network failure', () {
      final failure = ApiFailure.from(
        ApiException.withInner(
          500,
          'Exception during deserialization.',
          Exception('bad'),
          null,
        ),
      );

      expect(
        failure,
        isA<UnexpectedAnswer>().having((f) => f.status, 'status', 500),
      );
    });
  });

  group('successful answers this build cannot read', () {
    test(
      'an enum value unknown to this build is unexpected, not a crash',
      () async {
        final api = SubscriptionsApi(
          clientOf(
            answering(200, [
              {'service': 'github', 'state': 'revoked'},
            ]),
          ),
        );

        await expectLater(
          callApi((abort) => api.listSubscriptions(abortTrigger: abort)),
          throwsA(
            isA<UnexpectedAnswer>().having(
              (f) => f.cause,
              'cause',
              isA<TypeError>(),
            ),
          ),
        );
      },
    );

    test('a page that is not JSON is unexpected, not a crash', () async {
      final api = AuthApi(
        clientOf(
          answering(
            200,
            '<html>Wi-Fi login</html>',
            headers: {'content-type': 'text/html'},
          ),
        ),
      );

      await expectLater(
        callApi((abort) => api.getMe(abortTrigger: abort)),
        throwsA(isA<UnexpectedAnswer>()),
      );
    });
  });

  group('successful answers', () {
    test('callApi returns the decoded result', () async {
      final api = SubscriptionsApi(
        clientOf(
          answering(200, [
            {'service': 'github', 'state': 'needs_reconnect'},
          ]),
        ),
      );

      final subscriptions = await callApi(
        (abort) => api.listSubscriptions(abortTrigger: abort),
      );

      expect(subscriptions.single.state, SubscriptionState.needsReconnect);
    });

    test('callApiWithoutResult accepts an answer without body', () async {
      final api = AuthApi(
        clientOf(MockClient((_) async => http.Response('', 204))),
      );

      await callApiWithoutResult(
        (abort) => api.deleteSession(abortTrigger: abort),
      );
    });
  });
}
