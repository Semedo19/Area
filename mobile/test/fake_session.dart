import 'dart:convert';

import 'package:area_api/api.dart';
import 'package:area_mobile/session/oidc_browser.dart';
import 'package:area_mobile/session/session.dart';
import 'package:area_mobile/session/token_store.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

/// A token store kept in memory, in place of the Android encrypted storage.
class MemoryTokenStore implements TokenStore {
  MemoryTokenStore([this.token]);

  String? token;

  @override
  Future<String?> read() async => token;

  @override
  Future<void> write(String token) async => this.token = token;

  @override
  Future<void> delete() async => token = null;
}

/// A browser that never shows a page, in place of the one of the device: it
/// keeps the address of the page, and comes back with what [onOpen] gives.
class FakeOidcBrowser implements OidcBrowser {
  FakeOidcBrowser(this.onOpen);

  /// Comes back with [fragment], as the callback of the server does.
  FakeOidcBrowser.returning(String fragment)
    : this(() async => Uri.parse('eu.area.mobile://auth/callback#$fragment'));

  final Future<Uri> Function() onOpen;
  final opened = <Uri>[];

  @override
  Future<Uri> open(Uri page) {
    opened.add(page);
    return onOpen();
  }
}

/// A fake server answering [handler]. The answers are built from the models
/// generated from the contract, never written by hand.
MockClient fakeServer(
  Future<http.Response> Function(http.Request request) handler,
) => MockClient(handler);

/// A JSON answer of the contract.
http.Response json(int status, Object? body) => http.Response.bytes(
  utf8.encode(jsonEncode(body)),
  status,
  headers: {'content-type': 'application/json; charset=utf-8'},
);

/// An ApiError answer.
http.Response apiError(int status, String code) =>
    json(status, ApiError(code: ApiErrorCode.fromJson(code)!, message: code));

/// A workflow of the contract, with only what the list shows.
Workflow workflow(
  String id,
  String name, {
  bool active = false,
  bool paused = false,
}) => Workflow(
  id: id,
  version: 1,
  name: name,
  active: active,
  paused: paused,
  pausePolicy: PausePolicy.process,
  nextNodeSeq: 2,
  trigger: TriggerNode(type: 'github.issue_opened', params: {}),
  reactions: [
    ReactionNode(id: 'node_1', type: 'discord.send_message', params: {}),
  ],
  createdAt: DateTime.utc(2026, 12, 9),
  updatedAt: DateTime.utc(2026, 12, 9),
);

/// A session on [settings], talking to [server].
Future<Session> fakeSession(
  ServerSettings settings, {
  String? token,
  MockClient? server,
  MemoryTokenStore? store,
  OidcBrowser? browser,
}) => Session.load(
  settings,
  store ?? MemoryTokenStore(token),
  browser:
      browser ??
      FakeOidcBrowser(() async => throw StateError('unexpected browser')),
  httpClient:
      server ?? fakeServer((_) async => throw StateError('unexpected call')),
);
