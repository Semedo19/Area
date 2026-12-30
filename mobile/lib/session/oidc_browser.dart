import 'package:flutter/services.dart';
import 'package:flutter_web_auth_2/flutter_web_auth_2.dart';

import '../api/api_failure.dart';

/// Why a sign-in with the OIDC provider ended before the server was asked to
/// open the session. What the server refuses is an `ApiFailure`, as anywhere.
sealed class OidcFailure implements Exception {
  const OidcFailure();
}

/// The user closed the page or refused, or changed the server meanwhile.
final class OidcCancelled extends OidcFailure {
  const OidcCancelled();
}

/// The provider refused, with an OAuth2 error [code] relayed by the server.
final class OidcRefused extends OidcFailure {
  const OidcRefused(this.code);

  final String code;
}

/// The device could not show the page: no browser, most often.
final class OidcBrowserFailed extends OidcFailure {
  const OidcBrowserFailed([this.cause]);

  /// The underlying error, for debugging, never shown as is.
  final Object? cause;
}

/// Shows the page of the OIDC provider, outside the app: the app never sees
/// what the user types there (RFC 8252).
abstract interface class OidcBrowser {
  /// Opens [page] and waits for the address that the callback of the server
  /// redirects to (ADR 0029). Throws an [OidcFailure] if it never comes, and
  /// an [UnexpectedAnswer] if it cannot be read.
  Future<Uri> open(Uri page);
}

/// The browser of the device, in a tab over the app.
class DeviceOidcBrowser implements OidcBrowser {
  const DeviceOidcBrowser();

  /// Of the return address of the contract, `eu.area.mobile://auth/callback`.
  /// The Android manifest declares the same one.
  static const _scheme = 'eu.area.mobile';

  /// The code of the plugin for a tab closed by the user.
  static const _cancelled = 'CANCELED';

  @override
  Future<Uri> open(Uri page) async {
    try {
      return Uri.parse(
        await FlutterWebAuth2.authenticate(
          url: page.toString(),
          callbackUrlScheme: _scheme,
        ),
      );
    } on PlatformException catch (error) {
      throw error.code == _cancelled
          ? const OidcCancelled()
          : OidcBrowserFailed(error);
    } on FormatException {
      // Any app can open an address with this scheme. Without the error, which
      // quotes the address: it may hold a code.
      throw const UnexpectedAnswer(null, 'unreadable return of the sign-in');
    }
  }
}
