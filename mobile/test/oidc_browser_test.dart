import 'package:area_mobile/api/api_failure.dart';
import 'package:area_mobile/session/oidc_browser.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

final _page = Uri.parse('https://accounts.example.com/authorize?state=s');

/// Answers the calls of the plugin in place of its Android side.
void _plugin(Future<Object?> Function(MethodCall call) handler) {
  const channel = MethodChannel('flutter_web_auth_2');
  final messenger =
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  messenger.setMockMethodCallHandler(channel, handler);
  addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('opens the page and gives the address of the return', () async {
    MethodCall? sent;
    _plugin((call) async {
      sent = call;
      return 'eu.area.mobile://auth/callback#state=s&code=c';
    });

    final back = await const DeviceOidcBrowser().open(_page);

    final arguments = sent!.arguments as Map<Object?, Object?>;
    expect(arguments['url'], _page.toString());
    // The scheme that the Android manifest declares.
    expect(arguments['callbackUrlScheme'], 'eu.area.mobile');
    expect(back.fragment, 'state=s&code=c');
  });

  test('an address that cannot be read is an unexpected answer', () async {
    // Any app can open one. Android accepts this port, Dart does not.
    _plugin((_) async => 'eu.area.mobile://auth:x/callback#state=s&code=c');

    await expectLater(
      const DeviceOidcBrowser().open(_page),
      throwsA(isA<UnexpectedAnswer>()),
    );
  });

  test('a page closed by the user is a cancellation', () async {
    _plugin((_) async => throw PlatformException(code: 'CANCELED'));

    await expectLater(
      const DeviceOidcBrowser().open(_page),
      throwsA(isA<OidcCancelled>()),
    );
  });

  for (final code in ['NO_BROWSER', 'SECURITY_EXCEPTION', 'FAILED']) {
    test('$code says that no browser could be used', () async {
      _plugin((_) async => throw PlatformException(code: code));

      await expectLater(
        const DeviceOidcBrowser().open(_page),
        throwsA(isA<OidcBrowserFailed>()),
      );
    });
  }
}
