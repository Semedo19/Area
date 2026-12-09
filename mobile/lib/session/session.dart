import 'dart:async';

import 'package:area_api/api.dart';
import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;

import '../api/api_client.dart';
import '../api/api_failure.dart';
import '../settings/server_settings.dart';
import 'token_store.dart';

/// The signed-in session of the mobile client (ADR 0008): a bearer token,
/// obtained by `POST /auth/token` and kept in encrypted storage.
///
/// Every call to the API goes through [call] or [callWithoutResult], so that a
/// session the server no longer accepts (401) signs the user out. Changing the
/// server address also signs out: the token belongs to the other server.
class Session extends ChangeNotifier {
  Session._(this._settings, this._store, this._http, this._token)
    : _address = _settings.address {
    _settings.addListener(_onSettingsChanged);
  }

  /// Loads the saved token. A storage that cannot be read starts signed out.
  static Future<Session> load(
    ServerSettings settings,
    TokenStore store, {
    http.Client? httpClient,
  }) async {
    String? token;
    try {
      token = await store.read();
    } on Exception {
      token = null;
    }
    return Session._(settings, store, httpClient ?? defaultHttpClient(), token);
  }

  final ServerSettings _settings;
  final TokenStore _store;
  final http.Client _http;
  String? _token;
  String? _address;
  ApiClient? _client;

  bool get signedIn => _token != null;

  /// The client of the saved server, with the current session. One network
  /// client serves the whole app, and the token is read before each call.
  ApiClient get _api {
    final address = _settings.address;
    if (address == null) {
      throw StateError('no server address saved');
    }
    if (_client == null || _client!.basePath != '$address$apiPrefix') {
      _client = buildApiClient(
        address,
        sessionToken: () => _token,
        httpClient: _http,
      );
    }
    return _client!;
  }

  /// Opens a session. Throws an [ApiFailure] if the server refuses it.
  Future<void> signIn(String email, String password) async {
    final session = await callApi(
      (abort) => AuthApi(_api).createToken(
        Credentials(email: email, password: password),
        abortTrigger: abort,
      ),
    );
    _token = session.token;
    try {
      await _store.write(session.token);
    } on Exception {
      // Signed in for this launch only: the next one asks again.
    }
    notifyListeners();
  }

  /// Closes the session, on the server when it answers, and on the device in
  /// any case.
  Future<void> signOut() async {
    if (_token != null) {
      try {
        await callApiWithoutResult(
          (abort) => AuthApi(_api).deleteSession(abortTrigger: abort),
        );
      } on ApiFailure {
        // The device forgets the session even if the server cannot be told.
      }
    }
    await _forget();
  }

  /// Calls the API with the session. A 401 signs out, then rethrows.
  /// [operation] passes `abort` to the generated method as its abortTrigger.
  Future<T> call<T extends Object>(
    Future<T?> Function(ApiClient api, Future<void> abort) operation,
  ) => _signOutWhenRejected(() => callApi((abort) => operation(_api, abort)));

  /// [call] for an operation that answers no body.
  Future<void> callWithoutResult(
    Future<void> Function(ApiClient api, Future<void> abort) operation,
  ) => _signOutWhenRejected(
    () => callApiWithoutResult((abort) => operation(_api, abort)),
  );

  Future<R> _signOutWhenRejected<R>(Future<R> Function() run) async {
    try {
      return await run();
    } on ServerError catch (failure) {
      if (failure.status == 401) {
        await _forget();
      }
      rethrow;
    }
  }

  Future<void> _forget() async {
    if (_token == null) return;
    _token = null;
    try {
      await _store.delete();
    } on Exception {
      // Nothing more to do: the token is no longer used by this launch.
    }
    notifyListeners();
  }

  void _onSettingsChanged() {
    if (_settings.address != _address) {
      _address = _settings.address;
      unawaited(_forget());
    }
  }

  @override
  void dispose() {
    _settings.removeListener(_onSettingsChanged);
    _http.close();
    super.dispose();
  }
}
