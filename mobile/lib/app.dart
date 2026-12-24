import 'package:material_ui/material_ui.dart';

import 'l10n/app_localizations.dart';
import 'layout/readable_width.dart';
import 'settings/server_settings.dart';
import 'session/login_screen.dart';
import 'session/session.dart';
import 'settings/settings_screen.dart';
import 'workflows/workflows_screen.dart';

class AreaApp extends StatelessWidget {
  const AreaApp({super.key, required this.settings, required this.session});

  final ServerSettings settings;
  final Session session;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      onGenerateTitle: (context) => AppLocalizations.of(context).appTitle,
      theme: ThemeData(colorSchemeSeed: Colors.indigo),
      darkTheme: ThemeData(
        colorSchemeSeed: Colors.indigo,
        brightness: Brightness.dark,
      ),
      // Not AppLocalizations.localizationsDelegates: gen-l10n lists the
      // delegates of flutter_localizations, which only cover the SDK's legacy
      // Material. material_ui ships its own, for every locale it supports.
      localizationsDelegates: const [
        AppLocalizations.delegate,
        ...GlobalMaterialLocalizations.delegates,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      home: HomeScreen(settings: settings, session: session),
    );
  }
}

/// What the app shows: the way to the settings until a usable server address
/// is saved, then the sign-in screen, then the workflow list.
class HomeScreen extends StatelessWidget {
  const HomeScreen({super.key, required this.settings, required this.session});

  final ServerSettings settings;
  final Session session;

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: Listenable.merge([settings, session]),
      builder: (context, _) {
        if (settings.address == null) {
          return _NoServerScreen(settings: settings);
        }
        if (!session.signedIn) {
          return LoginScreen(session: session, settings: settings);
        }
        return WorkflowsScreen(session: session, settings: settings);
      },
    );
  }
}

class _NoServerScreen extends StatelessWidget {
  const _NoServerScreen({required this.settings});

  final ServerSettings settings;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    final refused = settings.refusedAddress;
    final reason = refused == null ? null : validateServerAddress(refused);
    void openSettings() => Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => SettingsScreen(settings: settings),
      ),
    );
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.appTitle),
        actions: [
          IconButton(
            icon: const Icon(Icons.settings),
            tooltip: l10n.settingsTitle,
            onPressed: openSettings,
          ),
        ],
      ),
      body: ReadableSafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                refused == null
                    ? l10n.homeNoServer
                    : l10n.homeServerRefused(refused),
              ),
              if (reason != null) ...[
                const SizedBox(height: 8),
                Text(serverAddressErrorMessage(l10n, reason)),
              ],
              const SizedBox(height: 16),
              FilledButton(
                onPressed: openSettings,
                child: Text(l10n.homeOpenSettings),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
