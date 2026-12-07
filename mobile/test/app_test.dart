import 'package:area_mobile/app.dart';
import 'package:area_mobile/settings/server_settings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

Future<ServerSettings> _settings([Map<String, Object> values = const {}]) {
  SharedPreferences.setMockInitialValues(values);
  return ServerSettings.load();
}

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
    await tester.pumpWidget(AreaApp(settings: await _settings()));
    await tester.pumpAndSettle();

    expect(find.text('No server configured yet.'), findsOneWidget);
  });

  testWidgets('saving a valid address updates the home screen', (tester) async {
    await tester.pumpWidget(AreaApp(settings: await _settings()));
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
    await tester.pumpWidget(AreaApp(settings: settings));
    await tester.pumpAndSettle();
    await _openSettings(tester);

    await tester.enterText(find.byType(TextFormField), 'area.test');
    await tester.tap(find.text('Save'));
    await tester.pumpAndSettle();

    expect(
      find.text('Enter a full address starting with http:// or https://.'),
      findsOneWidget,
    );
    expect(settings.address, 'https://old.test');
  });

  testWidgets('the interface follows a French device', (tester) async {
    tester.platformDispatcher.localesTestValue = const [Locale('fr')];
    addTearDown(tester.platformDispatcher.clearLocalesTestValue);

    await tester.pumpWidget(AreaApp(settings: await _settings()));
    await tester.pumpAndSettle();
    expect(
      find.text('Aucun serveur configuré pour l\'instant.'),
      findsOneWidget,
    );

    await _openSettings(tester);
    expect(find.text('Adresse du serveur'), findsOneWidget);
    expect(find.text('Enregistrer'), findsOneWidget);
  });

  testWidgets('both screens meet the accessibility guidelines', (tester) async {
    final handle = tester.ensureSemantics();
    await tester.pumpWidget(
      AreaApp(settings: await _settings({'server_address': 'https://a.test'})),
    );
    await tester.pumpAndSettle();
    await _meetsAccessibilityGuidelines(tester);

    await _openSettings(tester);
    await _meetsAccessibilityGuidelines(tester);
    handle.dispose();
  });
}
