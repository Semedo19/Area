import 'dart:io';

import 'package:area_api/api.dart';
import 'package:http/http.dart' as http;
import 'package:http/io_client.dart';

/// Prefix under which the server serves every API route (`servers` of
/// contracts/openapi.yaml).
const apiPrefix = '/api';

/// Longest wait for a connection to the server. Without it, an unreachable
/// address on the local network waits for the system timeout, often more
/// than a minute.
const connectTimeout = Duration(seconds: 10);

/// Longest wait for a whole answer, applied by `callApi`.
const responseTimeout = Duration(seconds: 30);

/// Builds the client of the public API, generated from the contract by
/// `tool/generate.sh` (ADR 0006, ADR 0011). Call it through `callApi`, which
/// turns every failure into an `ApiFailure`.
///
/// [serverAddress] is the address saved in the settings, already normalized
/// (no trailing `/`). [sessionToken] gives the bearer token of
/// `POST /auth/token` (ADR 0008), read before each call, so that one client
/// follows sign-in and sign-out; without a token, only public endpoints answer. [httpClient] replaces
/// the network client, for tests; the default one has [connectTimeout].
ApiClient buildApiClient(
  String serverAddress, {
  String? Function()? sessionToken,
  http.Client? httpClient,
}) {
  final authentication = HttpBearerAuth();
  if (sessionToken != null) {
    // The generated code skips the header when the provider gives no token.
    authentication.accessToken = () => sessionToken() ?? '';
  }
  return ApiClient(
    basePath: '$serverAddress$apiPrefix',
    authentication: authentication,
  )..client = httpClient ?? defaultHttpClient();
}

/// The network client of [buildApiClient], over [connectingClient].
http.Client defaultHttpClient() => IOClient(connectingClient());

/// The Dart client under [defaultHttpClient], with [connectTimeout].
HttpClient connectingClient() =>
    HttpClient()..connectionTimeout = connectTimeout;
