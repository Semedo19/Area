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
  State<RunHistory> createState() => _RunHistoryState();
}

class _RunHistoryState extends State<RunHistory> {
  /// The runs read so far, null until the first page arrives.
  List<RunSummary>? _runs;
  String? _nextCursor;
  ApiFailure? _failure;
  bool _loading = false;

  @override
  void initState() {
    super.initState();
    _reload();
  }

  /// Reads the first page again: after a replay, a run changed its status.
  Future<void> _reload() => _load(reset: true);

  Future<void> _load({required bool reset}) async {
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
      if (!mounted) return;
      setState(() {
        _runs = [if (!reset) ...?_runs, ...page.items];
        _nextCursor = page.nextCursor;
      });
    } on ApiFailure catch (failure) {
      if (!mounted) return;
      if (!widget.session.signedIn) return widget.onSignedOut();
      setState(() => _failure = failure);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _open(RunSummary run) async {
    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => RunDetailScreen(
          session: widget.session,
          runId: run.id,
          catalogue: widget.catalogue,
        ),
      ),
    );
    if (mounted) await _reload();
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
