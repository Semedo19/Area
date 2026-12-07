import 'package:shared_preferences_platform_interface/in_memory_shared_preferences_async.dart';
import 'package:shared_preferences_platform_interface/shared_preferences_async_platform_interface.dart';
import 'package:shared_preferences_platform_interface/types.dart';

/// Replaces the device storage with an in-memory one holding [values].
void useInMemoryPreferences([Map<String, Object> values = const {}]) {
  SharedPreferencesAsyncPlatform.instance =
      InMemorySharedPreferencesAsync.withData(Map.of(values));
}

/// Replaces the device storage with one that reads [values] but fails every
/// write, as a full or broken storage would.
void useFailingPreferences([Map<String, Object> values = const {}]) {
  SharedPreferencesAsyncPlatform.instance = _FailingPreferences(Map.of(values));
}

final class _FailingPreferences extends InMemorySharedPreferencesAsync {
  _FailingPreferences(super.data) : super.withData();

  @override
  Future<bool> setString(
    String key,
    String value,
    SharedPreferencesOptions options,
  ) => Future.error(StateError('storage write failed'));
}
