import 'dart:io';

import 'package:material_ui/material_ui.dart';

import 'als_client.dart';
import 'als_supervisor.dart';
import 'approvals_screen.dart';
import 'strings.dart';

class RecipesScreen extends StatefulWidget {
  const RecipesScreen({super.key, required this.supervisor});

  final AlsSupervisor supervisor;

  static Route<void> route(AlsSupervisor supervisor) => MaterialPageRoute<void>(
        builder: (context) => RecipesScreen(supervisor: supervisor),
      );

  @override
  State<RecipesScreen> createState() => _RecipesScreenState();
}

class _RecipesScreenState extends State<RecipesScreen> {
  bool _loading = true;
  String? _error;
  String? _notice;
  List<RecipeSummary> _recipes = const [];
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
      final recipes = await client.recipes();
      if (!mounted) return;
      setState(() {
        _recipes = recipes;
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

  Future<void> _apply(RecipeSummary recipe) async {
    final copy = _Copy(AnKooStrings.of(context).isChinese);
    setState(() {
      _busy.add(recipe.path);
      _notice = null;
      _error = null;
    });
    final client = AlsClient(Directory(widget.supervisor.runtime.home));
    try {
      final response = await client.applyRecipe(recipe.path);
      if (!mounted) return;
      final id = response['approvalId'];
      setState(() {
        _busy.remove(recipe.path);
        _notice = copy.queued(id is String && id.isNotEmpty ? id : '—');
      });
      await _load();
    } on AlsException catch (error) {
      if (!mounted) return;
      setState(() {
        _busy.remove(recipe.path);
        _error = error.message;
      });
    }
  }

  Future<void> _lock(RecipeSummary recipe) async {
    final copy = _Copy(AnKooStrings.of(context).isChinese);
    setState(() {
      _busy.add(recipe.path);
      _notice = null;
      _error = null;
    });
    final client = AlsClient(Directory(widget.supervisor.runtime.home));
    try {
      await client.lockRecipe(recipe.path);
      if (!mounted) return;
      setState(() {
        _busy.remove(recipe.path);
        _notice = copy.locked;
      });
      await _load();
    } on AlsException catch (error) {
      if (!mounted) return;
      setState(() {
        _busy.remove(recipe.path);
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
            Text(copy.intro, style: theme.textTheme.bodyMedium),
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
                            _error == 'unavailable' ? copy.unavailable : _error!,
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
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Icon(
                                Icons.check_circle_outline,
                                color: theme.colorScheme.primary,
                              ),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Text(
                                  _notice!,
                                  style: theme.textTheme.bodyMedium,
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 8),
                          Align(
                            alignment: Alignment.centerRight,
                            child: TextButton(
                              onPressed: () => Navigator.of(context)
                                  .push(ApprovalsScreen.route(widget.supervisor)),
                              child: Text(copy.reviewApprovals),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              if (_recipes.isEmpty && _error == null)
                Text(copy.empty, style: theme.textTheme.bodyMedium)
              else
                for (final recipe in _recipes) _recipeCard(copy, theme, recipe),
            ],
          ],
        ),
      ),
    );
  }

  Widget _recipeCard(_Copy copy, ThemeData theme, RecipeSummary recipe) {
    final busy = _busy.contains(recipe.path);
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
                  Icon(
                    Icons.inventory_2_outlined,
                    color: recipe.valid
                        ? theme.colorScheme.primary
                        : theme.colorScheme.error,
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Text(recipe.name, style: theme.textTheme.titleMedium),
                  ),
                  if (recipe.locked)
                    Chip(
                      visualDensity: VisualDensity.compact,
                      avatar: const Icon(Icons.lock_outline, size: 16),
                      label: Text(copy.lockedBadge),
                    ),
                ],
              ),
              if (recipe.description.isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(recipe.description, style: theme.textTheme.bodyMedium),
              ],
              if (recipe.packages.isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(
                  recipe.packages.join(' · '),
                  style: theme.textTheme.bodySmall?.copyWith(
                    fontFamily: 'monospace',
                  ),
                ),
              ],
              if (recipe.valid) ...[
                const SizedBox(height: 6),
                Text(
                  copy.details(recipe.packages.length, recipe.setup, recipe.files),
                  style: theme.textTheme.bodySmall,
                ),
              ] else ...[
                const SizedBox(height: 8),
                Text(
                  '${copy.invalid}: ${recipe.error ?? ''}',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.error,
                  ),
                ),
              ],
              const SizedBox(height: 12),
              Wrap(
                alignment: WrapAlignment.end,
                spacing: 8,
                runSpacing: 8,
                children: [
                  OutlinedButton(
                    onPressed: busy || !recipe.valid ? null : () => _lock(recipe),
                    child: Text(copy.lock),
                  ),
                  FilledButton(
                    onPressed: busy || !recipe.valid ? null : () => _apply(recipe),
                    child: Text(copy.apply),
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

  String get title => _t('Recipes', '环境配方');

  String get refresh => _t('Refresh', '刷新');

  String get loading => _t('Loading recipes…', '正在读取配方…');

  String get empty => _t(
        'No recipes yet. Add YAML files under /root/recipes inside AnKooOS.',
        '还没有配方。在 AnKooOS 的 /root/recipes 下添加 YAML 文件即可。',
      );

  String get intro => _t(
        'A recipe lists packages, files and setup commands. Applying it needs '
            'approval, and every run is written to the audit log.',
        '配方描述软件包、文件与初始化命令。应用前需要审批，每次执行都会写入审计日志。',
      );

  String get unavailable => _t(
        'The Agent Local Service did not start. Restart the shell or reopen this screen.',
        'ALS 未能启动，请重启 Shell 或重新打开本页。',
      );

  String get apply => _t('Apply', '应用');

  String get lock => _t('Write lock', '生成锁文件');

  String get locked => _t('Lock file updated.', '锁文件已更新。');

  String get lockedBadge => _t('Locked', '已锁定');

  String get invalid => _t('Recipe is invalid', '配方无效');

  String get reviewApprovals => _t('Review approvals', '查看待审批');

  String queued(String id) => _t(
        'Queued for approval ($id). Confirm it under Approvals.',
        '已加入待审批（$id），请在“待审批”中确认。',
      );

  String details(int packages, int setup, int files) => _t(
        '$packages packages · $setup setup commands · $files files',
        '$packages 个软件包 · $setup 条初始化命令 · $files 个文件',
      );
}
