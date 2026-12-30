import 'dart:io';

import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:ankoo_ui/ankoo_ui.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

class _MemoryStore implements OnboardingStore {
  OnboardingState? saved;

  @override
  Future<OnboardingState> load() async =>
      saved ?? const OnboardingState(completed: false);

  @override
  Future<void> save(OnboardingState state) async => saved = state;
}

class _FakeRunner implements RuntimeCommandRunner {
  _FakeRunner({this.failAptTimes = 0});

  int failAptTimes;
  final commands = <String>[];

  @override
  Future<CommandResult> run(
    String command, {
    Duration timeout = const Duration(minutes: 1),
    CommandOutput? onOutput,
  }) async {
    commands.add(command);
    onOutput?.call('running: $command\n');
    final failing = command.startsWith('apt-get update') && failAptTimes > 0;
    if (failing) {
      failAptTimes -= 1;
    }
    return CommandResult(
      exitCode: failing ? 100 : 0,
      output: 'running: $command',
      timedOut: false,
    );
  }
}

Future<void> _pumpOnboarding(
  WidgetTester tester, {
  required OnboardingStore store,
  required RuntimeCommandRunner runner,
  VoidCallback? onCompleted,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      supportedLocales: const [Locale('en'), Locale('zh')],
      home: OnboardingScreen(
        store: store,
        runner: runner,
        onCompleted: onCompleted,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<void> _advance(WidgetTester tester, Key key) async {
  await tester.tap(find.byKey(key));
  await tester.pump(const Duration(milliseconds: 350));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('walks through the staged onboarding flow', (tester) async {
    final store = _MemoryStore();
    final runner = _FakeRunner();
    var completed = false;

    await _pumpOnboarding(
      tester,
      store: store,
      runner: runner,
      onCompleted: () => completed = true,
    );

    expect(find.text('Linux on your droid!'), findsOneWidget);

    await _advance(tester, const Key('onboarding-start'));
    expect(find.text('Choose a Linux'), findsOneWidget);

    await _advance(tester, const Key('onboarding-primary'));
    expect(find.text('Package lists are ready'), findsOneWidget);
    expect(runner.commands, contains('apt-get update'));

    await _advance(tester, const Key('onboarding-primary'));
    expect(find.text('Pick software'), findsOneWidget);

    await _advance(tester, const Key('onboarding-primary'));
    expect(find.text('Software installed'), findsOneWidget);
    expect(
      runner.commands.last,
      contains('apt-get install -y --no-install-recommends git'),
    );

    await _advance(tester, const Key('onboarding-primary'));
    expect(find.text('You are all set'), findsOneWidget);

    await _advance(tester, const Key('onboarding-primary'));
    expect(find.text('Before you dive in'), findsOneWidget);

    await _advance(tester, const Key('onboarding-finish'));
    expect(completed, isTrue);
    expect(store.saved?.completed, isTrue);
    expect(store.saved?.packages, ['git']);
  });

  testWidgets('returns to the refresh step when apt fails', (tester) async {
    final store = _MemoryStore();
    final runner = _FakeRunner(failAptTimes: 1);

    await _pumpOnboarding(tester, store: store, runner: runner);
    await _advance(tester, const Key('onboarding-start'));
    await _advance(tester, const Key('onboarding-primary'));

    expect(find.text('Could not refresh package lists'), findsOneWidget);

    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(find.text('Package lists are ready'), findsOneWidget);
    expect(runner.commands.where((c) => c == 'apt-get update').length, 2);
  });

  testWidgets('can skip the software step', (tester) async {
    final store = _MemoryStore();
    final runner = _FakeRunner();

    await _pumpOnboarding(tester, store: store, runner: runner);
    await _advance(tester, const Key('onboarding-start'));
    await _advance(tester, const Key('onboarding-primary'));
    await _advance(tester, const Key('onboarding-primary'));

    await tester.tap(find.text('Skip'));
    await tester.pumpAndSettle();
    expect(find.text('You are all set'), findsOneWidget);
  });

  test('persists onboarding state in the runtime home', () async {
    final directory = await Directory.systemTemp.createTemp('ankoo-onboarding');
    addTearDown(() => directory.delete(recursive: true));

    final store = FileOnboardingStore(directory);
    expect((await store.load()).completed, isFalse);

    await store.save(
      const OnboardingState(completed: true, packages: ['git', 'vim']),
    );

    final loaded = await store.load();
    expect(loaded.completed, isTrue);
    expect(loaded.packages, ['git', 'vim']);
  });

  test('builds non-interactive commands for the runtime', () {
    const runtime = RuntimePaths(
      proot: '/native/libproot.so',
      loader: '/native/libproot-loader.so',
      nativeLibraries: '/native',
      rootfs: '/data/rootfs',
      home: '/data/home',
      temporary: '/data/tmp',
      linkBacking: '/data/l2s',
    );

    final args = runtime.commandArguments('apt-get update');
    expect(args.sublist(args.length - 3), ['/bin/bash', '-lc', 'apt-get update']);
    expect(runtime.commandEnvironment['ANKOO_QUIET'], '1');
    expect(runtime.shellArguments.last, '--login');
  });
}
