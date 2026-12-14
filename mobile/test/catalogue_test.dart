import 'package:area_api/api.dart';
import 'package:area_mobile/catalogue/catalogue.dart';
import 'package:flutter_test/flutter_test.dart';

/// A catalogue of the contract, built from the generated models: one service
/// with an Action and a REAction, and the operators of two types.
About _about() => About(
  schemaVersion: '1.0',
  languages: ['en', 'fr'],
  services: [
    AboutService(
      id: 'github',
      name: {'en': 'GitHub', 'fr': 'GitHub'},
      subscription: 'oauth2',
      actions: [
        AboutNodeType(
          id: 'github.issue_opened',
          name: {'en': 'New issue', 'fr': 'Nouvelle issue'},
          deprecated: false,
          params: [
            AboutParam(
              id: 'repo',
              type: 'string',
              required_: true,
              name: {'en': 'Repository', 'fr': 'Dépôt'},
            ),
          ],
          outputs: [
            AboutOutput(
              id: 'labels',
              type: 'string_list',
              optional: false,
              name: {'en': 'Labels', 'fr': 'Labels'},
            ),
          ],
        ),
      ],
      reactions: [
        AboutNodeType(
          id: 'github.comment_issue',
          // Only English: the French screen falls back to it.
          name: {'en': 'Comment on an issue'},
          deprecated: false,
        ),
      ],
    ),
  ],
  conditionOperators: {
    'string': [
      ConditionOperator(
        id: 'contains',
        operand: true,
        name: {'en': 'contains', 'fr': 'contient (texte)'},
      ),
    ],
    'string_list': [
      ConditionOperator(
        id: 'contains',
        operand: true,
        name: {'en': 'contains', 'fr': 'contient'},
      ),
      ConditionOperator(
        id: 'is_empty',
        operand: false,
        name: {'en': 'is empty', 'fr': 'est vide'},
      ),
    ],
  },
);

void main() {
  final fr = Catalogue(_about(), 'fr');

  test('names a service, an Action, a REAction and a parameter in the language of the app', () {
    expect(fr.serviceName('github.issue_opened'), 'GitHub');
    expect(fr.nodeTypeName('github.issue_opened'), 'Nouvelle issue');
    expect(fr.paramName('github.issue_opened', 'repo'), 'Dépôt');
    expect(
      Catalogue(_about(), 'en').paramName('github.issue_opened', 'repo'),
      'Repository',
    );
  });

  test(
    'falls back to another language when the text lacks the one of the app',
    () {
      expect(fr.nodeTypeName('github.comment_issue'), 'Comment on an issue');
    },
  );

  test('shows the raw identifier of what the catalogue does not know', () {
    expect(fr.serviceName('gmail.new_mail'), 'gmail');
    expect(fr.nodeTypeName('gmail.new_mail'), 'gmail.new_mail');
    expect(fr.nodeTypeName('github.removed'), 'github.removed');
    expect(fr.paramName('github.issue_opened', 'branch'), 'branch');
    expect(fr.paramName('gmail.new_mail', 'from'), 'from');
    expect(fr.operatorName('string_list', 'matches'), 'matches');
  });

  test('names an operator after the type of the compared value', () {
    expect(fr.operatorName('string_list', 'contains'), 'contient');
    expect(fr.operatorName('string', 'contains'), 'contient (texte)');
  });

  test(
    'names an operator of an unknown type by its first name in the catalogue',
    () {
      expect(fr.operatorName(null, 'is_empty'), 'est vide');
    },
  );

  test('lists the parameters of a node type in the order of the catalogue', () {
    expect(fr.paramOrder('github.issue_opened'), ['repo']);
    expect(fr.paramOrder('gmail.new_mail'), isEmpty);
  });

  test('reads the major version of the format it knows, any minor', () {
    expect(Catalogue.readable(About(schemaVersion: '1.0')), isTrue);
    expect(Catalogue.readable(About(schemaVersion: '1.7')), isTrue);
    expect(Catalogue.readable(About(schemaVersion: '2.0')), isFalse);
    expect(Catalogue.readable(About(schemaVersion: '1')), isFalse);
    expect(Catalogue.readable(About(schemaVersion: 'x.0')), isFalse);
  });

  test('gives the type of a key published by an Action', () {
    expect(fr.outputType('github.issue_opened', 'labels'), 'string_list');
    expect(fr.outputType('github.issue_opened', 'title'), isNull);
    expect(fr.outputType('gmail.new_mail', 'subject'), isNull);
  });
}
