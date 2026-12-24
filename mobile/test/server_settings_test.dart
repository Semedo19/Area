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

  group('http:// goes to a local address only (ADR 0024)', () {
    const local = [
      'localhost',
      'LOCALHOST',
      '127.0.0.1',
      '127.255.255.255',
      '[::1]',
      '[0:0:0:0:0:0:0:1]',
      '10.0.0.0',
      '10.0.2.2',
      '10.255.255.255',
      '172.16.0.0',
      '172.31.255.255',
      '192.168.0.0',
      '192.168.255.255',
      '[fc00::1]',
      '[fdff:ffff::1]',
    ];
    const notLocal = [
      // Public addresses, some just outside a private range.
      '8.8.8.8',
      '126.255.255.255',
      '128.0.0.1',
      '9.255.255.255',
      '11.0.0.0',
      '172.15.255.255',
      '172.32.0.0',
      '192.167.255.255',
      '192.169.0.0',
      '[2001:db8::1]',
      '[fbff::1]',
      '[fe00::1]',
      '[::2]',
      // Names other than localhost.
      'area.example',
      'monpc.local',
      'app.localhost',
      'localhost.example',
      'localhost.',
      '10.0.0.1.example',
      '192.168.1.10.',
      // Link-local, shared range of carriers and VPNs, unspecified.
      '169.254.1.1',
      '[fe80::1]',
      '[fe80::1%25wlan0]',
      '100.64.0.1',
      '0.0.0.0',
      '[::]',
      // IPv4 written in IPv6.
      '[::ffff:192.168.1.10]',
      '[::ffff:7f00:1]',
      '[::127.0.0.1]',
      // IPv4 that is not in canonical dotted form.
      '010.0.0.1',
      '10.0.0.01',
      '10.1',
      '0x0a000001',
      '0xa.0.0.1',
      '167772161',
      '10.0.0.256',
      '10.0.0.1.1',
    ];

    for (final host in local) {
      test('accepts http and https to $host', () {
        expect(validateServerAddress('http://$host:8080'), isNull);
        expect(validateServerAddress('https://$host:8080'), isNull);
      });
    }
    for (final host in notLocal) {
      test('refuses http, not https, to $host', () {
        expect(
          validateServerAddress('http://$host:8080'),
          ServerAddressError.notLocal,
        );
        expect(validateServerAddress('https://$host:8080'), isNull);
      });
    }

    test('reads the scheme whatever its case', () {
      expect(
        validateServerAddress('HTTP://area.example'),
        ServerAddressError.notLocal,
      );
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

    test('a saved address refused since is kept apart, not used', () async {
      useInMemoryPreferences({'server_address': 'http://area.example'});

      final settings = await ServerSettings.load();
      expect(settings.address, isNull);
      expect(settings.refusedAddress, 'http://area.example');

      await settings.setAddress('https://area.example');
      expect(settings.address, 'https://area.example');
      expect(settings.refusedAddress, isNull);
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
