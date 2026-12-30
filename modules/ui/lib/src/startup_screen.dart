import 'dart:io';

import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'command_runner.dart';
import 'legal_screen.dart';
import 'onboarding_screen.dart';
import 'onboarding_store.dart';
import 'strings.dart';
import 'terminal_screen.dart';

class StartupScreen extends StatefulWidget {
  const StartupScreen({super.key, required this.runtimeProvider});

  final RuntimeProvider runtimeProvider;

  @override
  State<StartupScreen> createState() => _StartupScreenState();
}

class _StartupScreenState extends State<StartupScreen> {
  RuntimePaths? _runtime;
  RuntimeProgress? _progress;
  OnboardingState? _onboarding;
  OnboardingStore? _store;
  RuntimeCommandRunner? _runner;
  Object? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _prepareRuntime();
  }

  Future<void> _prepareRuntime() async {
    setState(() {
      _loading = true;
      _error = null;
      _progress = null;
      _onboarding = null;
      _store = null;
      _runner = null;
    });

    try {
      final runtime = await widget.runtimeProvider.prepare(
        onProgress: (progress) {
          if (!mounted) return;
          setState(() => _progress = progress);
        },
      );
      final store = FileOnboardingStore(Directory(runtime.home).parent);
      final onboarding = await store.load();
      if (!mounted) return;
      setState(() {
        _runtime = runtime;
        _store = store;
        _runner = PtyRuntimeCommandRunner(runtime);
        _onboarding = onboarding;
        _loading = false;
      });
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() {
        _error = error;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AnKooStrings.of(context);
    final theme = Theme.of(context);
    final runtime = _runtime;
    final onboarding = _onboarding;
    if (runtime != null && onboarding != null) {
      return AnimatedSwitcher(
        duration: const Duration(milliseconds: 260),
        child: onboarding.completed
            ? TerminalScreen(
                key: const ValueKey('terminal'),
                runtime: runtime,
              )
            : OnboardingScreen(
                key: const ValueKey('onboarding'),
                store: _store!,
                runner: _runner!,
                onCompleted: () {
                  if (!mounted) return;
                  setState(() {
                    _onboarding = const OnboardingState(completed: true);
                  });
                },
              ),
      );
    }

    return Scaffold(
      body: SafeArea(
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 420),
            child: Padding(
              padding: const EdgeInsets.all(28),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Icon(Icons.terminal, size: 44),
                  const SizedBox(height: 18),
                  Text('AnKoo Linux', style: theme.textTheme.headlineMedium),
                  const SizedBox(height: 10),
                  Text(
                    _loading
                        ? strings.preparingEnvironment
                        : strings.environmentUnavailable,
                    style: theme.textTheme.bodyLarge,
                  ),
                  if (_loading) ...[
                    const SizedBox(height: 24),
                    LinearProgressIndicator(value: _progress?.fraction),
                    if (_progress != null) ...[
                      const SizedBox(height: 10),
                      Text(
                        _progressLabel(strings, _progress!),
                        style: theme.textTheme.bodySmall,
                      ),
                    ],
                  ],
                  if (_error != null) ...[
                    const SizedBox(height: 14),
                    SelectableText(
                      _displayError(_error!),
                      style: TextStyle(color: theme.colorScheme.error),
                    ),
                    const SizedBox(height: 18),
                    FilledButton.icon(
                      onPressed: _prepareRuntime,
                      icon: const Icon(Icons.refresh),
                      label: Text(strings.retry),
                    ),
                  ],
                  const SizedBox(height: 28),
                  TextButton.icon(
                    onPressed: () => Navigator.of(context).push(
                      LegalScreen.route(),
                    ),
                    icon: const Icon(Icons.gavel, size: 18),
                    label: Text(strings.legalTitle),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  String _progressLabel(AnKooStrings strings, RuntimeProgress progress) {
    switch (progress.stage) {
      case RuntimeStage.verifying:
        final fraction = progress.fraction;
        return fraction == null
            ? strings.verifyingImageIndeterminate
            : strings.verifyingImage((fraction * 100).round());
      case RuntimeStage.extracting:
        final completed = progress.completed;
        return completed == null
            ? strings.extractingImageIndeterminate
            : strings.extractingImage(completed);
      case RuntimeStage.validating:
        return strings.validatingImage;
      case RuntimeStage.preparing:
      case RuntimeStage.ready:
        return strings.preparingRuntime;
    }
  }

  String _displayError(Object error) {
    if (error is PlatformException) {
      final message = error.message?.trim();
      return message == null || message.isEmpty
          ? error.code
          : '${error.code}: $message';
    }
    return error.toString();
  }
}
