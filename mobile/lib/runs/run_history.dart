import 'package:area_api/api.dart';
import 'package:material_ui/material_ui.dart';

import '../api/api_failure.dart';
import '../api/failure_message.dart';
import '../catalogue/catalogue.dart';
import '../l10n/app_localizations.dart';
import '../session/session.dart';
import 'run_api.dart';
import 'run_detail_screen.dart';
import 'run_labels.dart';

/// The history of the runs of one workflow, the newest first, page by page:
/// what the workflow did, as the subject asks of the mobile client. Each run
/// opens its detail, where a failed one can be replayed.
class RunHistory extends StatefulWidget {
  const RunHistory({
    super.key,
    required this.session,
    required this.workflowId,
    required this.catalogue,
    required this.onSignedOut,
  });

  final Session session;
  final String workflowId;

  /// Names the nodes of a run; null while it loads, or when it failed.
  final Catalogue? catalogue;

  /// Called when a rejected session signed the user out.
  final VoidCallback onSignedOut;

  @override
  State<RunHistory> createState() => RunHistoryState();
}

/// Public, so that the detail of the workflow can read the history again
/// when the user pulls it down ([reload]).
class RunHistoryState extends State<RunHistory> {
  /// The runs read so far, null until the first page arrives.
  List<RunSummary>? _runs;
  String? _nextCursor;
  ApiFailure? _failure;
  bool _loading = false;

  /// Counts the loads: an answer of an older load than the last one is
  /// ignored. Without it, a page asked for before a reload could be added
  /// to the list the reload just reset, with a wrong cursor.
  int _generation = 0;

  @override
  void initState() {
    super.initState();
    reload();
  }

  /// Reads the first page again, and forgets the pages after it.
  Future<void> reload() => _load(reset: true);

  Future<void> _load({required bool reset}) async {
    final generation = ++_generation;
    setState(() {
      _loading = true;
      _failure = null;
    });
    try {
      final page = await fetchRunPage(
        widget.session,
        widget.workflowId,
        cursor: reset ? null : _nextCursor,
      );
      if (!mounted || generation != _generation) return;
      setState(() {
        _runs = [if (!reset) ...?_runs, ...page.items];
        _nextCursor = page.nextCursor;
      });
    } on ApiFailure catch (failure) {
      if (!mounted || generation != _generation) return;
      if (!widget.session.signedIn) {
        widget.onSignedOut();
        return;
      }
      setState(() => _failure = failure);
    } finally {
      if (mounted && generation == _generation) {
        setState(() => _loading = false);
      }
    }
  }

  /// Opens [run]. A replay changed its status: only that run is updated, so
  /// that the pages read so far, and the place in the list, are kept.
  Future<void> _open(RunSummary run) async {
    final replayed = await Navigator.of(context).push(
      MaterialPageRoute<Run>(
        builder: (_) => RunDetailScreen(
          session: widget.session,
          runId: run.id,
          catalogue: widget.catalogue,
        ),
      ),
    );
    if (replayed == null || !mounted) return;
    setState(() {
      _runs = [
        for (final r in _runs ?? const <RunSummary>[])
          r.id == replayed.id ? _summary(replayed) : r,
      ];
    });
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 24, 16, 4),
          child: Semantics(
            header: true,
            child: Text(
              l10n.runsHeading,
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
        ),
        ..._content(l10n),
      ],
    );
  }

  List<Widget> _content(AppLocalizations l10n) {
    final runs = _runs;
    if (runs == null && _failure == null) return const [_Progress()];
    final language = Localizations.localeOf(context).languageCode;
    return [
      if (runs != null && runs.isEmpty) _Note(l10n.runsEmpty),
      for (final run in runs ?? const <RunSummary>[])
        ListTile(
          leading: RunStatusIcon(run.status),
          title: Text(runStatusLabel(l10n, run.status)),
          subtitle: Text(runDate(language, run.createdAt)),
          trailing: const Icon(Icons.chevron_right),
          onTap: () => _open(run),
        ),
      if (_failure case final failure?) ...[
        _Note(failureMessage(l10n, failure)),
        Center(
          child: FilledButton(
            onPressed: _loading ? null : () => _load(reset: runs == null),
            child: Text(l10n.retry),
          ),
        ),
      ] else if (_loading && runs != null)
        const _Progress()
      else if (_nextCursor != null)
        Center(
          child: TextButton(
            onPressed: () => _load(reset: false),
            child: Text(l10n.runsLoadMore),
          ),
        ),
    ];
  }
}

/// The summary of [run], as the list shows it.
RunSummary _summary(Run run) => RunSummary(
  id: run.id,
  workflowId: run.workflowId,
  workflowName: run.workflowName,
  status: run.status,
  createdAt: run.createdAt,
  finishedAt: run.finishedAt,
);

/// The icon of a run status. The status is also written next to it: the
/// colour is never the only sign (WCAG 1.4.1).
class RunStatusIcon extends StatelessWidget {
  const RunStatusIcon(this.status, {super.key});

  final RunStatus status;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final (icon, color) = switch (status) {
      RunStatus.succeeded => (Icons.check_circle_outline, colors.primary),
      RunStatus.failed => (Icons.error_outline, colors.error),
      RunStatus.held => (Icons.pause_circle_outline, colors.tertiary),
      RunStatus.ignored => (Icons.remove_circle_outline, colors.outline),
      RunStatus.queued ||
      RunStatus.running ||
      RunStatus.retrying => (Icons.schedule, colors.secondary),
    };
    // The text next to it already says the status to a screen reader.
    return ExcludeSemantics(child: Icon(icon, color: color));
  }
}

class _Progress extends StatelessWidget {
  const _Progress();

  @override
  Widget build(BuildContext context) => const Padding(
    padding: EdgeInsets.all(16),
    child: Center(child: CircularProgressIndicator()),
  );
}

class _Note extends StatelessWidget {
  const _Note(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
    child: Text(text),
  );
}
