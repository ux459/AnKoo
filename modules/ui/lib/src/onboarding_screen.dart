import 'dart:async';

import 'package:material_ui/material_ui.dart';

import 'command_runner.dart';
import 'legal_screen.dart';
import 'onboarding_copy.dart';
import 'onboarding_store.dart';
import 'strings.dart';
import 'tips_screen.dart';

enum _Step { welcome, distro, apt, packages, ready, tips }

enum _RunState { idle, running, success, failure }

final _ansiEscape = RegExp(r'\x1B\[[0-9;?]*[ -/]*[@-~]');

class OnboardingScreen extends StatefulWidget {
  const OnboardingScreen({
    super.key,
    required this.store,
    required this.runner,
    this.onCompleted,
  });

  final OnboardingStore store;
  final RuntimeCommandRunner runner;
  final VoidCallback? onCompleted;

  @override
  State<OnboardingScreen> createState() => _OnboardingScreenState();
}

class _OnboardingScreenState extends State<OnboardingScreen> {
  _Step _step = _Step.welcome;
  bool _forward = true;
  bool _launching = false;
  bool _saving = false;

  _RunState _aptState = _RunState.idle;
  String _aptLog = '';
  _RunState _installState = _RunState.idle;
  String _installLog = '';

  final _selected = <String>{'git'};

  void _goTo(_Step step) {
    setState(() {
      _forward = step.index > _step.index;
      _step = step;
    });
    if (step == _Step.apt && _aptState == _RunState.idle) {
      unawaited(_runApt());
    }
  }

  void _start() {
    setState(() => _launching = true);
    Future<void>.delayed(const Duration(milliseconds: 300), () {
      if (!mounted) return;
      setState(() => _launching = false);
      _goTo(_Step.distro);
    });
  }

  Future<void> _runApt() async {
    setState(() {
      _aptState = _RunState.running;
      _aptLog = '';
    });
    final result = await widget.runner.run(
      'apt-get update',
      timeout: const Duration(minutes: 8),
      onOutput: (chunk) {
        if (!mounted) return;
        setState(() => _aptLog = _tail(_aptLog + chunk));
      },
    );
    if (!mounted) return;
    setState(() {
      _aptState = result.succeeded ? _RunState.success : _RunState.failure;
    });
  }

  Future<void> _runInstall() async {
    if (_selected.isEmpty) {
      _goTo(_Step.ready);
      return;
    }
    setState(() {
      _installState = _RunState.running;
      _installLog = '';
    });
    final names = _selected.toList()..sort();
    final result = await widget.runner.run(
      'apt-get install -y --no-install-recommends ${names.join(' ')}',
      timeout: const Duration(minutes: 20),
      onOutput: (chunk) {
        if (!mounted) return;
        setState(() => _installLog = _tail(_installLog + chunk));
      },
    );
    if (!mounted) return;
    setState(() {
      _installState =
          result.succeeded ? _RunState.success : _RunState.failure;
    });
  }

  Future<void> _finish() async {
    setState(() => _saving = true);
    try {
      await widget.store.save(
        OnboardingState(completed: true, packages: _selected.toList()..sort()),
      );
    } on Exception {
      // Still let the user in; the guide simply appears again next launch.
    }
    if (!mounted) return;
    final onCompleted = widget.onCompleted;
    if (onCompleted != null) {
      onCompleted();
    } else {
      setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final copy = OnboardingCopy(chinese: AnKooStrings.of(context).isChinese);
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 480),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 12, 20, 20),
              child: Column(
                children: [
                  _StepIndicator(step: _step, copy: copy),
                  const SizedBox(height: 8),
                  Expanded(
                    child: AnimatedSwitcher(
                      duration: const Duration(milliseconds: 260),
                      switchInCurve: Curves.easeOutCubic,
                      switchOutCurve: Curves.easeInCubic,
                      transitionBuilder: (child, animation) {
                        final slide = Tween<Offset>(
                          begin: Offset(_forward ? 0.06 : -0.06, 0),
                          end: Offset.zero,
                        ).animate(animation);
                        return FadeTransition(
                          opacity: animation,
                          child: SlideTransition(position: slide, child: child),
                        );
                      },
                      child: KeyedSubtree(
                        key: ValueKey(_step),
                        child: _buildStep(context, copy),
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildStep(BuildContext context, OnboardingCopy copy) {
    switch (_step) {
      case _Step.welcome:
        return _buildWelcome(context, copy);
      case _Step.distro:
        return _buildDistro(context, copy);
      case _Step.apt:
        return _buildApt(context, copy);
      case _Step.packages:
        return _buildPackages(context, copy);
      case _Step.ready:
        return _buildReady(context, copy);
      case _Step.tips:
        return _buildTips(context, copy);
    }
  }

  Widget _buildWelcome(BuildContext context, OnboardingCopy copy) {
    final theme = Theme.of(context);
    return Column(
      children: [
        Expanded(
          child: Center(
            child: TweenAnimationBuilder<double>(
              tween: Tween<double>(begin: 0, end: 1),
              duration: const Duration(milliseconds: 700),
              curve: Curves.easeOutCubic,
              builder: (context, value, child) => Opacity(
                opacity: value,
                child: Transform.translate(
                  offset: Offset(0, 18 * (1 - value)),
                  child: Transform.scale(
                    scale: 0.94 + 0.06 * value,
                    child: child,
                  ),
                ),
              ),
              child: AnimatedOpacity(
                opacity: _launching ? 0 : 1,
                duration: const Duration(milliseconds: 260),
                child: AnimatedScale(
                  scale: _launching ? 0.92 : 1,
                  duration: const Duration(milliseconds: 260),
                  curve: Curves.easeIn,
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Container(
                        width: 104,
                        height: 104,
                        decoration: BoxDecoration(
                          shape: BoxShape.circle,
                          color: theme.colorScheme.primaryContainer,
                        ),
                        child: Icon(
                          Icons.terminal,
                          size: 52,
                          color: theme.colorScheme.onPrimaryContainer,
                        ),
                      ),
                      const SizedBox(height: 24),
                      Text(
                        copy.distroName,
                        style: theme.textTheme.displaySmall,
                      ),
                      const SizedBox(height: 8),
                      Text(
                        copy.welcomeTagline,
                        style: theme.textTheme.titleMedium?.copyWith(
                          color: theme.colorScheme.primary,
                        ),
                      ),
                      const SizedBox(height: 16),
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 12),
                        child: Text(
                          copy.welcomeBody,
                          textAlign: TextAlign.center,
                          style: theme.textTheme.bodyMedium,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
        SizedBox(
          width: double.infinity,
          child: FilledButton(
            key: const Key('onboarding-start'),
            onPressed: _launching ? null : _start,
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 14),
              child: Text(copy.startLabel),
            ),
          ),
        ),
        const SizedBox(height: 4),
        TextButton.icon(
          onPressed: () => Navigator.of(context).push(LegalScreen.route()),
          icon: const Icon(Icons.gavel, size: 18),
          label: Text(copy.legalLabel),
        ),
      ],
    );
  }

  Widget _buildDistro(BuildContext context, OnboardingCopy copy) {
    return _Page(
      title: copy.distroTitle,
      body: copy.distroBody,
      children: [
        _DistroCard(
          name: copy.distroName,
          meta: copy.distroMeta,
          selected: true,
          enabled: true,
        ),
        const SizedBox(height: 12),
        _DistroCard(
          name: 'Ubuntu',
          meta: copy.distroSoon,
          selected: false,
          enabled: false,
        ),
        const SizedBox(height: 12),
        _DistroCard(
          name: 'Alpine',
          meta: copy.distroSoon,
          selected: false,
          enabled: false,
        ),
      ],
      actions: [
        FilledButton(
          key: const Key('onboarding-primary'),
          onPressed: () => _goTo(_Step.apt),
          child: Text(copy.continueLabel),
        ),
      ],
    );
  }

  Widget _buildApt(BuildContext context, OnboardingCopy copy) {
    final theme = Theme.of(context);
    final running = _aptState == _RunState.running;
    final failed = _aptState == _RunState.failure;
    return _Page(
      title: copy.aptTitle,
      body: copy.aptBody,
      children: [
        _StatusBanner(
          state: _aptState,
          running: copy.aptRunning,
          success: copy.aptSuccess,
          failure: copy.aptFailed,
        ),
        if (running) ...[
          const SizedBox(height: 12),
          const LinearProgressIndicator(),
        ],
        if (failed) ...[
          const SizedBox(height: 12),
          Text(
            copy.aptHint,
            style: theme.textTheme.bodyMedium
                ?.copyWith(color: theme.colorScheme.error),
          ),
        ],
        if (_aptLog.isNotEmpty) ...[
          const SizedBox(height: 12),
          _LogPanel(text: _plain(_aptLog)),
        ],
        if (failed) ...[
          const SizedBox(height: 8),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(
              onPressed: () => _goTo(_Step.packages),
              child: Text(copy.skipForNow),
            ),
          ),
        ],
      ],
      actions: [
        if (_aptState == _RunState.idle || running)
          FilledButton(
            onPressed: null,
            child: Text(copy.continueLabel),
          ),
        if (_aptState == _RunState.success)
          FilledButton(
            key: const Key('onboarding-primary'),
            onPressed: () => _goTo(_Step.packages),
            child: Text(copy.continueLabel),
          ),
        if (failed) ...[
          TextButton(
            onPressed: () => _goTo(_Step.distro),
            child: Text(copy.backLabel),
          ),
          FilledButton(
            onPressed: _runApt,
            child: Text(copy.retry),
          ),
        ],
      ],
    );
  }

  Widget _buildPackages(BuildContext context, OnboardingCopy copy) {
    final theme = Theme.of(context);
    final options = copy.buildPackages();
    final running = _installState == _RunState.running;
    final failed = _installState == _RunState.failure;
    final succeeded = _installState == _RunState.success;
    return _Page(
      title: copy.packagesTitle,
      body: copy.packagesBody,
      children: [
        for (final option in options)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Card(
              child: CheckboxListTile(
                value: _selected.contains(option.name),
                onChanged: running
                    ? null
                    : (checked) {
                        setState(() {
                          if (checked == true) {
                            _selected.add(option.name);
                          } else {
                            _selected.remove(option.name);
                          }
                        });
                      },
                title: Text(option.title),
                subtitle: Text(option.description),
                controlAffinity: ListTileControlAffinity.trailing,
              ),
            ),
          ),
        if (running || succeeded) ...[
          const SizedBox(height: 4),
          _StatusBanner(
            state: _installState,
            running: copy.installing,
            success: copy.installSuccess,
            failure: copy.installFailed,
          ),
        ],
        if (running) ...[
          const SizedBox(height: 12),
          const LinearProgressIndicator(),
        ],
        if (failed) ...[
          const SizedBox(height: 8),
          Text(
            copy.aptHint,
            style: theme.textTheme.bodyMedium
                ?.copyWith(color: theme.colorScheme.error),
          ),
        ],
        if (_installLog.isNotEmpty) ...[
          const SizedBox(height: 12),
          _LogPanel(text: _plain(_installLog)),
        ],
      ],
      actions: [
        if (running)
          FilledButton(onPressed: null, child: Text(copy.installing))
        else if (failed) ...[
          TextButton(
            onPressed: () => _goTo(_Step.ready),
            child: Text(copy.skip),
          ),
          FilledButton(
            onPressed: _runInstall,
            child: Text(copy.retryInstall),
          ),
        ] else if (succeeded)
          FilledButton(
            key: const Key('onboarding-primary'),
            onPressed: () => _goTo(_Step.ready),
            child: Text(copy.continueLabel),
          )
        else ...[
          TextButton(
            onPressed: () => _goTo(_Step.ready),
            child: Text(copy.skip),
          ),
          FilledButton(
            key: const Key('onboarding-primary'),
            onPressed: _selected.isEmpty ? null : _runInstall,
            child: Text(copy.installAndContinue(_selected.length)),
          ),
        ],
      ],
    );
  }

  Widget _buildReady(BuildContext context, OnboardingCopy copy) {
    final theme = Theme.of(context);
    return _Page(
      title: copy.readyTitle,
      body: copy.readyBody,
      children: [
        Icon(
          Icons.check_circle_outline,
          size: 64,
          color: theme.colorScheme.primary,
        ),
        const SizedBox(height: 20),
        _SummaryRow(label: copy.readyDistroLabel, value: copy.distroName),
        const SizedBox(height: 8),
        _SummaryRow(
          label: copy.readyPackagesLabel,
          value: copy.readyPackagesValue(_selected.length),
        ),
      ],
      actions: [
        FilledButton(
          key: const Key('onboarding-primary'),
          onPressed: () => _goTo(_Step.tips),
          child: Text(copy.readyStart),
        ),
      ],
    );
  }

  Widget _buildTips(BuildContext context, OnboardingCopy copy) {
    return _Page(
      title: copy.tipsTitle,
      body: copy.tipsBody,
      children: [
        TipsList(tips: copy.buildTips()),
      ],
      actions: [
        TextButton(
          onPressed: () => _goTo(_Step.ready),
          child: Text(copy.backLabel),
        ),
        FilledButton(
          key: const Key('onboarding-finish'),
          onPressed: _saving ? null : _finish,
          child: Text(copy.enterTerminal),
        ),
      ],
    );
  }
}

String _tail(String text, {int limit = 2400}) {
  if (text.length <= limit) {
    return text;
  }
  return text.substring(text.length - limit);
}

String _plain(String text) => text.replaceAll(_ansiEscape, '');

class _StepIndicator extends StatelessWidget {
  const _StepIndicator({required this.step, required this.copy});

  final _Step step;
  final OnboardingCopy copy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      children: [
        Text(
          copy.stepOf(step.index + 1, _Step.values.length),
          style: theme.textTheme.bodySmall,
        ),
        const Spacer(),
        for (var index = 0; index < _Step.values.length; index++)
          AnimatedContainer(
            duration: const Duration(milliseconds: 220),
            margin: const EdgeInsets.only(left: 4),
            width: index == step.index ? 18 : 6,
            height: 6,
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(3),
              color: index == step.index
                  ? theme.colorScheme.primary
                  : theme.colorScheme.outlineVariant,
            ),
          ),
      ],
    );
  }
}

class _Page extends StatelessWidget {
  const _Page({
    required this.title,
    required this.body,
    required this.children,
    required this.actions,
  });

  final String title;
  final String body;
  final List<Widget> children;
  final List<Widget> actions;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: SingleChildScrollView(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: theme.textTheme.headlineSmall),
                const SizedBox(height: 8),
                Text(body, style: theme.textTheme.bodyMedium),
                const SizedBox(height: 20),
                ...children,
                const SizedBox(height: 8),
              ],
            ),
          ),
        ),
        const SizedBox(height: 12),
        Wrap(
          alignment: WrapAlignment.end,
          spacing: 8,
          runSpacing: 8,
          children: actions,
        ),
      ],
    );
  }
}

class _DistroCard extends StatelessWidget {
  const _DistroCard({
    required this.name,
    required this.meta,
    required this.selected,
    required this.enabled,
  });

  final String name;
  final String meta;
  final bool selected;
  final bool enabled;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Card(
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: BorderSide(
          color: selected ? theme.colorScheme.primary : Colors.transparent,
        ),
      ),
      child: ListTile(
        leading: Icon(enabled ? Icons.terminal : Icons.hourglass_empty),
        title: Text(name),
        subtitle: Text(meta),
        trailing: selected
            ? Icon(Icons.radio_button_checked, color: theme.colorScheme.primary)
            : null,
        enabled: enabled,
      ),
    );
  }
}

class _StatusBanner extends StatelessWidget {
  const _StatusBanner({
    required this.state,
    required this.running,
    required this.success,
    required this.failure,
  });

  final _RunState state;
  final String running;
  final String success;
  final String failure;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final (Widget icon, String label) = switch (state) {
      _RunState.idle => (const Icon(Icons.sync), running),
      _RunState.running => (
          const SizedBox(
            width: 18,
            height: 18,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          running,
        ),
      _RunState.success => (
          Icon(Icons.check_circle, color: theme.colorScheme.primary),
          success,
        ),
      _RunState.failure => (
          Icon(Icons.error_outline, color: theme.colorScheme.error),
          failure,
        ),
    };
    return Row(
      children: [
        icon,
        const SizedBox(width: 12),
        Expanded(child: Text(label, style: theme.textTheme.bodyMedium)),
      ],
    );
  }
}

class _LogPanel extends StatelessWidget {
  const _LogPanel({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      width: double.infinity,
      constraints: const BoxConstraints(maxHeight: 180),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(8),
      ),
      child: SingleChildScrollView(
        child: SelectableText(
          text,
          style: theme.textTheme.bodySmall?.copyWith(
            fontFamily: 'monospace',
          ),
        ),
      ),
    );
  }
}

class _SummaryRow extends StatelessWidget {
  const _SummaryRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Text(label, style: theme.textTheme.bodyMedium),
        Text(value, style: theme.textTheme.titleSmall),
      ],
    );
  }
}
