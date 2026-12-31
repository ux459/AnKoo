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

class ApprovalRequest {
  const ApprovalRequest({
    required this.id,
    required this.command,
    required this.reason,
    required this.status,
    required this.createdAt,
    this.cwd,
  });

  final String id;
  final String command;
  final String reason;
  final String status;
  final String createdAt;
  final String? cwd;

  factory ApprovalRequest.fromJson(Map<String, Object?> json) {
    String text(String key, [String fallback = '']) {
      final value = json[key];
      return value is String ? value : fallback;
    }

    final cwd = text('cwd');
    return ApprovalRequest(
      id: text('id'),
      command: text('command'),
      reason: text('reason'),
      status: text('status', 'pending'),
      createdAt: text('createdAt'),
      cwd: cwd.isEmpty ? null : cwd,
    );
  }
}

class RecipeSummary {
  const RecipeSummary({
    required this.name,
    required this.path,
    required this.description,
    required this.packages,
    required this.setup,
    required this.files,
    required this.locked,
    required this.valid,
    this.error,
  });

  final String name;
  final String path;
  final String description;
  final List<String> packages;
  final int setup;
  final int files;
  final bool locked;
  final bool valid;
  final String? error;

  factory RecipeSummary.fromJson(Map<String, Object?> json) {
    String text(String key, [String fallback = '']) {
      final value = json[key];
      return value is String ? value : fallback;
    }

    int count(String key) {
      final value = json[key];
      return value is int ? value : 0;
    }

    final packages = json['packages'];
    final error = text('error');
    return RecipeSummary(
      name: text('name'),
      path: text('path'),
      description: text('description'),
      packages: packages is List
          ? packages.whereType<String>().toList(growable: false)
          : const [],
      setup: count('setup'),
      files: count('files'),
      locked: json['locked'] == true,
      valid: json['valid'] != false,
      error: error.isEmpty ? null : error,
    );
  }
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
    final body = await _request('GET', '/v1/status');
    if (body is Map) {
      return Map<String, Object?>.from(body);
    }
    throw const AlsException('Unexpected status response.');
  }

  Future<List<Map<String, Object?>>> audit({int limit = 20}) async {
    final body = await _request('GET', '/v1/audit?limit=$limit');
    if (body is List) {
      return body
          .whereType<Map>()
          .map(Map<String, Object?>.from)
          .toList(growable: false);
    }
    throw const AlsException('Unexpected audit response.');
  }

  Future<List<ApprovalRequest>> approvals() async {
    final body = await _request('GET', '/v1/approvals');
    if (body is List) {
      return body
          .whereType<Map>()
          .map((entry) => ApprovalRequest.fromJson(Map<String, Object?>.from(entry)))
          .toList(growable: false);
    }
    throw const AlsException('Unexpected approvals response.');
  }

  Future<Map<String, Object?>> decide(
    String id, {
    required bool approve,
  }) async {
    final body = await _request(
      'POST',
      '/v1/approvals/${Uri.encodeComponent(id)}',
      body: jsonEncode({'approve': approve}),
      // Approving can run a command or a recipe; leave room for installs.
      timeout: const Duration(minutes: 5),
    );
    if (body is Map) {
      return Map<String, Object?>.from(body);
    }
    throw const AlsException('Unexpected approval response.');
  }

  Future<List<RecipeSummary>> recipes() async {
    final body = await _request('GET', '/v1/recipes');
    if (body is List) {
      return body
          .whereType<Map>()
          .map((entry) => RecipeSummary.fromJson(Map<String, Object?>.from(entry)))
          .toList(growable: false);
    }
    throw const AlsException('Unexpected recipes response.');
  }

  Future<Map<String, Object?>> lockRecipe(String path) async {
    final body = await _request(
      'POST',
      '/v1/recipes/lock',
      body: jsonEncode({'path': path}),
    );
    if (body is Map) {
      return Map<String, Object?>.from(body);
    }
    throw const AlsException('Unexpected lock response.');
  }

  Future<Map<String, Object?>> applyRecipe(String path) async {
    final body = await _request(
      'POST',
      '/v1/recipes/apply',
      body: jsonEncode({'path': path}),
    );
    if (body is Map) {
      return Map<String, Object?>.from(body);
    }
    throw const AlsException('Unexpected recipe response.');
  }

  Future<Object?> _request(
    String method,
    String path, {
    String? body,
    Duration timeout = const Duration(seconds: 10),
  }) async {
    final target = await endpoint();
    final client = HttpClient()
      ..connectionTimeout = const Duration(seconds: 3);
    try {
      final uri = Uri.parse('http://127.0.0.1:${target.port}$path');
      final request = await client.openUrl(method, uri).timeout(
            const Duration(seconds: 5),
          );
      request.headers
          .set(HttpHeaders.authorizationHeader, 'Bearer ${target.token}');
      if (body != null) {
        request.headers.contentType = ContentType.json;
        request.write(body);
      }
      final response = await request.close().timeout(timeout);
      final payload = await response.transform(utf8.decoder).join();
      if (response.statusCode != HttpStatus.ok) {
        throw AlsException('The Agent Local Service returned ${response.statusCode}.');
      }
      return jsonDecode(payload);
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
