import 'dart:io';

import 'package:material_ui/material_ui.dart';

import 'als_client.dart';
import 'als_supervisor.dart';
import 'strings.dart';

class AlsStatusScreen extends StatefulWidget {
  const AlsStatusScreen({super.key, required this.supervisor});

  final AlsSupervisor supervisor;

  static Route<void> route(AlsSupervisor supervisor) =>
      MaterialPageRoute<void>(
        builder: (context) => AlsStatusScreen(supervisor: supervisor),
      );

  @override
  State<AlsStatusScreen> createState() => _AlsStatusScreenState();
}

class _AlsStatusScreenState extends State<AlsStatusScreen> {
  bool _loading = true;
  String? _error;
  Map<String, Object?>? _status;
  List<Map<String, Object?>> _audit = const [];

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    final running = await widget.supervisor.ensureRunning();
    if (!mounted) return;
    if (!running) {
      setState(() {
        _loading = false;
        _error = 'unavailable';
      });
      return;
    }
    final client = AlsClient(Directory(widget.supervisor.runtime.home));
    try {
      final status = await client.status();
      final audit = await client.audit(limit: 10);
      if (!mounted) return;
      setState(() {
        _status = status;
        _audit = audit;
        _loading = false;
      });
    } on AlsException catch (error) {
      if (!mounted) return;
      setState(() {
        _error = error.message;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final copy = _Copy(AnKooStrings.of(context).isChinese);
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(
        title: Text(copy.title),
        actions: [
          IconButton(
            tooltip: copy.refresh,
            onPressed: _loading ? null : _load,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 32),
          children: [
            if (_loading) ...[
              const LinearProgressIndicator(),
              const SizedBox(height: 12),
              Text(copy.starting, style: theme.textTheme.bodyMedium),
            ] else if (_error != null) ...[
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(
                            Icons.error_outline,
                            color: theme.colorScheme.error,
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Text(
                              copy.failed,
                              style: theme.textTheme.titleMedium,
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 8),
                      Text(
                        _error == 'unavailable'
                            ? copy.unavailable
                            : _text(_error),
                        style: theme.textTheme.bodyMedium,
                      ),
                    ],
                  ),
                ),
              ),
            ] else ...[
              _statusCard(context, copy),
              const SizedBox(height: 20),
              Text(copy.auditTitle, style: theme.textTheme.titleMedium),
              const SizedBox(height: 8),
              if (_audit.isEmpty)
                Text(copy.auditEmpty, style: theme.textTheme.bodyMedium)
              else
                for (final entry in _audit) _auditTile(context, entry),
            ],
          ],
        ),
      ),
    );
  }

  Widget _statusCard(BuildContext context, _Copy copy) {
    final status = _status ?? const <String, Object?>{};
    final seconds = status['uptimeSeconds'];
    final memory = status['sysBytes'];
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          children: [
            _Row(label: copy.service, value: _text(status['service'])),
            _Row(label: copy.version, value: _text(status['version'])),
            _Row(label: copy.os, value: _text(status['os'])),
            _Row(label: copy.rootfs, value: _text(status['rootfs'])),
            _Row(label: copy.arch, value: _text(status['arch'])),
            _Row(
              label: copy.uptime,
              value: seconds is int ? '${seconds}s' : '—',
            ),
            _Row(
              label: copy.memory,
              value: memory is int
                  ? '${(memory / (1024 * 1024)).toStringAsFixed(1)} MB'
                  : '—',
            ),
          ],
        ),
      ),
    );
  }

  Widget _auditTile(BuildContext context, Map<String, Object?> entry) {
    final theme = Theme.of(context);
    final decision = _text(entry['decision']);
    final command = _text(entry['command']);
    final exitCode = entry['exitCode'];
    final subtitle = StringBuffer(_text(entry['time']))
      ..write(' · ')
      ..write(decision);
    if (exitCode != null) {
      subtitle.write(' · exit ');
      subtitle.write(exitCode);
    }
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Card(
        child: ListTile(
          leading: Icon(
            decision == 'requires_approval'
                ? Icons.lock_outline
                : Icons.play_circle_outline,
            color: decision == 'requires_approval'
                ? theme.colorScheme.error
                : theme.colorScheme.primary,
          ),
          title: Text(
            command.isEmpty ? _text(entry['action']) : command,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
          subtitle: Text(subtitle.toString()),
        ),
      ),
    );
  }
}

String _text(Object? value) {
  if (value == null) {
    return '—';
  }
  final text = value.toString();
  return text.isEmpty ? '—' : text;
}

class _Row extends StatelessWidget {
  const _Row({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 96,
            child: Text(label, style: theme.textTheme.bodyMedium),
          ),
          Expanded(
            child: Text(value, style: theme.textTheme.titleSmall),
          ),
        ],
      ),
    );
  }
}

class _Copy {
  const _Copy(this.chinese);

  final bool chinese;

  String _t(String english, String chineseText) =>
      chinese ? chineseText : english;

  String get title => _t('Environment status', '环境状态');

  String get starting =>
      _t('Starting the Agent Local Service…', '正在启动 ALS…');

  String get refresh => _t('Refresh', '刷新');

  String get failed => _t('Could not read the status', '无法读取状态');

  String get unavailable => _t(
        'The Agent Local Service did not start. Restart the shell or reopen this screen.',
        'ALS 未能启动，请重启 Shell 或重新打开本页。',
      );

  String get auditTitle => _t('Recent audit log', '最近审计日志');

  String get auditEmpty => _t('No audited calls yet.', '还没有审计记录。');

  String get service => _t('Service', '服务');

  String get version => _t('Version', '版本');

  String get os => _t('System', '系统');

  String get rootfs => _t('Image', '镜像');

  String get arch => _t('Architecture', '架构');

  String get uptime => _t('Uptime', '运行时长');

  String get memory => _t('Memory', '内存');
}
