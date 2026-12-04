import 'package:area_api/api.dart';

Future<void> main() async {
  final client = ApiClient(basePath: 'http://127.0.0.1:18090');
  final session = await AuthApi(client).login(
    Credentials(email: 'demo@example.com', password: 'x'),
  );
  print('connexion : ${session!.token}');
  final workflows = await WorkflowsApi(client).listWorkflows();
  print('workflows : ${workflows!.first.name}, ${workflows.first.nodes.first.kind}, ${workflows.first.nodes.first.params}');
  try {
    await WorkflowsApi(client).getWorkflow('inconnu');
  } on ApiException catch (e) {
    print('erreur : ${e.code}');
  }
}
