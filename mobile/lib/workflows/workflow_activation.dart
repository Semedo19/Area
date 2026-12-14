import 'package:area_api/api.dart';

import '../session/session.dart';

/// Turns the workflow [id] on or off, and returns it as the server stored it.
/// The list and the detail share it, so that both behave the same. Throws an
/// [ApiFailure] when the server refuses, such as a service not linked.
Future<Workflow> setWorkflowActive(Session session, String id, bool active) =>
    session.call(
      (api, abort) => active
          ? WorkflowsApi(api).activateWorkflow(id, abortTrigger: abort)
          : WorkflowsApi(api).deactivateWorkflow(id, abortTrigger: abort),
    );
