import 'package:flutter/widgets.dart';

class AnKooStrings {
  const AnKooStrings._(this._isChinese);

  final bool _isChinese;

  factory AnKooStrings.of(BuildContext context) {
    return AnKooStrings._(Localizations.localeOf(context).languageCode == 'zh');
  }

  String get preparingEnvironment => _isChinese
      ? '正在准备 Debian 环境…'
      : 'Preparing the Debian environment…';

  String get environmentUnavailable => _isChinese
      ? '无法准备 Debian 环境。'
      : 'Could not prepare the Debian environment.';

  String get retry => _isChinese ? '重试' : 'Retry';

  String get terminalTitle => _isChinese ? 'AnKoo 终端' : 'AnKoo Terminal';

  String get restartShell => _isChinese ? '重启 Shell' : 'Restart shell';

  String terminalOutputFailed(Object error) => _isChinese
      ? '\r\n[AnKoo] 终端输出失败：$error\r\n'
      : '\r\n[AnKoo] Terminal output failed: $error\r\n';

  String shellExited(int code) => _isChinese
      ? '\r\n[AnKoo] Shell 已退出，代码：$code。\r\n'
      : '\r\n[AnKoo] Shell exited with code $code.\r\n';

  String prootStartFailed(Object error) => _isChinese
      ? '[AnKoo] 无法启动 PRoot：$error\r\n'
      : '[AnKoo] Could not start PRoot: $error\r\n';
}
