import 'dart:convert';
import 'dart:io';

class OnboardingState {
  const OnboardingState({
    required this.completed,
    this.distro = 'ankooos',
    this.packages = const [],
  });

  final bool completed;
  final String distro;
  final List<String> packages;

  Map<String, Object?> toJson() => {
        'version': 1,
        'completed': completed,
        'distro': distro,
        'packages': packages,
      };

  factory OnboardingState.fromJson(Map<String, Object?> json) {
    final distro = json['distro'];
    final packages = json['packages'];
    return OnboardingState(
      completed: json['completed'] == true,
      distro: distro is String && distro.isNotEmpty ? distro : 'ankooos',
      packages: packages is List
          ? packages.whereType<String>().toList(growable: false)
          : const [],
    );
  }
}

abstract interface class OnboardingStore {
  Future<OnboardingState> load();

  Future<void> save(OnboardingState state);
}

class FileOnboardingStore implements OnboardingStore {
  FileOnboardingStore(this.directory);

  /// App-private runtime directory, not the bind-mounted home inside PRoot.
  final Directory directory;

  File get _file => File('${directory.path}/onboarding.json');

  @override
  Future<OnboardingState> load() async {
    try {
      final file = _file;
      if (!await file.exists()) {
        return const OnboardingState(completed: false);
      }
      final decoded = jsonDecode(await file.readAsString());
      if (decoded is Map) {
        return OnboardingState.fromJson(Map<String, Object?>.from(decoded));
      }
    } on Exception {
      // A damaged marker only means the user sees the guide again.
    }
    return const OnboardingState(completed: false);
  }

  @override
  Future<void> save(OnboardingState state) async {
    final file = _file;
    await file.parent.create(recursive: true);
    await file.writeAsString(jsonEncode(state.toJson()));
  }
}
