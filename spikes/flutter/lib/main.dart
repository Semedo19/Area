import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';

const serverUrl = 'http://10.0.2.2:8080';
const timeout = Duration(seconds: 5);

void main() => runApp(SpikeApp(client: http.Client()));

class SpikeApp extends StatelessWidget {
  const SpikeApp({super.key, required this.client});

  final http.Client client;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Test de connexion',
      home: PingScreen(client: client),
    );
  }
}

class PingScreen extends StatefulWidget {
  const PingScreen({super.key, required this.client});

  final http.Client client;

  @override
  State<PingScreen> createState() => _PingScreenState();
}

class _PingScreenState extends State<PingScreen> {
  bool _loading = false;
  String? _message;
  bool _isError = false;

  Future<void> _ping() async {
    setState(() {
      _loading = true;
      _message = 'Appel en cours…';
      _isError = false;
    });
    String message;
    bool isError = true;
    try {
      final response = await widget.client.get(Uri.parse('$serverUrl/ping')).timeout(timeout);
      if (response.statusCode != 200) {
        message = 'Le serveur a répondu avec une erreur HTTP ${response.statusCode}.';
      } else {
        final body = jsonDecode(response.body);
        final status = body is Map ? body['status'] : null;
        if (status is String) {
          message = 'Statut reçu : $status';
          isError = false;
        } else {
          message = 'Réponse inattendue du serveur.';
        }
      }
    } on FormatException {
      message = 'Réponse inattendue du serveur.';
    } catch (_) {
      message = "Le serveur ne répond pas ($serverUrl). Vérifiez qu'il est lancé.";
    }
    if (!mounted) return;
    setState(() {
      _loading = false;
      _message = message;
      _isError = isError;
    });
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Test de connexion')),
      body: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const Text('Serveur : $serverUrl'),
            const SizedBox(height: 12),
            FilledButton(onPressed: _loading ? null : _ping, child: const Text('Tester /ping')),
            const SizedBox(height: 12),
            if (_message != null)
              Semantics(
                liveRegion: true,
                child: Text(
                  _message!,
                  style: _isError ? TextStyle(color: Theme.of(context).colorScheme.error) : null,
                ),
              ),
          ],
        ),
      ),
    );
  }
}
