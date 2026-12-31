import 'package:flutter/widgets.dart';

class AnKooStrings {
  const AnKooStrings._(this._isChinese);

  final bool _isChinese;

  bool get isChinese => _isChinese;

  factory AnKooStrings.of(BuildContext context) {
    return AnKooStrings._(Localizations.localeOf(context).languageCode == 'zh');
  }

  String _pick(String english, String chinese) => _isChinese ? chinese : english;

  String get preparingEnvironment =>
      _pick('Preparing the Debian environment…', '正在准备 Debian 环境…');

  String get environmentUnavailable =>
      _pick('Could not prepare the Debian environment.', '无法准备 Debian 环境。');

  String get retry => _pick('Retry', '重试');

  String get terminalTitle => _pick('AnKoo Terminal', 'AnKoo 终端');

  String get restartShell => _pick('Restart shell', '重启 Shell');

  String get moreActions => _pick('More actions', '更多操作');

  String get tips => _pick('Tips', '小提示');

  String get environmentStatus =>
      _pick('Environment status', '环境状态');

  String get approvals => _pick('Approvals', '待审批');

  String get recipes => _pick('Recipes', '环境配方');

  String verifyingImage(int percent) => _pick(
        'Verifying the Debian image… $percent%',
        '正在校验 Debian 镜像完整性… $percent%',
      );

  String get verifyingImageIndeterminate =>
      _pick('Verifying the Debian image…', '正在校验 Debian 镜像完整性…');

  String extractingImage(int entries) => _pick(
        'Extracting the Debian image… $entries entries restored',
        '正在解压 Debian 文件系统… 已还原 $entries 个条目',
      );

  String get extractingImageIndeterminate =>
      _pick('Extracting the Debian image…', '正在解压 Debian 文件系统…');

  String get validatingImage =>
      _pick('Checking the extracted image…', '正在检查解压结果…');

  String get preparingRuntime =>
      _pick('Preparing the PRoot runtime…', '正在准备 PRoot 运行环境…');

  String terminalOutputFailed(Object error) => _isChinese
      ? '\r\n[AnKoo] 终端输出失败：$error\r\n'
      : '\r\n[AnKoo] Terminal output failed: $error\r\n';

  String shellExited(int code) => _isChinese
      ? '\r\n[AnKoo] Shell 已退出，代码：$code。\r\n'
      : '\r\n[AnKoo] Shell exited with code $code.\r\n';

  String prootStartFailed(Object error) => _isChinese
      ? '[AnKoo] 无法启动 PRoot：$error\r\n'
      : '[AnKoo] Could not start PRoot: $error\r\n';

  String get legalTitle => _pick('Legal & agreements', '法律与协议');

  String get legalIntro => _pick(
        'AnKoo is an open-source project. Please read the licence agreement and '
            'the privacy policy before installing or distributing a build.',
        'AnKoo 是开源项目。在安装或分发任意构建之前，请阅读许可协议与用户隐私协议。',
      );

  String get legalUpdatedLabel => _pick('Last updated', '最后更新');
}
