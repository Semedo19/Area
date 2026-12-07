import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// Message keys of an ARB file, without its `@` metadata entries.
Set<String> _messageKeys(String path) {
  final arb = jsonDecode(File(path).readAsStringSync()) as Map<String, Object?>;
  return arb.keys.where((key) => !key.startsWith('@')).toSet();
}

void main() {
  test('French and English have the same messages', () {
    final en = _messageKeys('lib/l10n/app_en.arb');
    final fr = _messageKeys('lib/l10n/app_fr.arb');

    expect(en.difference(fr), isEmpty, reason: 'missing in app_fr.arb');
    expect(fr.difference(en), isEmpty, reason: 'missing in app_en.arb');
  });
}
