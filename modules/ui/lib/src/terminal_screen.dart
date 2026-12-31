import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_pty/flutter_pty.dart';
import 'package:xterm/xterm.dart';

import 'als_status_screen.dart';
import 'als_supervisor.dart';
import 'approvals_screen.dart';
import 'legal_screen.dart';
import 'recipes_screen.dart';
import 'session_service.dart';
import 'strings.dart';
import 'tips_screen.dart';

enum _TerminalAction { approvals, recipes, status, tips, legal }

class TerminalScreen extends StatefulWidget {
  const TerminalScreen({super.key, required this.runtime});

  final RuntimePaths runtime;

  @override
  State<TerminalScreen> createState() => _TerminalScreenState();
}

class _TerminalScreenState extends State<TerminalScreen> {
  final _terminal = Terminal(maxLines: 10000);
  final _controller = TerminalController();
  final _service = SessionService();
  late final AlsSupervisor _als = AlsSupervisor(widget.runtime);
  Pty? _pty;
  StreamSubscription<String>? _output;

  @override
  void initState() {
    super.initState();
    _terminal.onOutput = (data) {
      _pty?.write(Uint8List.fromList(utf8.encode(data)));
    };
    _terminal.onResize = (width, height, pixelWidth, pixelHeight) {
      _pty?.resize(height, width);
    };
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _startShell();
      unawaited(_service.start());
      unawaited(_als.ensureRunning());
      _als.startWatching();
    });
  }

  void _startShell() {
    if (!mounted) return;
    try {
      final pty = Pty.start(
        widget.runtime.proot,
        arguments: widget.runtime.shellArguments,
        environment: widget.runtime.shellEnvironment,
        workingDirectory: widget.runtime.home,
        rows: _terminal.viewHeight > 0 ? _terminal.viewHeight : 24,
        columns: _terminal.viewWidth > 0 ? _terminal.viewWidth : 80,
      );
      _pty = pty;
      _output = pty.output
          .cast<List<int>>()
          .transform(const Utf8Decoder(allowMalformed: true))
          .listen(_terminal.write, onError: (Object error) {
        _terminal.write(AnKooStrings.of(context).terminalOutputFailed(error));
      });
      pty.exitCode.then((code) {
        if (mounted) {
          _terminal.write(AnKooStrings.of(context).shellExited(code));
        }
      });
    } catch (error) {
      _terminal.write(AnKooStrings.of(context).prootStartFailed(error));
    }
  }

  Future<void> _restartShell() async {
    await _output?.cancel();
    _output = null;
    _pty?.kill();
    _pty = null;
    _startShell();
  }

  @override
  void dispose() {
    _output?.cancel();
    _pty?.kill();
    _als.dispose();
    unawaited(_service.stop());
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final strings = AnKooStrings.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(strings.terminalTitle),
        actions: [
          IconButton(
            tooltip: strings.restartShell,
            onPressed: _restartShell,
            icon: const Icon(Icons.restart_alt),
          ),
          PopupMenuButton<_TerminalAction>(
            tooltip: strings.moreActions,
            icon: const Icon(Icons.more_vert),
            onSelected: (action) {
              switch (action) {
                case _TerminalAction.approvals:
                  Navigator.of(context)
                      .push(ApprovalsScreen.route(_als));
                  break;
                case _TerminalAction.recipes:
                  Navigator.of(context)
                      .push(RecipesScreen.route(_als));
                  break;
                case _TerminalAction.status:
                  Navigator.of(context)
                      .push(AlsStatusScreen.route(_als));
                  break;
                case _TerminalAction.tips:
                  Navigator.of(context).push(TipsScreen.route());
                  break;
                case _TerminalAction.legal:
                  Navigator.of(context).push(LegalScreen.route());
                  break;
              }
            },
            itemBuilder: (context) => [
              PopupMenuItem<_TerminalAction>(
                value: _TerminalAction.approvals,
                child: ListTile(
                  leading: const Icon(Icons.verified_user_outlined),
                  title: Text(strings.approvals),
                  contentPadding: EdgeInsets.zero,
                ),
              ),
              PopupMenuItem<_TerminalAction>(
                value: _TerminalAction.recipes,
                child: ListTile(
                  leading: const Icon(Icons.inventory_2_outlined),
                  title: Text(strings.recipes),
                  contentPadding: EdgeInsets.zero,
                ),
              ),
              PopupMenuItem<_TerminalAction>(
                value: _TerminalAction.status,
                child: ListTile(
                  leading: const Icon(Icons.monitor_heart_outlined),
                  title: Text(strings.environmentStatus),
                  contentPadding: EdgeInsets.zero,
                ),
              ),
              PopupMenuItem<_TerminalAction>(
                value: _TerminalAction.tips,
                child: ListTile(
                  leading: const Icon(Icons.lightbulb_outline),
                  title: Text(strings.tips),
                  contentPadding: EdgeInsets.zero,
                ),
              ),
              PopupMenuItem<_TerminalAction>(
                value: _TerminalAction.legal,
                child: ListTile(
                  leading: const Icon(Icons.gavel),
                  title: Text(strings.legalTitle),
                  contentPadding: EdgeInsets.zero,
                ),
              ),
            ],
          ),
        ],
      ),
      body: SafeArea(
        child: TerminalView(
          _terminal,
          controller: _controller,
          autofocus: true,
          backgroundOpacity: 1,
        ),
      ),
    );
  }
}
