import 'package:area_api/api.dart';
import 'package:material_ui/material_ui.dart';

import '../api/api_failure.dart';
import '../api/failure_message.dart';
import '../catalogue/catalogue.dart';
import '../l10n/app_localizations.dart';
import '../session/session.dart';
import 'workflow_activation.dart';

/// Shows one workflow, read only: its trigger, its reactions and its
/// condition, named by the catalogue of the server (`GET /about.json`). The
/// mobile client never edits a workflow: it is built on the web. Only the
/// switch changes something, as in the list.
class WorkflowDetailScreen extends StatefulWidget {
  const WorkflowDetailScreen({
    super.key,
    required this.session,
    required this.workflow,
  });

  final Session session;

  /// The workflow as the list showed it, read again from the server.
  final Workflow workflow;

  @override
  State<WorkflowDetailScreen> createState() => _WorkflowDetailScreenState();
}

class _WorkflowDetailScreenState extends State<WorkflowDetailScreen> {
  late Workflow _workflow = widget.workflow;
  About? _about;
  ApiFailure? _loadFailure;
  bool _switching = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loadFailure = null);
    try {
      // The workflow first: if it was deleted on the web, the catalogue is
      // not needed.
      final workflow = await widget.session.call(
        (api, abort) =>
            WorkflowsApi(api)
                .getWorkflow(widget.workflow.id, abortTrigger: abort),
      );
      final about = await widget.session.call(
        (api, abort) => CatalogueApi(api).getAbout(abortTrigger: abort),
      );
      if (mounted) {
        setState(() {
          _workflow = workflow;
          _about = about;
        });
      }
    } on ApiFailure catch (failure) {
      if (!mounted) return;
      if (failure case ServerError(status: 404)) {
        // Deleted on the web: the list, read again, no longer shows it.
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(
              failureMessage(AppLocalizations.of(context), failure),
            ),
          ),
        );
        Navigator.of(context).pop();
        return;
      }
      setState(() => _loadFailure = failure);
    }
  }

  Future<void> _setActive(bool active) async {
    final l10n = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    setState(() => _switching = true);
    try {
      final updated = await setWorkflowActive(
        widget.session,
        _workflow.id,
        active,
      );
      if (mounted) setState(() => _workflow = updated);
    } on ApiFailure catch (failure) {
      messenger.showSnackBar(
        SnackBar(content: Text(failureMessage(l10n, failure))),
      );
    } finally {
      if (mounted) setState(() => _switching = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(_workflow.name)),
      body: SafeArea(child: _body(context, l10n)),
    );
  }

  Widget _body(BuildContext context, AppLocalizations l10n) {
    if (_loadFailure case final failure?) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(failureMessage(l10n, failure), textAlign: TextAlign.center),
              const SizedBox(height: 16),
              FilledButton(onPressed: _load, child: Text(l10n.retry)),
            ],
          ),
        ),
      );
    }
    final about = _about;
    if (about == null) {
      return const Center(child: CircularProgressIndicator());
    }
    if (!Catalogue.readable(about)) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Text(l10n.errorCatalogueTooNew, textAlign: TextAlign.center),
        ),
      );
    }
    final catalogue = Catalogue(
      about,
      Localizations.localeOf(context).languageCode,
    );
    final view = _WorkflowView(l10n, catalogue, _workflow);
    return ListView(
      padding: const EdgeInsets.only(bottom: 16),
      children: [
        SwitchListTile(
          title: Text(_status(l10n)),
          value: _workflow.active,
          onChanged: _switching ? null : _setActive,
        ),
        ...view.children(),
      ],
    );
  }

  String _status(AppLocalizations l10n) {
    if (!_workflow.active) return l10n.workflowInactive;
    return _workflow.paused ? l10n.workflowPaused : l10n.workflowActive;
  }
}

/// The nodes of a workflow, in the order of its chain, so that a screen reader
/// reads them as the worker runs them.
class _WorkflowView {
  const _WorkflowView(this.l10n, this.catalogue, this.workflow);

  final AppLocalizations l10n;
  final Catalogue catalogue;
  final Workflow workflow;

  List<Widget> children() {
    final condition = workflow.condition;
    return [
      _Heading(l10n.detailTrigger),
      _node(workflow.trigger.type, workflow.trigger.params),
      ..._chain(workflow.reactions),
      if (condition != null) ...[
        _Heading(l10n.detailCondition),
        _comparison(condition.params),
        _Heading(l10n.detailThen, level: 2),
        ..._branch(condition.thenReactions),
        _Heading(l10n.detailElse, level: 2),
        ..._branch(condition.elseReactions),
      ],
    ];
  }

  List<Widget> _chain(List<ReactionNode> reactions) => [
    for (final (index, reaction) in reactions.indexed) ...[
      _Heading(l10n.detailReaction('${index + 1}'), level: 2),
      _node(reaction.type, reaction.params),
    ],
  ];

  List<Widget> _branch(List<ReactionNode> reactions) => reactions.isEmpty
      ? [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Text(l10n.detailNoReaction),
          ),
        ]
      : _chain(reactions);

  Widget _node(String type, Map<String, Object> params) => Card(
    margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l10n.detailNode(
              catalogue.serviceName(type),
              catalogue.nodeTypeName(type),
            ),
            style: const TextStyle(fontWeight: FontWeight.bold),
          ),
          for (final MapEntry(:key, :value) in params.entries)
            Padding(
              padding: const EdgeInsets.only(top: 12),
              // The label and the value are read together.
              child: MergeSemantics(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(catalogue.paramName(type, key)),
                    Text(_value(value)),
                  ],
                ),
              ),
            ),
        ],
      ),
    ),
  );

  Widget _comparison(ConditionParams params) {
    final operator = catalogue.operatorName(
      _leftType(params.left),
      params.operator_,
    );
    final right = params.right;
    return Card(
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Text(
          right == null
              ? l10n.detailComparisonNoValue(params.left, operator)
              : l10n.detailComparison(params.left, operator, right),
        ),
      ),
    );
  }

  /// Type of the key compared by the condition, `{{ node.key }}`, from the
  /// declaration of the node that publishes it; null when unknown.
  String? _leftType(String left) {
    final match = _keyPath.firstMatch(left);
    if (match == null) return null;
    final (nodeId, key) = (match.group(1), match.group(2) ?? '');
    final type = nodeId == 'trigger'
        ? workflow.trigger.type
        : workflow.reactions.where((r) => r.id == nodeId).firstOrNull?.type;
    return type == null ? null : catalogue.outputType(type, key);
  }

  /// A value as stored: a key path stays as written, never replaced.
  String _value(Object value) => switch (value) {
    true => l10n.valueTrue,
    false => l10n.valueFalse,
    final List<Object?> items => items.join('\n'),
    _ => '$value',
  };
}

/// A key path alone, `{{ node.key }}` (ADR 0007).
final _keyPath = RegExp(r'^\{\{\s*([a-z0-9_]+)\.([a-z0-9_]+)\s*\}\}$');

/// A heading announced as such by a screen reader.
class _Heading extends StatelessWidget {
  const _Heading(this.text, {this.level = 1});

  final String text;
  final int level;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
      child: Semantics(
        header: true,
        child: Text(
          text,
          style: level == 1 ? theme.titleMedium : theme.titleSmall,
        ),
      ),
    );
  }
}
