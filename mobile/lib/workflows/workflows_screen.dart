import 'package:area_api/api.dart';
import 'package:material_ui/material_ui.dart';

import '../api/api_failure.dart';
import '../api/failure_message.dart';
import '../l10n/app_localizations.dart';
import '../session/session.dart';
import '../settings/server_settings.dart';
import '../settings/settings_screen.dart';

/// Lists the user's workflows and turns each one on or off. The mobile client
/// never edits a workflow: it is built on the web.
class WorkflowsScreen extends StatefulWidget {
  const WorkflowsScreen({
    super.key,
    required this.session,
    required this.settings,
  });

  final Session session;
  final ServerSettings settings;

  @override
  State<WorkflowsScreen> createState() => _WorkflowsScreenState();
}

class _WorkflowsScreenState extends State<WorkflowsScreen> {
  List<Workflow>? _workflows;
  ApiFailure? _loadFailure;
  final _switching = <String>{};

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loadFailure = null);
    try {
      final workflows = await widget.session.call(
        (api, abort) => WorkflowsApi(api).listWorkflows(abortTrigger: abort),
      );
      if (mounted) setState(() => _workflows = workflows);
    } on ApiFailure catch (failure) {
      if (mounted) setState(() => _loadFailure = failure);
    }
  }

  Future<void> _setActive(Workflow workflow, bool active) async {
    final l10n = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final id = workflow.id;
    setState(() => _switching.add(id));
    try {
      final updated = await widget.session.call(
        (api, abort) => active
            ? WorkflowsApi(api).activateWorkflow(id, abortTrigger: abort)
            : WorkflowsApi(api).deactivateWorkflow(id, abortTrigger: abort),
      );
      if (mounted) {
        setState(() {
          _workflows = [for (final w in _workflows!) w.id == id ? updated : w];
        });
      }
    } on ApiFailure catch (failure) {
      messenger.showSnackBar(
        SnackBar(content: Text(failureMessage(l10n, failure))),
      );
    } finally {
      if (mounted) setState(() => _switching.remove(id));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.workflowsTitle),
        actions: [
          IconButton(
            icon: const Icon(Icons.settings),
            tooltip: l10n.settingsTitle,
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => SettingsScreen(settings: widget.settings),
              ),
            ),
          ),
          IconButton(
            icon: const Icon(Icons.logout),
            tooltip: l10n.signOut,
            onPressed: widget.session.signOut,
          ),
        ],
      ),
      body: SafeArea(child: _body(l10n)),
    );
  }

  Widget _body(AppLocalizations l10n) {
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
    final workflows = _workflows;
    if (workflows == null) {
      return const Center(child: CircularProgressIndicator());
    }
    return RefreshIndicator(
      onRefresh: _load,
      child: workflows.isEmpty
          ? ListView(
              padding: const EdgeInsets.all(16),
              children: [Text(l10n.workflowsEmpty)],
            )
          : ListView(
              children: [
                for (final workflow in workflows)
                  SwitchListTile(
                    title: Text(workflow.name),
                    subtitle: Text(_status(l10n, workflow)),
                    value: workflow.active,
                    onChanged: _switching.contains(workflow.id)
                        ? null
                        : (active) => _setActive(workflow, active),
                  ),
              ],
            ),
    );
  }

  String _status(AppLocalizations l10n, Workflow workflow) {
    if (!workflow.active) return l10n.workflowInactive;
    return workflow.paused ? l10n.workflowPaused : l10n.workflowActive;
  }
}
