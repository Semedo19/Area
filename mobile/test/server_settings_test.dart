import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fake_preferences.dart';

void main() {
  group('validateServerAddress', () {
    test('accepts http and https addresses', () {
      expect(validateServerAddress('https://area.example.com'), isNull);
      expect(validateServerAddress('http://10.0.2.2:8080'), isNull);
      expect(
        validateServerAddress('  https://area.example.com/api/  '),
        isNull,
      );
    });

    test('refuses an empty address', () {
      expect(validateServerAddress(''), ServerAddressError.empty);
      expect(validateServerAddress('   '), ServerAddressError.empty);
    });

    test('refuses malformed addresses', () {
      for (final input in [
        'area.example.com',
        'ftp://area.example.com',
        'https://',
        'https://area.example.com?debug=1',
        'https://area.example.com#top',
        'http//area.example.com',
        'https://user:secret@area.example.com',
        'https://user@area.example.com',
      ]) {
        expect(
          validateServerAddress(input),
          ServerAddressError.invalid,
          reason: input,
        );
      }
    });
  });

  test('normalizeServerAddress trims spaces and trailing slashes', () {
    expect(
      normalizeServerAddress(' https://area.example.com/api// '),
      'https://area.example.com/api',
    );
  });

  group('ServerSettings', () {
    setUp(useInMemoryPreferences);

    test('has no address before the first save', () async {
      final settings = await ServerSettings.load();
      expect(settings.address, isNull);
    });

    test('keeps the saved address across launches', () async {
      final first = await ServerSettings.load();
      await first.setAddress('https://area.example.com/');

      final second = await ServerSettings.load();
      expect(second.address, 'https://area.example.com');
    });

    test('notifies listeners on save', () async {
      final settings = await ServerSettings.load();
      var notified = 0;
      settings.addListener(() => notified++);

      await settings.setAddress('https://area.example.com');
      expect(notified, 1);
    });

    test('refuses an invalid address and keeps the previous one', () async {
      final settings = await ServerSettings.load();
      await settings.setAddress('https://area.example.com');

      await expectLater(
        settings.setAddress('not an address'),
        throwsArgumentError,
      );
      expect(settings.address, 'https://area.example.com');
    });

    test('a failed write is reported and keeps the previous address', () async {
      useFailingPreferences({'server_address': 'https://old.test'});
      final settings = await ServerSettings.load();
      var notified = 0;
      settings.addListener(() => notified++);

      await expectLater(
        settings.setAddress('https://new.test'),
        throwsStateError,
      );
      expect(settings.address, 'https://old.test');
      expect(notified, 0);
    });
  });
}
