import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Why a server address was refused.
enum ServerAddressError { empty, invalid }

/// Checks a server address typed by the user.
///
/// Returns `null` when the address is usable: an absolute `http` or `https`
/// URL with a host, no user name or password, and nothing after the path (no
/// query, no fragment).
///
/// `http://` is accepted here, but only debug and profile builds allow
/// cleartext traffic (ADR 0004): a release build refuses it at the first
/// request.
ServerAddressError? validateServerAddress(String input) {
  final value = input.trim();
  if (value.isEmpty) {
    return ServerAddressError.empty;
  }
  final uri = Uri.tryParse(value);
  if (uri == null ||
      !(uri.scheme == 'http' || uri.scheme == 'https') ||
      uri.host.isEmpty ||
      uri.userInfo.isNotEmpty ||
      uri.hasQuery ||
      uri.hasFragment) {
    return ServerAddressError.invalid;
  }
  return null;
}

/// Server address in the form it is stored: trimmed, without trailing slash.
String normalizeServerAddress(String input) {
  var value = input.trim();
  while (value.endsWith('/')) {
    value = value.substring(0, value.length - 1);
  }
  return value;
}

/// Address of the AREA server, kept on the device between launches.
///
/// It is not a secret (credentials are refused), so it goes to
/// `shared_preferences`. The session token will use Android's encrypted
/// storage instead (ADR 0008).
class ServerSettings extends ChangeNotifier {
  ServerSettings(this._prefs);

  static const _key = 'server_address';

  final SharedPreferencesWithCache _prefs;

  static Future<ServerSettings> load() async => ServerSettings(
    await SharedPreferencesWithCache.create(
      cacheOptions: const SharedPreferencesWithCacheOptions(allowList: {_key}),
    ),
  );

  /// The saved address, or `null` if the user has not set one yet.
  String? get address => _prefs.getString(_key);

  /// Validates, normalizes and saves [input].
  ///
  /// Throws [ArgumentError] when [validateServerAddress] refuses it. If the
  /// device fails to write, the error is rethrown and [address] keeps its
  /// previous value.
  Future<void> setAddress(String input) async {
    final error = validateServerAddress(input);
    if (error != null) {
      throw ArgumentError.value(input, 'input', error.name);
    }
    try {
      await _prefs.setString(_key, normalizeServerAddress(input));
    } catch (_) {
      // The cache is updated before the write: put it back in line with what
      // is really stored.
      await _prefs.reloadCache();
      rethrow;
    }
    notifyListeners();
  }
}
