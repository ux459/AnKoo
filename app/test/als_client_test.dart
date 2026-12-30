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
      switch (request.uri.path) {
        case '/v1/status':
          request.response.write(
            jsonEncode({'service': 'ankoo-als', 'version': '0.1.0'}),
          );
          break;
        case '/v1/audit':
          request.response.write(
            jsonEncode([
              {'action': 'exec', 'decision': 'executed'},
            ]),
          );
          break;
        default:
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
