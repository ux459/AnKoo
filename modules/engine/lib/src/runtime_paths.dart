abstract interface class RuntimeProvider {
  Future<RuntimePaths> prepare();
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

  List<String> get shellArguments => [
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
        '/usr/bin/env',
        '-i',
        'HOME=/root',
        'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
        'TERM=xterm-256color',
        'LANG=C.UTF-8',
        '/bin/bash',
        '--login',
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
}
