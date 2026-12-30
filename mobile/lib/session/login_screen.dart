import 'package:material_ui/material_ui.dart';

import '../api/api_failure.dart';
import '../api/failure_message.dart';
import '../l10n/app_localizations.dart';
import '../layout/readable_width.dart';
import '../settings/server_settings.dart';
import '../settings/settings_screen.dart';
import 'oidc_browser.dart';
import 'oidc_message.dart';
import 'session.dart';

/// Signs in with an email and a password (`POST /auth/token`, ADR 0008), or
/// with Google (ADR 0029).
class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key, required this.session, required this.settings});

  final Session session;
  final ServerSettings settings;

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  final _form = GlobalKey<FormState>();
  final _email = TextEditingController();
  final _password = TextEditingController();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (!_form.currentState!.validate()) return;
    final l10n = AppLocalizations.of(context);
    await _run(() async {
      try {
        await widget.session.signIn(_email.text.trim(), _password.text);
        return null;
      } on ApiFailure catch (failure) {
        return failureMessage(l10n, failure);
      }
    });
  }

  Future<void> _continueWithGoogle() async {
    final l10n = AppLocalizations.of(context);
    await _run(() async {
      try {
        await widget.session.signInWithOidc();
        return null;
      } on OidcFailure catch (failure) {
        return oidcFailureMessage(l10n, failure);
      } on ApiFailure catch (failure) {
        return oidcRefusalMessage(l10n, failure);
      }
    });
  }

  /// Runs one sign-in at a time, and shows the message it gives when it
  /// fails. On success, the app shows the workflow list.
  Future<void> _run(Future<String?> Function() signIn) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    String? error;
    try {
      error = await signIn();
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
          _error = error;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.loginTitle),
        actions: [
          IconButton(
            icon: const Icon(Icons.settings),
            tooltip: l10n.settingsTitle,
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => SettingsScreen(settings: widget.settings),
              ),
            ),
          ),
        ],
      ),
      body: ReadableSafeArea(
        child: Form(
          key: _form,
          child: AutofillGroup(
            child: ListView(
              padding: const EdgeInsets.all(16),
              children: [
                Text(l10n.homeServerAddress(widget.settings.address ?? '')),
                const SizedBox(height: 16),
                TextFormField(
                  controller: _email,
                  decoration: InputDecoration(labelText: l10n.loginEmail),
                  keyboardType: TextInputType.emailAddress,
                  autofillHints: const [AutofillHints.email],
                  textInputAction: TextInputAction.next,
                  validator: (value) => (value ?? '').trim().isEmpty
                      ? l10n.loginEmailRequired
                      : null,
                ),
                const SizedBox(height: 16),
                TextFormField(
                  controller: _password,
                  decoration: InputDecoration(labelText: l10n.loginPassword),
                  obscureText: true,
                  autofillHints: const [AutofillHints.password],
                  textInputAction: TextInputAction.done,
                  onFieldSubmitted: (_) => _busy ? null : _submit(),
                  validator: (value) =>
                      (value ?? '').isEmpty ? l10n.loginPasswordRequired : null,
                ),
                if (_error case final error?) ...[
                  const SizedBox(height: 16),
                  Semantics(
                    liveRegion: true,
                    child: Text(
                      error,
                      style: TextStyle(
                        color: Theme.of(context).colorScheme.error,
                      ),
                    ),
                  ),
                ],
                const SizedBox(height: 24),
                FilledButton(
                  onPressed: _busy ? null : _submit,
                  child: Text(l10n.loginSubmit),
                ),
                const SizedBox(height: 16),
                Text(l10n.loginOr, textAlign: TextAlign.center),
                const SizedBox(height: 16),
                OutlinedButton(
                  onPressed: _busy ? null : _continueWithGoogle,
                  child: Text(l10n.loginWithGoogle),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
