import 'dart:convert';
import 'dart:io';

import 'package:ankoo_ui/ankoo_ui.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  const token = 'test-token';
  late HttpServer server;
  late Directory home;

  setUp(() async {
    home = await Directory.systemTemp.createTemp('ankoo-als');
    server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
    server.listen((request) async {
      if (request.headers.value(HttpHeaders.authorizationHeader) !=
          'Bearer $token') {
        request.response.statusCode = HttpStatus.unauthorized;
        await request.response.close();
        return;
      }
      request.response.headers.contentType = ContentType.json;
      final path = request.uri.path;
      if (path == '/v1/status') {
        request.response.write(
          jsonEncode({'service': 'ankoo-als', 'version': '0.1.0'}),
        );
      } else if (path == '/v1/audit') {
        request.response.write(
          jsonEncode([
            {'action': 'exec', 'decision': 'executed'},
          ]),
        );
      } else if (path == '/v1/approvals') {
        request.response.write(
          jsonEncode([
            {
              'id': 'abc',
              'command': 'apt-get install -y git',
              'reason': 'package installation or removal',
              'status': 'pending',
              'createdAt': '2026-01-01T00:00:00Z',
            },
          ]),
        );
      } else if (path.startsWith('/v1/approvals/') &&
          request.method == 'POST') {
        request.response.write(jsonEncode({'status': 'executed'}));
      } else if (path == '/v1/recipes' && request.method == 'GET') {
        request.response.write(
          jsonEncode([
            {
              'name': 'dev-tools',
              'path': '/root/recipes/dev-tools.yaml',
              'description': 'Toolbox for AnKooOS',
              'packages': ['git', 'ripgrep'],
              'setup': 1,
              'files': 0,
              'locked': false,
              'valid': true,
            },
            {
              'name': 'broken',
              'path': '/root/recipes/broken.yaml',
              'packages': <String>[],
              'setup': 0,
              'files': 0,
              'locked': false,
              'valid': false,
              'error': 'recipe is invalid: name must use 1-40 characters',
            },
          ]),
        );
      } else if (path == '/v1/recipes/apply' && request.method == 'POST') {
        request.response.write(
          jsonEncode({
            'requiresApproval': true,
            'approvalId': 'recipe-1',
            'reason': 'recipe application installs packages and runs setup commands',
          }),
        );
      } else if (path == '/v1/recipes/lock' && request.method == 'POST') {
        request.response.write(jsonEncode({'schema': 1, 'recipe': 'dev-tools'}));
      } else {
        request.response.statusCode = HttpStatus.notFound;
      }
      await request.response.close();
    });

    final alsDirectory = Directory('${home.path}/.als');
    await alsDirectory.create(recursive: true);
    await File('${alsDirectory.path}/endpoint.json').writeAsString(
      jsonEncode({'port': server.port, 'token': token}),
    );
  });

  tearDown(() async {
    await server.close(force: true);
    await home.delete(recursive: true);
  });

  test('reads status and audit from the local service', () async {
    final client = AlsClient(home);

    final status = await client.status();
    expect(status['service'], 'ankoo-als');
    expect(status['version'], '0.1.0');

    final audit = await client.audit(limit: 5);
    expect(audit.single['decision'], 'executed');
  });

  test('reads and decides approvals', () async {
    final client = AlsClient(home);

    final approvals = await client.approvals();
    expect(approvals, hasLength(1));
    expect(approvals.single.id, 'abc');
    expect(approvals.single.command, 'apt-get install -y git');
    expect(approvals.single.reason, 'package installation or removal');

    final decision = await client.decide('abc', approve: true);
    expect(decision['status'], 'executed');
  });

  test('lists recipes and queues an apply', () async {
    final client = AlsClient(home);

    final recipes = await client.recipes();
    expect(recipes, hasLength(2));
    expect(recipes.first.name, 'dev-tools');
    expect(recipes.first.packages, ['git', 'ripgrep']);
    expect(recipes.first.valid, isTrue);
    expect(recipes.first.locked, isFalse);
    expect(recipes.last.valid, isFalse);
    expect(recipes.last.error, isNotNull);

    final queued = await client.applyRecipe(recipes.first.path);
    expect(queued['requiresApproval'], isTrue);
    expect(queued['approvalId'], 'recipe-1');

    final lock = await client.lockRecipe(recipes.first.path);
    expect(lock['recipe'], 'dev-tools');
  });

  test('reports a missing endpoint', () async {
    await File('${home.path}/.als/endpoint.json').delete();
    final client = AlsClient(home);

    await expectLater(client.status(), throwsA(isA<AlsException>()));
  });

  test('reports unauthorized responses', () async {
    final otherHome = await Directory.systemTemp.createTemp('ankoo-als-bad');
    addTearDown(() => otherHome.delete(recursive: true));
    final alsDirectory = Directory('${otherHome.path}/.als');
    await alsDirectory.create(recursive: true);
    await File('${alsDirectory.path}/endpoint.json').writeAsString(
      jsonEncode({'port': server.port, 'token': 'wrong-token'}),
    );

    final client = AlsClient(otherHome);
    await expectLater(client.status(), throwsA(isA<AlsException>()));
  });
}
