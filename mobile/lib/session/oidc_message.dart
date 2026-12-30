import '../api/api_failure.dart';
import '../api/failure_message.dart';
import '../l10n/app_localizations.dart';
import 'oidc_browser.dart';

/// The translated message of a sign-in with Google that ended before the
/// server was asked to open the session.
String oidcFailureMessage(AppLocalizations l10n, OidcFailure failure) =>
    switch (failure) {
      OidcCancelled() => l10n.errorOidcCancelled,
      OidcRefused(code: 'temporarily_unavailable') => l10n.errorOidcUnavailable,
      OidcRefused() => l10n.errorOidcRefused,
      OidcBrowserFailed() => l10n.errorOidcBrowser,
    };

/// The translated message of a sign-in with Google that the server refused.
/// Some codes have another meaning here than on the other screens.
String oidcRefusalMessage(AppLocalizations l10n, ApiFailure failure) =>
    switch (failure) {
      ServerError(code: 'not_found') => l10n.errorOidcNotOffered,
      ServerError(code: 'email_already_registered') => l10n.errorOidcEmailTaken,
      ServerError(code: 'invalid_oauth_state') => l10n.errorOidcExpired,
      ServerError(code: 'oauth_exchange_failed') => l10n.errorOidcNotConfirmed,
      ServerError(code: 'identity_provider_unavailable') =>
        l10n.errorOidcUnavailable,
      _ => failureMessage(l10n, failure),
    };
