import 'package:material_ui/material_ui.dart';

import 'l10n/app_localizations.dart';
import 'settings/server_settings.dart';
import 'settings/settings_screen.dart';

class AreaApp extends StatelessWidget {
  const AreaApp({super.key, required this.settings});

  final ServerSettings settings;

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
      home: HomeScreen(settings: settings),
    );
  }
}

/// Placeholder until the workflow list (#66): shows the configured server.
class HomeScreen extends StatelessWidget {
  const HomeScreen({super.key, required this.settings});

  final ServerSettings settings;

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(l10n.appTitle),
        actions: [
          IconButton(
            icon: const Icon(Icons.settings),
            tooltip: l10n.settingsTitle,
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) => SettingsScreen(settings: settings),
              ),
            ),
          ),
        ],
      ),
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: ListenableBuilder(
            listenable: settings,
            builder: (context, _) {
              final address = settings.address;
              return Text(
                address == null
                    ? l10n.homeNoServer
                    : l10n.homeServerAddress(address),
              );
            },
          ),
        ),
      ),
    );
  }
}
