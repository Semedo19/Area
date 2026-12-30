import '../l10n/app_localizations.dart';
import 'api_failure.dart';

/// The translated message of [failure]. The clients translate the codes of
/// the contract; a code this build does not know gets a generic message.
String failureMessage(
  AppLocalizations l10n,
  ApiFailure failure,
) => switch (failure) {
  ServerUnreachable() => l10n.errorUnreachable,
  ServerChanged() => l10n.errorServerChanged,
  ServerError(code: 'invalid_credentials') => l10n.errorInvalidCredentials,
  ServerError(code: 'account_not_confirmed') => l10n.errorAccountNotConfirmed,
  ServerError(code: 'account_disabled') => l10n.errorAccountDisabled,
  ServerError(code: 'unauthenticated') => l10n.errorSessionExpired,
  ServerError(code: 'too_many_requests') => l10n.errorTooManyRequests,
  ServerError(code: 'not_found') => l10n.errorNotFound,
  // The refusals of a replay (POST /runs/{run_id}/replay, ADR 0013).
  ServerError(code: 'run_not_failed') => l10n.errorRunNotFailed,
  ServerError(code: 'workflow_inactive') => l10n.errorWorkflowInactiveReplay,
  ServerError(code: 'workflow_paused') => l10n.errorWorkflowPausedReplay,
  ServerError(code: 'node_removed') => l10n.errorNodeRemovedReplay,
  ServerError() => l10n.errorGeneric,
  RequestRejected(:final errors) => _rejection(l10n, errors),
  UnexpectedAnswer() => l10n.errorUnexpected,
};

String _rejection(AppLocalizations l10n, List<FieldError> errors) {
  for (final error in errors) {
    if (error.code == 'service_not_linked') {
      return l10n.errorServiceNotLinked(error.args['service'] ?? '');
    }
  }
  return l10n.errorWorkflowInvalid;
}
