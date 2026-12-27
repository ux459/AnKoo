import 'package:flutter/services.dart';
import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:material_ui/material_ui.dart';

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
    });

    try {
      final runtime = await widget.runtimeProvider.prepare();
      if (!mounted) return;
      setState(() {
        _runtime = runtime;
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
    final runtime = _runtime;
    if (runtime != null) {
      return AnimatedSwitcher(
        duration: const Duration(milliseconds: 260),
        child: TerminalScreen(key: const ValueKey('terminal'), runtime: runtime),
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
                  Text(
                    'AnKoo Linux',
                    style: Theme.of(context).textTheme.headlineMedium,
                  ),
                  const SizedBox(height: 10),
                  Text(
                    _loading
                        ? strings.preparingEnvironment
                        : strings.environmentUnavailable,
                    style: Theme.of(context).textTheme.bodyLarge,
                  ),
                  if (_loading) ...[
                    const SizedBox(height: 24),
                    const LinearProgressIndicator(),
                  ],
                  if (_error != null) ...[
                    const SizedBox(height: 14),
                    SelectableText(
                      _displayError(_error!),
                      style: TextStyle(color: Theme.of(context).colorScheme.error),
                    ),
                    const SizedBox(height: 18),
                    FilledButton.icon(
                      onPressed: _prepareRuntime,
                      icon: const Icon(Icons.refresh),
                      label: Text(strings.retry),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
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
