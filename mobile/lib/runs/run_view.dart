import 'package:area_api/api.dart';
import 'package:material_ui/material_ui.dart';

import '../catalogue/catalogue.dart';
import '../l10n/app_localizations.dart';
import 'run_labels.dart';

/// What a run did, in the order of its steps, so that a screen reader reads
/// them as the worker ran them: the values of the trigger, then each step
/// with its status, its error and the values it published.
class RunView {
  const RunView(this.l10n, this.language, this.catalogue, this.run);

  final AppLocalizations l10n;

  /// The language of the app, for the dates.
  final String language;
  final Catalogue? catalogue;
  final Run run;

  List<Widget> children() => [
    _Heading(l10n.runTrigger),
    _card(
      title: _nodeTitle(run.triggerType),
      lines: [],
      values: _values(run.triggerType, run.triggerOutputs),
    ),
    _Heading(l10n.runSteps),
    if (run.steps.isEmpty)
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16),
        child: Text(l10n.runNoStep),
      ),
    for (final step in run.steps) _step(step),
  ];

  Widget _step(RunStep step) {
    // kind tells a condition from a reaction, as the contract says;
    // node_type is only there for a reaction.
    final condition = step.kind == RunStepKindEnum.condition;
    final type = step.nodeType;
    final error = step.error;
    final branch = step.branch;
    return _card(
      title: condition || type == null
          ? l10n.detailCondition
          : _nodeTitle(type),
      lines: [
        stepStatusLabel(l10n, step.status),
        if (step.attempts > 1) l10n.runAttempts(step.attempts),
        if (branch != null)
          l10n.runBranch(
            branch == RunStepBranchEnum.then
                ? l10n.detailThen
                : l10n.detailElse,
          ),
        if (step.leftMissing ?? false) l10n.runLeftMissing,
        if (error != null) stepErrorLabel(l10n, error.code),
        // The message of the server is a technical detail, not translated.
        if (error != null && error.message.isNotEmpty) error.message,
        if (step.missingValues.isNotEmpty)
          l10n.runMissingValues(step.missingValues.join(', ')),
      ],
      values: condition || type == null
          ? const []
          : _values(type, step.outputs),
    );
  }

  String _nodeTitle(String type) {
    final names = catalogue;
    if (names == null) return type;
    return l10n.detailNode(names.serviceName(type), names.nodeTypeName(type));
  }

  /// The published values, named by the catalogue, in the order the server
  /// sends them. A date, RFC 3339 text in the contract, is shown as the
  /// dates of the run, when the catalogue declares the key as a datetime.
  List<(String, String)> _values(String type, Map<String, Object> outputs) => [
    for (final MapEntry(:key, :value) in outputs.entries)
      (
        catalogue?.outputName(type, key) ?? key,
        _isDate(type, key) ? _date(value) : _value(value),
      ),
  ];

  bool _isDate(String type, String key) =>
      catalogue?.outputType(type, key) == 'datetime';

  /// [value] as a date of the run, or as it came when it is not one.
  String _date(Object value) => switch (value) {
    final String text when DateTime.tryParse(text) != null => runDate(
      language,
      DateTime.parse(text),
    ),
    _ => _value(value),
  };

  String _value(Object? value) => switch (value) {
    true => l10n.valueTrue,
    false => l10n.valueFalse,
    final List<Object?> items => items.join('\n'),
    null => '',
    _ => '$value',
  };

  Widget _card({
    required String title,
    required List<String> lines,
    required List<(String, String)> values,
  }) => Card(
    margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(title, style: const TextStyle(fontWeight: FontWeight.bold)),
          for (final line in lines)
            Padding(padding: const EdgeInsets.only(top: 4), child: Text(line)),
          for (final (name, value) in values)
            Padding(
              padding: const EdgeInsets.only(top: 12),
              // The name and the value are read together.
              child: MergeSemantics(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [Text(name), Text(value)],
                ),
              ),
            ),
        ],
      ),
    ),
  );
}

/// A heading announced as such by a screen reader.
class _Heading extends StatelessWidget {
  const _Heading(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
    child: Semantics(
      header: true,
      child: Text(text, style: Theme.of(context).textTheme.titleMedium),
    ),
  );
}
