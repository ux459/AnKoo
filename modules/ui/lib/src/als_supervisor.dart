import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:flutter_pty/flutter_pty.dart';

import 'als_client.dart';

/// Starts the Agent Local Service and restarts it when it stops answering.
///
/// This is the M1 supervisor: a per-session watchdog. A dedicated service with
/// task tracking replaces it later.
class AlsSupervisor {
  AlsSupervisor(this.runtime);

  final RuntimePaths runtime;

  Pty? _pty;
  StreamSubscription<Uint8List>? _output;
  Timer? _watchdog;
  bool _checking = false;
  bool _disposed = false;

  bool get isRunning => _pty != null;

  Future<bool> ensureRunning({
    Duration timeout = const Duration(seconds: 12),
  }) async {
    if (_disposed) {
      return false;
    }
    final client = AlsClient(Directory(runtime.home));
    if (await _reachable(client)) {
      return true;
    }

    _stop();
    if (!_start()) {
      return false;
    }

    final deadline = DateTime.now().add(timeout);
    while (DateTime.now().isBefore(deadline)) {
      if (await _reachable(client)) {
        return true;
      }
      await Future<void>.delayed(const Duration(milliseconds: 250));
    }
    return false;
  }

  void startWatching() {
    if (_disposed || _watchdog != null) {
      return;
    }
    _watchdog = Timer.periodic(const Duration(seconds: 15), (_) {
      unawaited(_watch());
    });
  }

  Future<void> _watch() async {
    if (_disposed || _checking || !isRunning) {
      return;
    }
    _checking = true;
    try {
      final client = AlsClient(Directory(runtime.home));
      if (await _reachable(client)) {
        return;
      }
      await ensureRunning();
    } finally {
      _checking = false;
    }
  }

  bool _start() {
    try {
      final pty = Pty.start(
        runtime.proot,
        arguments: runtime.commandArguments(
          'exec alsd --listen 127.0.0.1:0 --state-dir /root/.als',
        ),
        environment: runtime.commandEnvironment,
        workingDirectory: runtime.home,
        rows: 24,
        columns: 80,
      );
      _pty = pty;
      _output = pty.output.listen((_) {}, onError: (Object _) {});
      return true;
    } on Exception {
      _pty = null;
      return false;
    }
  }

  Future<bool> _reachable(AlsClient client) async {
    try {
      final endpoint = await client.endpoint();
      final socket = await Socket.connect(
        InternetAddress.loopbackIPv4,
        endpoint.port,
        timeout: const Duration(milliseconds: 400),
      );
      socket.destroy();
      return true;
    } on Exception {
      return false;
    }
  }

  void _stop() {
    _output?.cancel();
    _output = null;
    _pty?.kill();
    _pty = null;
  }

  void dispose() {
    _disposed = true;
    _watchdog?.cancel();
    _watchdog = null;
    _stop();
  }
}
