import 'package:material_ui/material_ui.dart';

import 'app.dart';
import 'session/session.dart';
import 'session/token_store.dart';
import 'settings/server_settings.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final settings = await ServerSettings.load();
  final session = await Session.load(settings, const SecureTokenStore());
  runApp(AreaApp(settings: settings, session: session));
}
