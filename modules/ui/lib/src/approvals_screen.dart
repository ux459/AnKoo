import 'dart:io';

import 'package:material_ui/material_ui.dart';

import 'als_client.dart';
import 'als_supervisor.dart';
import 'strings.dart';

class ApprovalsScreen extends StatefulWidget {
  const ApprovalsScreen({super.key, required this.supervisor});

  final AlsSupervisor supervisor;

  static Route<void> route(AlsSupervisor supervisor) =>
      MaterialPageRoute<void>(
        builder: (context) => ApprovalsScreen(supervisor: supervisor),
      );

  @override
  State<ApprovalsScreen> createState() => _ApprovalsScreenState();
}

class _ApprovalsScreenState extends State<ApprovalsScreen> {
  bool _loading = true;
  String? _error;
  String? _notice;
  List<ApprovalRequest> _requests = const [];
  final _busy = <String>{};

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
      final requests = await client.approvals();
      if (!mounted) return;
      setState(() {
        _requests = requests;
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

  Future<void> _decide(ApprovalRequest request, bool approve) async {
    final copy = _Copy(AnKooStrings.of(context).isChinese);
    setState(() {
      _busy.add(request.id);
      _notice = null;
      _error = null;
    });
    final client = AlsClient(Directory(widget.supervisor.runtime.home));
    try {
      final response = await client.decide(request.id, approve: approve);
      if (!mounted) return;
      final status = response['status'];
      setState(() {
        _busy.remove(request.id);
        if (approve && status == 'executed') {
          _notice = copy.approvedExecuted;
        } else if (approve) {
          _notice = copy.approved;
        } else {
          _notice = copy.denied;
        }
      });
      await _load();
    } on AlsException catch (error) {
      if (!mounted) return;
      setState(() {
        _busy.remove(request.id);
        _error = error.message;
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
            Text(copy.caution, style: theme.textTheme.bodyMedium),
            const SizedBox(height: 16),
            if (_loading) ...[
              const LinearProgressIndicator(),
              const SizedBox(height: 12),
              Text(copy.loading, style: theme.textTheme.bodyMedium),
            ] else ...[
              if (_error != null)
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(16),
                    child: Row(
                      children: [
                        Icon(Icons.error_outline, color: theme.colorScheme.error),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Text(
                            _error == 'unavailable'
                                ? copy.unavailable
                                : _error!,
                            style: theme.textTheme.bodyMedium,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              if (_notice != null)
                Padding(
                  padding: const EdgeInsets.only(bottom: 12),
                  child: Card(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Row(
                        children: [
                          Icon(
                            Icons.check_circle_outline,
                            color: theme.colorScheme.primary,
                          ),
                          const SizedBox(width: 12),
                          Expanded(
                            child: Text(_notice!, style: theme.textTheme.bodyMedium),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              if (_requests.isEmpty && _error == null)
                Text(copy.empty, style: theme.textTheme.bodyMedium)
              else
                for (final request in _requests)
                  _requestCard(context, copy, theme, request),
            ],
          ],
        ),
      ),
    );
  }

  Widget _requestCard(
    BuildContext context,
    _Copy copy,
    ThemeData theme,
    ApprovalRequest request,
  ) {
    final busy = _busy.contains(request.id);
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(Icons.lock_outline, color: theme.colorScheme.error),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(
                      request.reason,
                      style: theme.textTheme.titleMedium,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 12),
              Container(
                width: double.infinity,
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainerHighest,
                  borderRadius: BorderRadius.circular(8),
                ),
                child: SelectableText(
                  request.command,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontFamily: 'monospace',
                  ),
                ),
              ),
              if (request.cwd != null) ...[
                const SizedBox(height: 6),
                Text(
                  request.cwd!,
                  style: theme.textTheme.bodySmall,
                ),
              ],
              const SizedBox(height: 6),
              Text(request.createdAt, style: theme.textTheme.bodySmall),
              const SizedBox(height: 12),
              Wrap(
                alignment: WrapAlignment.end,
                spacing: 8,
                runSpacing: 8,
                children: [
                  OutlinedButton(
                    onPressed:
                        busy ? null : () => _decide(request, false),
                    child: Text(copy.deny),
                  ),
                  FilledButton(
                    onPressed: busy ? null : () => _decide(request, true),
                    child: Text(copy.approve),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Copy {
  const _Copy(this.chinese);

  final bool chinese;

  String _t(String english, String chineseText) =>
      chinese ? chineseText : english;

  String get title => _t('Pending approvals', '待审批');

  String get refresh => _t('Refresh', '刷新');

  String get loading => _t('Loading requests…', '正在读取请求…');

  String get empty => _t('No pending approvals.', '没有待审批的请求。');

  String get unavailable => _t(
        'The Agent Local Service did not start. Restart the shell or reopen this screen.',
        'ALS 未能启动，请重启 Shell 或重新打开本页。',
      );

  String get caution => _t(
        'Approving runs the command as root inside AnKooOS. Read it first.',
        '批准后将在 AnKooOS 内以 root 执行该命令，请先确认内容。',
      );

  String get approve => _t('Approve', '批准');

  String get deny => _t('Deny', '拒绝');

  String get approvedExecuted => _t('Approved and executed.', '已批准并执行。');

  String get approved => _t('Approved.', '已批准。');

  String get denied => _t('Request denied.', '已拒绝该请求。');
}
