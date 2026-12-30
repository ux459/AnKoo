import 'dart:async';
import 'dart:convert';

import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:flutter_pty/flutter_pty.dart';

class CommandResult {
  const CommandResult({
    required this.exitCode,
    required this.output,
    required this.timedOut,
  });

  final int exitCode;
  final String output;
  final bool timedOut;

  bool get succeeded => !timedOut && exitCode == 0;
}

typedef CommandOutput = void Function(String chunk);

abstract interface class RuntimeCommandRunner {
  Future<CommandResult> run(
    String command, {
    Duration timeout = const Duration(minutes: 6),
    CommandOutput? onOutput,
  });
}

class PtyRuntimeCommandRunner implements RuntimeCommandRunner {
  PtyRuntimeCommandRunner(this.runtime);

  final RuntimePaths runtime;

  @override
  Future<CommandResult> run(
    String command, {
    Duration timeout = const Duration(minutes: 6),
    CommandOutput? onOutput,
  }) async {
    final pty = Pty.start(
      runtime.proot,
      arguments: runtime.commandArguments(command),
      environment: runtime.commandEnvironment,
      workingDirectory: runtime.home,
      rows: 40,
      columns: 120,
    );

    final buffer = StringBuffer();
    final exit = Completer<int>();
    final output = pty.output
        .cast<List<int>>()
        .transform(const Utf8Decoder(allowMalformed: true))
        .listen(
      (chunk) {
        buffer.write(chunk);
        onOutput?.call(chunk);
      },
      onError: (Object _) {},
    );
    pty.exitCode.then((code) {
      if (!exit.isCompleted) {
        exit.complete(code);
      }
    });

    var timedOut = false;
    var exitCode = -1;
    try {
      exitCode = await exit.future.timeout(timeout);
    } on TimeoutException {
      timedOut = true;
      pty.kill();
    } finally {
      await output.cancel();
    }

    return CommandResult(
      exitCode: exitCode,
      output: buffer.toString(),
      timedOut: timedOut,
    );
  }
}
