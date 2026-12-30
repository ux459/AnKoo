abstract interface class RuntimeProvider {
  Future<RuntimePaths> prepare({void Function(RuntimeProgress progress)? onProgress});
}

enum RuntimeStage {
  verifying('verifying'),
  extracting('extracting'),
  validating('validating'),
  preparing('preparing'),
  ready('ready');

  const RuntimeStage(this.key);

  final String key;

  static RuntimeStage? fromKey(Object? key) {
    for (final stage in RuntimeStage.values) {
      if (stage.key == key) {
        return stage;
      }
    }
    return null;
  }
}

class RuntimeProgress {
  const RuntimeProgress({
    required this.stage,
    this.completed,
    this.total,
    this.detail,
  });

  final RuntimeStage stage;
  final int? completed;
  final int? total;
  final String? detail;

  double? get fraction {
    final total = this.total;
    final completed = this.completed;
    if (total == null || completed == null || total <= 0) {
      return null;
    }
    return (completed / total).clamp(0, 1).toDouble();
  }

  factory RuntimeProgress.fromMap(Map<String, Object?> values) {
    return RuntimeProgress(
      stage: RuntimeStage.fromKey(values['stage']) ?? RuntimeStage.preparing,
      completed: _asInt(values['completed']),
      total: _asInt(values['total']),
      detail: switch (values['detail']) {
        final String detail when detail.isNotEmpty => detail,
        _ => null,
      },
    );
  }

  static int? _asInt(Object? value) => switch (value) {
        final int value => value,
        final num value => value.toInt(),
        _ => null,
      };
}

class RuntimePaths {
  const RuntimePaths({
    required this.proot,
    required this.loader,
    required this.nativeLibraries,
    required this.rootfs,
    required this.home,
    required this.temporary,
    required this.linkBacking,
  });

  final String proot;
  final String loader;
  final String nativeLibraries;
  final String rootfs;
  final String home;
  final String temporary;
  final String linkBacking;

  factory RuntimePaths.fromMap(Map<String, Object?> values) {
    String requiredPath(String key) {
      final value = values[key];
      if (value is! String || value.isEmpty) {
        throw FormatException('Android runtime path "$key" is missing.');
      }
      return value;
    }

    return RuntimePaths(
      proot: requiredPath('proot'),
      loader: requiredPath('loader'),
      nativeLibraries: requiredPath('nativeLibraries'),
      rootfs: requiredPath('rootfs'),
      home: requiredPath('home'),
      temporary: requiredPath('temporary'),
      linkBacking: requiredPath('linkBacking'),
    );
  }

  List<String> get _bindArguments => [
        '-0',
        '-r',
        rootfs,
        '-b',
        '/dev',
        '-b',
        '/proc',
        '-b',
        '/sys',
        '-b',
        '$home:/root',
        '-b',
        '$temporary:/tmp',
        '-w',
        '/root',
      ];

  List<String> get shellArguments => [
        ..._bindArguments,
        '/usr/bin/env',
        '-i',
        'HOME=/root',
        'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
        'TERM=xterm-256color',
        'LANG=C.UTF-8',
        '/bin/bash',
        '--login',
      ];

  /// Runs one login-shell command inside the runtime without an interactive
  /// terminal, for onboarding steps such as `apt-get update`.
  List<String> commandArguments(String command) => [
        ..._bindArguments,
        '/usr/bin/env',
        '-i',
        'HOME=/root',
        'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
        'TERM=dumb',
        'LANG=C.UTF-8',
        'ANKOO_QUIET=1',
        'DEBIAN_FRONTEND=noninteractive',
        'APT_LISTCHANGES_FRONTEND=none',
        '/bin/bash',
        '-lc',
        command,
      ];

  Map<String, String> get shellEnvironment => {
        'LD_LIBRARY_PATH': nativeLibraries,
        'PROOT_LOADER': loader,
        'PROOT_TMP_DIR': temporary,
        'PROOT_L2S_DIR': linkBacking,
        'ANDROID_ROOT': '/system',
        'ANDROID_DATA': '/data',
        'HOME': home,
        'PATH': '/system/bin:/system/xbin',
        'TERM': 'xterm-256color',
        'LANG': 'C.UTF-8',
      };

  /// Environment for [commandArguments]; sets a quiet, non-interactive tone.
  Map<String, String> get commandEnvironment => {
        ...shellEnvironment,
        'TERM': 'dumb',
        'ANKOO_QUIET': '1',
        'DEBIAN_FRONTEND': 'noninteractive',
      };
}
