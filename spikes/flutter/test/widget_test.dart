import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'package:area_spike_flutter/main.dart';

Future<void> tapPing(WidgetTester tester, http.Client client) async {
  await tester.pumpWidget(SpikeApp(client: client));
  await tester.tap(find.text('Tester /ping'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('affiche le status reçu', (tester) async {
    await tapPing(tester, MockClient((_) async => http.Response('{"status":"ok"}', 200)));
    expect(find.text('Statut reçu : ok'), findsOneWidget);
  });

  testWidgets('affiche une erreur lisible si le serveur ne répond pas', (tester) async {
    await tapPing(tester, MockClient((_) async => throw http.ClientException('refused')));
    expect(find.textContaining('Le serveur ne répond pas'), findsOneWidget);
  });

  testWidgets('affiche une erreur lisible sur une erreur HTTP', (tester) async {
    await tapPing(tester, MockClient((_) async => http.Response('', 500)));
    expect(find.text('Le serveur a répondu avec une erreur HTTP 500.'), findsOneWidget);
  });

  testWidgets("respecte les règles d'accessibilité Android", (tester) async {
    final handle = tester.ensureSemantics();
    await tester.pumpWidget(SpikeApp(client: MockClient((_) async => http.Response('', 200))));
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline));
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline));
    await expectLater(tester, meetsGuideline(textContrastGuideline));
    handle.dispose();
  });
}
