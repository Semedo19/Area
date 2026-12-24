import 'package:area_mobile/app.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'fake_preferences.dart';
import 'fake_session.dart';

Future<ServerSettings> _settings([Map<String, Object> values = const {}]) {
  useInMemoryPreferences(values);
  return ServerSettings.load();
}

/// The app on [settings], signed out.
Future<AreaApp> _app(ServerSettings settings) async =>
    AreaApp(settings: settings, session: await fakeSession(settings));

Future<void> _openSettings(WidgetTester tester) async {
  await tester.tap(find.byIcon(Icons.settings));
  await tester.pumpAndSettle();
}

Future<void> _meetsAccessibilityGuidelines(WidgetTester tester) async {
  await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
  await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
  await expectLater(tester, meetsGuideline(textContrastGuideline));
}

void main() {
  testWidgets('home says no server is configured yet', (tester) async {
    await tester.pumpWidget(await _app(await _settings()));
    await tester.pumpAndSettle();

    expect(find.text('No server configured yet.'), findsOneWidget);
  });

  testWidgets('saving a valid address leads to the sign-in screen', (
    tester,
  ) async {
    await tester.pumpWidget(await _app(await _settings()));
    await tester.pumpAndSettle();
    await _openSettings(tester);

    await tester.enterText(find.byType(TextFormField), 'https://area.test/');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    expect(find.text('Server address saved.'), findsOneWidget);

    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.text('Server: https://area.test'), findsOneWidget);
  });

  testWidgets('an invalid address shows an error and is not saved', (
    tester,
  ) async {
    final settings = await _settings({'server_address': 'https://old.test'});
    await tester.pumpWidget(await _app(settings));
    await tester.pumpAndSettle();
    await _openSettings(tester);

    await tester.enterText(find.byType(TextFormField), 'area.test');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    expect(
      find.text(
        'Enter a full address starting with http:// or https://, '
        'without user name or password.',
      ),
      findsOneWidget,
    );
    expect(settings.address, 'https://old.test');
  });

  testWidgets('http:// to a public address is refused with its reason', (
    tester,
  ) async {
    final settings = await _settings();
    await tester.pumpWidget(await _app(settings));
    await tester.pumpAndSettle();
    await _openSettings(tester);

    await tester.enterText(find.byType(TextFormField), 'http://area.test');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('http:// is only accepted to a local address'),
      findsOneWidget,
    );
    expect(settings.address, isNull);
  });

  testWidgets('a saved address refused since leads to the settings at launch', (
    tester,
  ) async {
    // Signed in to that server by a previous version of the app: the fake
    // server fails the test on any call.
    final settings = await _settings({'server_address': 'http://area.test'});
    final store = MemoryTokenStore('old-token');
    final session = await fakeSession(settings, store: store);
    await tester.pumpWidget(AreaApp(settings: settings, session: session));
    await tester.pumpAndSettle();

    expect(
      find.text(
        'The saved server address, http://area.test, is no longer accepted.',
      ),
      findsOneWidget,
    );
    expect(
      find.textContaining('http:// is only accepted to a local address'),
      findsOneWidget,
    );

    await tester.tap(find.text('Set the server'));
    await tester.pumpAndSettle();
    expect(
      find.widgetWithText(TextFormField, 'http://area.test'),
      findsOneWidget,
    );
    await tester.enterText(find.byType(TextFormField), 'https://area.test');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();

    // The token of the refused address is not sent to the new one.
    expect(find.text('Server: https://area.test'), findsOneWidget);
    expect(store.token, isNull);
  });

  testWidgets('a failed write shows an error, not a confirmation', (
    tester,
  ) async {
    useFailingPreferences();
    final settings = await ServerSettings.load();
    await tester.pumpWidget(await _app(settings));
    await tester.pumpAndSettle();
    await _openSettings(tester);

    await tester.enterText(find.byType(TextFormField), 'https://area.test');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    expect(
      find.text('The address could not be saved. Try again.'),
      findsOneWidget,
    );
    expect(find.text('Server address saved.'), findsNothing);
    expect(settings.address, isNull);
  });

  testWidgets('the interface follows a French device', (tester) async {
    tester.platformDispatcher.localesTestValue = const [Locale('fr')];
    addTearDown(tester.platformDispatcher.clearLocalesTestValue);

    await tester.pumpWidget(await _app(await _settings()));
    await tester.pumpAndSettle();
    expect(
      find.text('Aucun serveur configuré pour l\'instant.'),
      findsOneWidget,
    );

    await _openSettings(tester);
    expect(find.text('Adresse du serveur'), findsOneWidget);
    expect(find.text('Enregistrer'), findsOneWidget);
  });

  testWidgets('sign-in and settings meet the accessibility guidelines', (
    tester,
  ) async {
    // Disposed even when a guideline fails, so the failure message stays
    // clear. Not addTearDown: the framework checks for active handles first.
    final handle = tester.ensureSemantics();
    try {
      await tester.pumpWidget(
        await _app(await _settings({'server_address': 'https://a.test'})),
      );
      await tester.pumpAndSettle();
      await _meetsAccessibilityGuidelines(tester);

      await _openSettings(tester);
      await _meetsAccessibilityGuidelines(tester);
    } finally {
      handle.dispose();
    }
  });
}
