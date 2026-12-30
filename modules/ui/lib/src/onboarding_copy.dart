import 'package:material_ui/material_ui.dart';

class OnboardingCopy {
  const OnboardingCopy({required this.chinese});

  final bool chinese;

  String _t(String english, String chineseText) =>
      chinese ? chineseText : english;

  String get welcomeTagline => 'Linux on your droid!';

  String get welcomeBody => _t(
        'A pocket-sized Debian runtime with a real Linux terminal, always with you.',
        '口袋里的 Debian 运行时，随时打开一个真正的 Linux 终端。',
      );

  String get startLabel => _t('Get started', '开始使用');

  String get continueLabel => _t('Continue', '继续');

  String get backLabel => _t('Back', '上一步');

  String stepOf(int current, int total) =>
      _t('Step $current of $total', '第 $current 步 / 共 $total 步');

  String get distroTitle => _t('Choose a Linux', '选择 Linux');

  String get distroBody => _t(
        'This preview ships AnKooOS only. More distributions are planned.',
        '当前预览只提供 AnKooOS，后续会加入更多发行版。',
      );

  String get distroName => 'AnKooOS';

  String get distroMeta => _t(
        'Debian trixie · arm64 · technical preview',
        'Debian trixie · arm64 · 技术预览',
      );

  String get distroSoon => _t('Coming later', '敬请期待');

  String get aptTitle => _t('Refresh package lists', '更新软件源');

  String get aptBody => _t(
        'Sync the Debian package index before first use. A network connection is required.',
        '首次使用前同步 Debian 软件索引，需要网络连接。',
      );

  String get aptRunning => _t('Refreshing package lists…', '正在更新软件源…');

  String get aptSuccess => _t('Package lists are ready', '软件源已就绪');

  String get aptFailed => _t('Could not refresh package lists', '软件源更新失败');

  String get aptHint => _t(
        'Check the connection and try again.',
        '请检查网络连接后重试。',
      );

  String get retry => _t('Retry', '重试');

  String get skipForNow => _t(
        'Skip for now (run apt update in the terminal later)',
        '暂时跳过（可稍后在终端手动运行 apt update）',
      );

  String get packagesTitle => _t('Pick software', '选择要安装的软件');

  String get packagesBody => _t(
        'Optional. Installing needs the network; you can skip and add packages later with apt.',
        '可多选，也可以跳过；安装需要网络，之后也可用 apt 自行安装。',
      );

  String installAndContinue(int count) => _t(
        'Install $count and continue',
        '安装 $count 个软件并继续',
      );

  String get skip => _t('Skip', '跳过');

  String get installing => _t('Installing software…', '正在安装软件…');

  String get installSuccess => _t('Software installed', '安装完成');

  String get installFailed => _t('Installation failed', '安装失败');

  String get retryInstall => _t('Retry installation', '重试安装');

  String get readyTitle => _t('You are all set', '一切就绪');

  String get readyBody => _t(
        'The runtime is ready. Jump into the terminal whenever you want.',
        '运行环境已经准备好，随时可以进入终端。',
      );

  String get readyStart => _t('Start using it!', '开始使用！');

  String get readyDistroLabel => _t('Distribution', '发行版');

  String get readyPackagesLabel => _t('Software', '已选软件');

  String readyPackagesValue(int count) =>
      _t('$count installed', '已选 $count 个');

  String get tipsTitle => _t('Before you dive in', '进入终端前的小提示');

  String get tipsBody => _t(
        'A few habits make the terminal much nicer on a phone.',
        '几个小习惯会让手机上的终端更好用。',
      );

  String get enterTerminal => _t('Enter the terminal', '进入终端');

  String get legalLabel => _t('Legal & agreements', '法律与协议');

  List<TipItem> buildTips() => [
        TipItem(
          icon: Icons.copy_all,
          title: _t('Long-press to copy', '长按选择与复制'),
          body: _t(
            'Long-press terminal text to select it, then copy. Paste with the system clipboard.',
            '终端文本长按可选中再复制，粘贴使用系统剪贴板。',
          ),
        ),
        TipItem(
          icon: Icons.wifi,
          title: _t('apt needs the network', 'apt 需要网络'),
          body: _t(
            'apt update and apt install use the network. Check the connection first if they fail.',
            'apt update 与 apt install 需要联网；失败时先检查网络连接。',
          ),
        ),
        TipItem(
          icon: Icons.exit_to_app,
          title: _t('Exit and restart', '退出与重启'),
          body: _t(
            'Type exit to leave the shell; the menu can restart it at any time.',
            '输入 exit 结束 shell，菜单中可以随时重启 Shell。',
          ),
        ),
        TipItem(
          icon: Icons.gavel,
          title: _t('Licences stay available', '协议随时可查'),
          body: _t(
            'The licence agreement and privacy policy live in the terminal menu.',
            '许可协议与隐私协议在终端菜单中随时可以查看。',
          ),
        ),
      ];

  List<PackageOption> buildPackages() => [
        PackageOption(
          name: 'git',
          title: 'Git',
          description: _t('Version control', '版本控制'),
        ),
        PackageOption(
          name: 'wget',
          title: 'wget',
          description: _t('Download files', '命令行下载'),
        ),
        PackageOption(
          name: 'vim',
          title: 'Vim',
          description: _t('Terminal editor', '终端编辑器'),
        ),
        PackageOption(
          name: 'htop',
          title: 'htop',
          description: _t('Process monitor', '进程监控'),
        ),
        PackageOption(
          name: 'python3',
          title: 'Python 3',
          description: _t('Scripts and tooling', '脚本与工具链'),
        ),
        PackageOption(
          name: 'nodejs',
          title: 'Node.js',
          description: _t('JavaScript runtime', 'JavaScript 运行时'),
        ),
      ];
}

class TipItem {
  const TipItem({required this.icon, required this.title, required this.body});

  final IconData icon;
  final String title;
  final String body;
}

class PackageOption {
  const PackageOption({
    required this.name,
    required this.title,
    required this.description,
  });

  final String name;
  final String title;
  final String description;
}
