import '../api/api_failure.dart';
import 'oidc_browser.dart';

/// The state and the code that the callback of the server gives back.
typedef OidcReturn = ({String state, String code});

/// Reads [address], `eu.area.mobile://auth/callback#state=…&code=…`, or
/// `#error=…` when the provider refused (ADR 0029).
///
/// Any other app or web page can open an address with this scheme: nothing in
/// it is trusted. The server refuses a state that the binding secret of this
/// sign-in does not match.
OidcReturn readOidcReturn(Uri address) {
  final result = address.host == 'auth' && address.path == '/callback'
      ? _fragment(address)
      : const <String, String>{};
  switch (result) {
    case {'error': 'access_denied'}:
      throw const OidcCancelled();
    case {'error': final code}:
      throw OidcRefused(code);
    case {'state': final state, 'code': final code}
        when state.isNotEmpty && code.isNotEmpty:
      return (state: state, code: code);
    default:
      // Without the address: it may hold a code.
      throw const UnexpectedAnswer(null, 'unreadable return of the sign-in');
  }
}

Map<String, String> _fragment(Uri address) {
  try {
    return Uri.splitQueryString(address.fragment);
  } on FormatException {
    return const {};
  }
}
