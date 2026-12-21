import '../layout/readable_width.dart';

import 'package:area_api/api.dart';
import 'package:material_ui/material_ui.dart';

import '../api/api_failure.dart';
import '../api/failure_message.dart';
import '../catalogue/catalogue.dart';
import '../l10n/app_localizations.dart';
import '../runs/run_history.dart';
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

  /// The catalogue, built once when it arrives; null while it loads, or
  /// when it failed ([_loadFailure]) or is too new ([_catalogueTooNew]).
  Catalogue? _catalogue;
  bool _catalogueTooNew = false;
  ApiFailure? _loadFailure;
  bool _switching = false;
  final _history = GlobalKey<RunHistoryState>();

  @override
  void initState() {
    super.initState();
    _load();
  }

  /// Reads the workflow, then the catalogue: if the workflow was deleted on
  /// the web, the catalogue is not needed.
  Future<void> _load() async {
    setState(() => _loadFailure = null);
    final Workflow workflow;
    try {
      workflow = await widget.session.call(
        (api, abort) =>
            WorkflowsApi(api)
                .getWorkflow(widget.workflow.id, abortTrigger: abort),
      );
    } on ApiFailure catch (failure) {
      // Only a 404 of the workflow itself means that it no longer exists.
      if (failure case ServerError(status: 404) when mounted) {
        _leave(failure);
      } else {
        _fail(failure);
      }
      return;
    }
    if (!mounted) return;
    setState(() => _workflow = workflow);

    final About about;
    try {
      about = await widget.session.call(
        (api, abort) => CatalogueApi(api).getAbout(abortTrigger: abort),
      );
    } on ApiFailure catch (failure) {
      _fail(failure);
      return;
    }
    if (!mounted) return;
    final readable = Catalogue.readable(about);
    setState(() {
      _catalogueTooNew = !readable;
      _catalogue = readable
          ? Catalogue(about, Localizations.localeOf(context).languageCode)
          : null;
    });
  }

  /// Reads the workflow and its runs again.
  Future<void> _refresh() async {
    await Future.wait([
      _load(),
      if (_history.currentState case final history?) history.reload(),
    ]);
  }

  /// Shows [failure] in place of the nodes, unless the session was closed.
  void _fail(ApiFailure failure) {
    if (!mounted || _signedOut()) return;
    setState(() => _loadFailure = failure);
  }

  /// Back to the list, read again, with the message of [failure].
  void _leave(ApiFailure failure) {
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(failureMessage(AppLocalizations.of(context), failure)),
      ),
    );
    Navigator.of(context).pop();
  }

  /// A rejected session signs out (`Session.call`): the sign-in screen then
  /// replaces the list, under this route, which must leave to show it. The
  /// workflow and its runs load at the same time and may both see the 401:
  /// the route leaves once only.
  bool _signedOut() {
    if (widget.session.signedIn) return false;
    if (ModalRoute.of(context)?.isCurrent ?? false) {
      Navigator.of(context).pop();
    }
    return true;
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
      if (!mounted || _signedOut()) return;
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
      body: ReadableSafeArea(
        // Pulled down, the workflow and its runs are read again: a run goes
        // from queued to its result without leaving the screen.
        child: RefreshIndicator(
          onRefresh: _refresh,
          // The state and the switch, known from the list, stay shown
          // whatever happens to the nodes below them.
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(bottom: 16),
            children: [
              SwitchListTile(
                title: Text(_status(l10n)),
                value: _workflow.active,
                onChanged: _switching ? null : _setActive,
              ),
              ..._nodes(l10n),
              // Keyed: the nodes above change in number as they load, and the
              // list would otherwise rebuild the history, reading it again. The
              // key also reaches the history to read it again on a pull.
              RunHistory(
                key: _history,
                session: widget.session,
                workflowId: widget.workflow.id,
                catalogue: _catalogue,
                onSignedOut: _signedOut,
              ),
            ],
          ),
        ),
      ),
    );
  }

  List<Widget> _nodes(AppLocalizations l10n) {
    if (_loadFailure case final failure?) {
      return [
        _Message(failureMessage(l10n, failure)),
        Center(
          child: FilledButton(onPressed: _load, child: Text(l10n.retry)),
        ),
      ];
    }
    if (_catalogueTooNew) {
      // A newer format that still decodes; one that does not is an
      // unexpected answer, whose message also asks for an update.
      return [_Message(l10n.errorCatalogueTooNew)];
    }
    final catalogue = _catalogue;
    if (catalogue == null) {
      return const [
        Padding(
          padding: EdgeInsets.all(16),
          child: Center(child: CircularProgressIndicator()),
        ),
      ];
    }
    return _WorkflowView(l10n, catalogue, _workflow).children();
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
    // Numbered along the path of a run: each branch goes on after the chain,
    // so that "Reaction 3" is the third reaction a run executes.
    final next = workflow.reactions.length + 1;
    return [
      _Heading(l10n.detailTrigger),
      _node(workflow.trigger.type, workflow.trigger.params),
      ..._chain(workflow.reactions, 1),
      if (condition != null) ...[
        _Heading(l10n.detailCondition),
        _comparison(condition.params),
        _Heading(l10n.detailThen, level: 2),
        ..._branch(condition.thenReactions, next),
        _Heading(l10n.detailElse, level: 2),
        ..._branch(condition.elseReactions, next),
      ],
    ];
  }

  List<Widget> _chain(List<ReactionNode> reactions, int first) => [
    for (final (index, reaction) in reactions.indexed) ...[
      _Heading(l10n.detailReaction(first + index), level: 2),
      _node(reaction.type, reaction.params),
    ],
  ];

  List<Widget> _branch(List<ReactionNode> reactions, int first) =>
      reactions.isEmpty
      ? [
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Text(l10n.detailNoReaction),
          ),
        ]
      : _chain(reactions, first);

  Widget _node(String type, Map<String, Object> params) {
    // The parameters in the order of the catalogue, as the builder shows
    // them, then those it does not know: the server sends them sorted.
    final known = catalogue.paramOrder(type);
    final ids = [
      ...known.where(params.containsKey),
      ...params.keys.where((id) => !known.contains(id)),
    ];
    return Card(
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
            for (final id in ids)
              Padding(
                padding: const EdgeInsets.only(top: 12),
                // The label and the value are read together.
                child: MergeSemantics(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(catalogue.paramName(type, id)),
                      Text(_value(params[id])),
                    ],
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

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
    final (nodeId, key) = (match.group(1), match.group(2)!);
    final type = nodeId == 'trigger'
        ? workflow.trigger.type
        : workflow.reactions.where((r) => r.id == nodeId).firstOrNull?.type;
    return type == null ? null : catalogue.outputType(type, key);
  }

  /// A value as stored: a key path stays as written, never replaced.
  String _value(Object? value) => switch (value) {
    true => l10n.valueTrue,
    false => l10n.valueFalse,
    final List<Object?> items => items.join('\n'),
    null => '',
    _ => '$value',
  };
}

/// A key path alone, `{{ node.key }}`, as the server reads it
/// (`internal/keypath`, ADR 0007).
final _keyPath = RegExp(
  r'^\{\{\s*([a-z][a-z0-9_]*)\.([a-z][a-z0-9_]*)\s*\}\}$',
);

/// A message in place of the nodes.
class _Message extends StatelessWidget {
  const _Message(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(16),
    child: Text(text, textAlign: TextAlign.center),
  );
}

/// A heading announced as such, with its level, by a screen reader.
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
        headingLevel: level,
        child: Text(
          text,
          style: level == 1 ? theme.titleMedium : theme.titleSmall,
        ),
      ),
    );
  }
}
