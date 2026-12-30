import 'dart:async';
import 'dart:convert';
import 'dart:io';

class AlsEndpoint {
  const AlsEndpoint({required this.port, required this.token});

  final int port;
  final String token;
}

class AlsException implements Exception {
  const AlsException(this.message);

  final String message;

  @override
  String toString() => message;
}

class AlsClient {
  AlsClient(this.home);

  /// App-private runtime home; [alsd] writes its endpoint below `.als/`.
  final Directory home;

  File get _endpointFile => File('${home.path}/.als/endpoint.json');

  Future<AlsEndpoint> endpoint() async {
    final file = _endpointFile;
    if (!await file.exists()) {
      throw const AlsException('The Agent Local Service is not running.');
    }
    try {
      final decoded = jsonDecode(await file.readAsString());
      if (decoded is Map) {
        final port = decoded['port'];
        final token = decoded['token'];
        if (port is int && token is String && token.isNotEmpty) {
          return AlsEndpoint(port: port, token: token);
        }
      }
    } on FormatException {
      throw const AlsException('The Agent Local Service endpoint is invalid.');
    }
    throw const AlsException('The Agent Local Service endpoint is invalid.');
  }

  Future<Map<String, Object?>> status() async {
    final body = await _get('/v1/status');
    if (body is Map) {
      return Map<String, Object?>.from(body);
    }
    throw const AlsException('Unexpected status response.');
  }

  Future<List<Map<String, Object?>>> audit({int limit = 20}) async {
    final body = await _get('/v1/audit?limit=$limit');
    if (body is List) {
      return body
          .whereType<Map>()
          .map(Map<String, Object?>.from)
          .toList(growable: false);
    }
    throw const AlsException('Unexpected audit response.');
  }

  Future<Object?> _get(String path) async {
    final target = await endpoint();
    final client = HttpClient()
      ..connectionTimeout = const Duration(seconds: 3);
    try {
      final request = await client
          .getUrl(Uri.parse('http://127.0.0.1:${target.port}$path'))
          .timeout(const Duration(seconds: 5));
      request.headers
          .set(HttpHeaders.authorizationHeader, 'Bearer ${target.token}');
      final response =
          await request.close().timeout(const Duration(seconds: 10));
      final body = await response.transform(utf8.decoder).join();
      if (response.statusCode != HttpStatus.ok) {
        throw AlsException('The Agent Local Service returned ${response.statusCode}.');
      }
      return jsonDecode(body);
    } on SocketException {
      throw const AlsException('The Agent Local Service is not reachable.');
    } on TimeoutException {
      throw const AlsException('The Agent Local Service did not answer in time.');
    } on FormatException {
      throw const AlsException('The Agent Local Service returned invalid JSON.');
    } finally {
      client.close(force: true);
    }
  }
}
