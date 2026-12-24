import 'package:material_ui/material_ui.dart';

import '../l10n/app_localizations.dart';
import '../layout/readable_width.dart';
import 'server_settings.dart';

/// The translated message of [error], a refused server address.
String serverAddressErrorMessage(
  AppLocalizations l10n,
  ServerAddressError error,
) => switch (error) {
  ServerAddressError.empty => l10n.errorAddressEmpty,
  ServerAddressError.invalid => l10n.errorAddressInvalid,
  ServerAddressError.notLocal => l10n.errorAddressNotLocal,
};

/// Lets the user change the server address.
class SettingsScreen extends StatefulWidget {
  const SettingsScreen({super.key, required this.settings});

  final ServerSettings settings;

  @override
  State<SettingsScreen> createState() => _SettingsScreenState();
}

class _SettingsScreenState extends State<SettingsScreen> {
  /// Enough for the longest reason on a small screen with the text at 200%.
  static const _errorMaxLines = 12;

  final _formKey = GlobalKey<FormState>();
  late final TextEditingController _address = TextEditingController(
    text: widget.settings.address ?? widget.settings.refusedAddress ?? '',
  );

  @override
  void dispose() {
    _address.dispose();
    super.dispose();
  }

  String? _validate(String? value) {
    final error = validateServerAddress(value ?? '');
    return error == null
        ? null
        : serverAddressErrorMessage(AppLocalizations.of(context), error);
  }

  Future<void> _save() async {
    if (!_formKey.currentState!.validate()) {
      return;
    }
    var saved = true;
    try {
      await widget.settings.setAddress(_address.text);
    } catch (_) {
      saved = false;
    }
    if (!mounted) {
      return;
    }
    final l10n = AppLocalizations.of(context);
    if (saved) {
      _address.text = widget.settings.address ?? '';
    }
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(saved ? l10n.settingsSaved : l10n.settingsSaveFailed),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l10n.settingsTitle)),
      body: ReadableSafeArea(
        child: Form(
          key: _formKey,
          child: ListView(
            padding: const EdgeInsets.all(16),
            children: [
              TextFormField(
                controller: _address,
                decoration: InputDecoration(
                  labelText: l10n.settingsServerLabel,
                  hintText: l10n.settingsServerHint,
                  // One line by default: the reason would be cut.
                  errorMaxLines: _errorMaxLines,
                ),
                keyboardType: TextInputType.url,
                autocorrect: false,
                textInputAction: TextInputAction.done,
                validator: _validate,
                onFieldSubmitted: (_) => _save(),
              ),
              const SizedBox(height: 16),
              FilledButton(onPressed: _save, child: Text(l10n.settingsSave)),
            ],
          ),
        ),
      ),
    );
  }
}
