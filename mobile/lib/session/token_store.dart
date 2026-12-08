import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Where the session token is kept between two launches of the app.
abstract interface class TokenStore {
  Future<String?> read();
  Future<void> write(String token);
  Future<void> delete();
}

/// The Android encrypted storage that ADR 0008 requires: the token is
/// encrypted with a key that never leaves the Android Keystore.
class SecureTokenStore implements TokenStore {
  const SecureTokenStore();

  static const _key = 'session_token';
  static const _storage = FlutterSecureStorage();

  @override
  Future<String?> read() => _storage.read(key: _key);

  @override
  Future<void> write(String token) => _storage.write(key: _key, value: token);

  @override
  Future<void> delete() => _storage.delete(key: _key);
}
