import 'package:material_ui/material_ui.dart';

import 'app.dart';
import 'settings/server_settings.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final settings = await ServerSettings.load();
  runApp(AreaApp(settings: settings));
}
