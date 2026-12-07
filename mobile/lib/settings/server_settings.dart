import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Why a server address was refused.
enum ServerAddressError { empty, invalid }

/// Checks a server address typed by the user.
///
/// Returns `null` when the address is usable: an absolute `http` or `https`
/// URL with a host, and nothing after the path (no query, no fragment).
ServerAddressError? validateServerAddress(String input) {
  final value = input.trim();
  if (value.isEmpty) {
    return ServerAddressError.empty;
  }
  final uri = Uri.tryParse(value);
  if (uri == null ||
      !(uri.scheme == 'http' || uri.scheme == 'https') ||
      uri.host.isEmpty ||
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
/// It is not a secret, so it goes to `shared_preferences`. The session token
/// will use Android's encrypted storage instead (ADR 0008).
class ServerSettings extends ChangeNotifier {
  ServerSettings(this._prefs);

  static const _key = 'server_address';

  final SharedPreferences _prefs;

  static Future<ServerSettings> load() async =>
      ServerSettings(await SharedPreferences.getInstance());

  /// The saved address, or `null` if the user has not set one yet.
  String? get address => _prefs.getString(_key);

  /// Validates, normalizes and saves [input]. Throws [ArgumentError] when
  /// [validateServerAddress] refuses it.
  Future<void> setAddress(String input) async {
    final error = validateServerAddress(input);
    if (error != null) {
      throw ArgumentError.value(input, 'input', error.name);
    }
    await _prefs.setString(_key, normalizeServerAddress(input));
    notifyListeners();
  }
}
