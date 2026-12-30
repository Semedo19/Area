import 'dart:async';
import 'dart:convert';

import 'package:area_api/api.dart';

import 'api_client.dart';

/// Calls the generated client and returns its result, or throws an
/// [ApiFailure]: the only error a screen has to catch.
///
/// Besides the [ApiException] of an error answer, the generated client can
/// fail while decoding a successful one: an enum value that this build does
/// not know yet (a run status, a step error code, a subscription state added
/// by a newer server) throws a TypeError, and a page that is not JSON (a
/// captive portal, a wrong address) a FormatException. Both become
/// [UnexpectedAnswer], so one unknown value never crashes a screen.
///
/// [call] receives the abort trigger to pass to the generated method: a call
/// with no answer within [timeout] is aborted, so its connection is closed
/// instead of staying open in the background, and is [ServerUnreachable].
Future<T> callApi<T extends Object>(
  Future<T?> Function(Future<void> abort) call, {
  Duration timeout = responseTimeout,
}) async {
  final result = await _guard(call, timeout);
  // A successful answer with an empty body, where the contract declares one.
  return result ??
      (throw const UnexpectedAnswer(null, 'empty body on a success'));
}

/// [callApi] for an operation that answers no body (204).
Future<void> callApiWithoutResult(
  Future<void> Function(Future<void> abort) call, {
  Duration timeout = responseTimeout,
}) => _guard(call, timeout);

Future<R> _guard<R>(
  Future<R> Function(Future<void> abort) call,
  Duration timeout,
) async {
  final abort = Completer<void>();
  try {
    return await call(abort.future).timeout(timeout);
  } on ApiException catch (error) {
    throw ApiFailure.from(error);
  } on TimeoutException catch (error) {
    abort.complete();
    throw ServerUnreachable(error);
  } on FormatException catch (error) {
    throw UnexpectedAnswer(null, error);
  } on TypeError catch (error) {
    throw UnexpectedAnswer(null, error);
  }
}

/// Why a call to the API failed, so that the screens can show a translated
/// message.
///
/// Codes stay plain strings: a code that this build does not know yet (added
/// by a newer server) still decodes, and the screen falls back to a generic
/// message instead of crashing. The generated enums would throw on it.
sealed class ApiFailure implements Exception {
  const ApiFailure();

  /// Decodes [error], thrown by any call of the generated client.
  factory ApiFailure.from(ApiException error) {
    // The generated client reports a network failure as a 400 with the cause
    // in innerException. It also sets innerException on a decoding failure,
    // as a 500: the status tells them apart.
    if (error.innerException case final cause?) {
      if (cause is RedirectRefused) {
        return UnexpectedAnswer(cause.status, cause);
      }
      return error.code == 400
          ? ServerUnreachable(cause)
          : UnexpectedAnswer(error.code, cause);
    }
    final body = _decode(error.message);
    if (body case {'errors': final List<Object?> errors}) {
      final readable = [
        for (final e in errors)
          if (e case {'code': final String code, 'path': final String path})
            FieldError(
              code: code,
              path: path,
              args: {
                if (e['args'] case final Map<String, Object?> args)
                  for (final MapEntry(:key, :value) in args.entries)
                    if (value is String) key: value,
              },
            ),
      ];
      // The contract always lists at least one error.
      return readable.isEmpty
          ? UnexpectedAnswer(error.code, error.message)
          : RequestRejected(readable);
    }
    if (body case {'code': final String code}) {
      final message = body['message'];
      return ServerError(
        status: error.code,
        code: code,
        message: message is String ? message : '',
      );
    }
    return UnexpectedAnswer(error.code, error.message);
  }

  static Object? _decode(String? text) {
    if (text == null || text.isEmpty) return null;
    try {
      return jsonDecode(text);
    } on FormatException {
      return null;
    }
  }
}

/// No answer: no network, wrong address, TLS failure, or no answer within
/// the connection or response timeout.
final class ServerUnreachable extends ApiFailure {
  const ServerUnreachable([this.cause]);

  /// The underlying error, for logs and debugging, never shown as is.
  final Object? cause;
}

/// The server address was changed in the settings during the call: its answer
/// comes from the previous server, and must not be used.
final class ServerChanged extends ApiFailure {
  const ServerChanged();
}

/// An ApiError answer. [code] is translated by the screens; [message] is a
/// technical detail in English, shown as is.
final class ServerError extends ApiFailure {
  const ServerError({
    required this.status,
    required this.code,
    required this.message,
  });

  final int status;
  final String code;
  final String message;
}

/// A 422 answer: every rule the request broke (ADR 0007).
final class RequestRejected extends ApiFailure {
  const RequestRejected(this.errors);

  final List<FieldError> errors;
}

/// One rule broken by a request: a translated [code], the [path] of the field
/// at fault, and the values the translated message may need.
final class FieldError {
  const FieldError({
    required this.code,
    required this.path,
    required this.args,
  });

  final String code;
  final String path;
  final Map<String, String> args;
}

/// An answer that is not in the contract, or that this build cannot read: a
/// plain-text error, a page that is not JSON, a redirection, a value unknown to
/// this build.
/// [status] is null when the answer was a success that could not be decoded.
final class UnexpectedAnswer extends ApiFailure {
  const UnexpectedAnswer(this.status, [this.cause]);

  final int? status;

  /// What could not be read (the decoding error, or the body of the answer),
  /// for logs and debugging, never shown as is: it names the field that
  /// differs from the contract.
  final Object? cause;
}
