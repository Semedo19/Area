import '../layout/readable_width.dart';

import 'package:area_api/api.dart';
import 'package:material_ui/material_ui.dart';

import '../api/api_failure.dart';
import '../api/failure_message.dart';
import '../catalogue/catalogue.dart';
import '../l10n/app_localizations.dart';
import '../session/session.dart';
import 'run_api.dart';
import 'run_history.dart';
import 'run_labels.dart';
import 'run_view.dart';

/// Shows one run: its status, what started it, and what each step did. A
/// failed run can be replayed from here (ADR 0013): it changes no workflow,
/// so the mobile client stays read only on the workflows themselves.
class RunDetailScreen extends StatefulWidget {
  const RunDetailScreen({
    super.key,
    required this.session,
    required this.runId,
    required this.catalogue,
  });

  final Session session;
  final String runId;

  /// Names the nodes; without it, their raw identifiers are shown.
  final Catalogue? catalogue;

  @override
  State<RunDetailScreen> createState() => _RunDetailScreenState();
}

class _RunDetailScreenState extends State<RunDetailScreen> {
  Run? _run;
  ApiFailure? _failure;
  bool _replaying = false;

  /// Whether a replay succeeded here: the history then updates this run
  /// alone, with the [Run] this screen gives back when it closes.
  bool _replayed = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _failure = null);
    try {
      final run = await fetchRun(widget.session, widget.runId);
      if (mounted) setState(() => _run = run);
    } on ApiFailure catch (failure) {
      if (!mounted || _signedOut()) return;
      setState(() => _failure = failure);
    }
  }

  /// A rejected session signs out: the sign-in screen then replaces the list,
  /// under this route and the one of the workflow, which must both leave.
  bool _signedOut() {
    if (widget.session.signedIn) return false;
    Navigator.of(context).popUntil((route) => route.isFirst);
    return true;
  }

  Future<void> _replay() async {
    final l10n = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final confirmed = await _confirmReplay(l10n);
    if (!confirmed || !mounted) return;
    setState(() => _replaying = true);
    try {
      await replayRun(widget.session, widget.runId);
      _replayed = true;
      messenger.showSnackBar(SnackBar(content: Text(l10n.runReplayed)));
      if (mounted) await _load();
    } on ApiFailure catch (failure) {
      if (!mounted || _signedOut()) return;
      messenger.showSnackBar(
        SnackBar(content: Text(failureMessage(l10n, failure))),
      );
    } finally {
      if (mounted) setState(() => _replaying = false);
    }
  }

  /// A replay runs reactions again, with side effects such as a message
  /// sent: it is confirmed first.
  Future<bool> _confirmReplay(AppLocalizations l10n) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(l10n.runReplayConfirmTitle),
        content: Text(l10n.runReplayConfirmBody),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: Text(l10n.cancel),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(l10n.runReplay),
          ),
        ],
      ),
    );
    return confirmed ?? false;
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    // The back button and gesture close the screen with the run as last
    // read, or with nothing when no replay changed it.
    return PopScope<Run>(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) Navigator.of(context).pop(_replayed ? _run : null);
      },
      child: Scaffold(
        appBar: AppBar(title: Text(_run?.workflowName ?? l10n.runTitle)),
        body: ReadableSafeArea(
          // Pulled down, the run is read again: a replayed run goes from
          // queued to its result without leaving the screen.
          child: RefreshIndicator(
            onRefresh: _load,
            child: ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              padding: const EdgeInsets.only(bottom: 16),
              children: _content(l10n),
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _content(AppLocalizations l10n) {
    if (_failure case final failure?) {
      return [
        Padding(
          padding: const EdgeInsets.all(16),
          child: Text(_failureText(l10n, failure), textAlign: TextAlign.center),
        ),
        Center(
          child: FilledButton(onPressed: _load, child: Text(l10n.retry)),
        ),
      ];
    }
    final run = _run;
    if (run == null) {
      return const [
        Padding(
          padding: EdgeInsets.all(16),
          child: Center(child: CircularProgressIndicator()),
        ),
      ];
    }
    final language = Localizations.localeOf(context).languageCode;
    return [
      _header(l10n, language, run),
      ...RunView(l10n, language, widget.catalogue, run).children(),
    ];
  }

  Widget _header(AppLocalizations l10n, String language, Run run) {
    final finished = run.finishedAt;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ListTile(
          leading: RunStatusIcon(run.status),
          title: Text(runStatusLabel(l10n, run.status)),
          subtitle: Text(
            [
              l10n.runStarted(runDate(language, run.createdAt)),
              if (finished != null)
                l10n.runFinished(runDate(language, finished)),
            ].join('\n'),
          ),
        ),
        if (canReplay(run.status))
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: FilledButton.icon(
              onPressed: _replaying ? null : _replay,
              icon: const Icon(Icons.replay),
              label: Text(l10n.runReplay),
            ),
          ),
      ],
    );
  }

  /// A 404 here means the run, not a workflow, no longer exists.
  String _failureText(AppLocalizations l10n, ApiFailure failure) =>
      switch (failure) {
        ServerError(status: 404) => l10n.errorRunNotFound,
        _ => failureMessage(l10n, failure),
      };
}
