import 'package:area_api/api.dart';

import '../session/session.dart';

/// Runs shown per page in the history of a workflow. Small enough to load
/// fast on a phone, large enough that most workflows fit in one page; the
/// contract allows 1 to 100.
const runsPerPage = 20;

/// Reads one page of the runs of [workflowId], the newest first. [cursor] is
/// the `next_cursor` of the previous page, or null for the first one.
Future<RunPage> fetchRunPage(
  Session session,
  String workflowId, {
  String? cursor,
}) => session.call(
  (api, abort) => RunsApi(api).listRuns(
    workflowId: workflowId,
    limit: runsPerPage,
    cursor: cursor,
    abortTrigger: abort,
  ),
);

/// Reads one run and its steps.
Future<Run> fetchRun(Session session, String runId) => session.call(
  (api, abort) => RunsApi(api).getRun(runId, abortTrigger: abort),
);

/// Queues the failed run [runId] again, from its first step that did not
/// succeed (ADR 0013). Throws an [ApiFailure] when the server refuses, such
/// as a workflow turned off since.
Future<RunSummary> replayRun(Session session, String runId) => session.call(
  (api, abort) => RunsApi(api).replayRun(runId, abortTrigger: abort),
);

/// Only a failed run, in the dead letter, can be replayed.
bool canReplay(RunStatus status) => status == RunStatus.failed;
