import 'package:area_api/api.dart';
import 'package:intl/intl.dart';

import '../l10n/app_localizations.dart';

/// The translated name of a run status.
String runStatusLabel(AppLocalizations l10n, RunStatus status) =>
    switch (status) {
      RunStatus.queued => l10n.runQueued,
      RunStatus.running => l10n.runRunning,
      RunStatus.retrying => l10n.runRetrying,
      RunStatus.succeeded => l10n.runSucceeded,
      RunStatus.failed => l10n.runFailed,
      RunStatus.held => l10n.runHeld,
      RunStatus.ignored => l10n.runIgnored,
    };

/// The translated name of a step status.
String stepStatusLabel(AppLocalizations l10n, StepStatus status) =>
    switch (status) {
      StepStatus.succeeded => l10n.stepSucceeded,
      StepStatus.failed => l10n.stepFailed,
      StepStatus.skipped => l10n.stepSkipped,
    };

/// The translated cause of a failed step. The clients translate the code,
/// and show the message of the server as a detail (ADR 0013).
String stepErrorLabel(AppLocalizations l10n, StepErrorCode code) =>
    switch (code) {
      StepErrorCode.serviceUnavailable => l10n.stepErrorServiceUnavailable,
      StepErrorCode.rateLimited => l10n.stepErrorRateLimited,
      StepErrorCode.networkError => l10n.stepErrorNetwork,
      StepErrorCode.timeout => l10n.stepErrorTimeout,
      StepErrorCode.connectorsUnavailable => l10n.stepErrorConnectors,
      StepErrorCode.missingValue => l10n.stepErrorMissingValue,
      StepErrorCode.invalidResponse => l10n.stepErrorInvalidResponse,
      StepErrorCode.badRequest => l10n.stepErrorBadRequest,
      StepErrorCode.forbidden => l10n.stepErrorForbidden,
      StepErrorCode.notFound => l10n.stepErrorNotFound,
      StepErrorCode.tokenRejected => l10n.stepErrorTokenRejected,
      StepErrorCode.nodeRemoved => l10n.stepErrorNodeRemoved,
      StepErrorCode.workerLost => l10n.stepErrorWorkerLost,
      StepErrorCode.invalidParams => l10n.stepErrorInvalidParams,
      StepErrorCode.unknownNodeType => l10n.stepErrorUnknownNodeType,
      StepErrorCode.serviceDisabled => l10n.stepErrorServiceDisabled,
    };

/// A date of a run, in the local time of the phone and the language of the
/// app, such as "Dec 18, 2026 14:05".
String runDate(String languageCode, DateTime date) =>
    DateFormat.yMMMd(languageCode).add_Hm().format(date.toLocal());
