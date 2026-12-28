class LegalSection {
  const LegalSection(this.heading, this.body);

  final String heading;
  final String body;
}

class LegalDocument {
  const LegalDocument({
    required this.title,
    required this.summary,
    required this.updated,
    required this.sections,
  });

  final String title;
  final String summary;
  final String updated;
  final List<LegalSection> sections;
}

const legalUpdatedDate = '2026-12-28';

List<LegalDocument> legalDocuments({required bool chinese}) => [
      chinese ? _licenseChinese : _licenseEnglish,
      chinese ? _privacyChinese : _privacyEnglish,
    ];

const _licenseChinese = LegalDocument(
  title: 'AnKoo 许可协议',
  summary: '应用 AGPL-3.0，引擎与界面模块 MIT，第三方组件遵循各自许可证。',
  updated: legalUpdatedDate,
  sections: [
    LegalSection(
      '1. 协议范围',
      '本协议适用于 AnKoo Linux（下称“本软件”）的 Android 应用、内置 Debian '
          '根文件系统、Termux PRoot 运行时及其文档。安装、复制或分发本软件，即表示你'
          '已阅读并接受本协议；如不同意，请停止使用并删除本软件。',
    ),
    LegalSection(
      '2. 开源许可证',
      'AnKoo 组合应用以 GNU Affero 通用公共许可证第 3 版（AGPL-3.0）发布。'
          'modules/engine 与 modules/ui 以 MIT 许可证发布。Debian 软件包、PRoot、'
          'libtalloc、libandroid-shmem、Flutter 及 Dart 依赖遵循各自许可证。'
          '完整文本见发行版中的 LICENSE、LICENSES.md、LICENSES/ 目录以及仓库中的'
          '同一路径。',
    ),
    LegalSection(
      '3. 你获得的权利',
      '在遵守 AGPL-3.0 的前提下，你可以运行、研究、修改与再分发本软件。分发修改版'
          '时，你须提供对应的完整源代码，并保留原有的版权声明与许可证文本。',
    ),
    LegalSection(
      '4. 使用限制',
      '你不得移除或隐藏许可证与版权声明；不得将本软件用于违法用途；不得暗示原作者'
          '为你的修改版提供担保或背书。',
    ),
    LegalSection(
      '5. 无担保声明',
      '本软件按“现状”提供，不附带任何明示或默示担保，包括但不限于适销性、特定用途'
          '适用性、所有权与不侵权担保。',
    ),
    LegalSection(
      '6. 责任限制',
      '在适用法律允许的最大范围内，作者与贡献者不对任何直接、间接、偶发、特殊或'
          '后果性损害承担责任，包括数据丢失、设备损坏、业务中断或利润损失。',
    ),
    LegalSection(
      '7. 第三方与商标',
      'Debian 是 Software in the Public Interest, Inc. 的注册商标；Android、'
          'Flutter、Termux 等名称归各自权利人所有。AnKoo 与上述项目不存在隶属或'
          '赞助关系。',
    ),
    LegalSection(
      '8. 协议更新与终止',
      '本协议可能随版本更新，更新后的文本会在应用内公布。你违反本协议时，依据本'
          '协议获得的授权自动终止；终止后你仍须履行 AGPL-3.0 对已分发副本的要求。',
    ),
    LegalSection(
      '9. 联系方式',
      '许可与合规问题请联系 ux459@foxmail.com，或在 '
          'https://github.com/ux459/AnKoo 提交 Issue。',
    ),
  ],
);

const _privacyChinese = LegalDocument(
  title: 'AnKoo 用户隐私协议',
  summary: '本地优先：不需要账号，没有遥测，也不会在后台上传数据。',
  updated: legalUpdatedDate,
  sections: [
    LegalSection(
      '1. 概要',
      'AnKoo 以本地运行为设计前提。应用不要求注册账号，不包含统计分析、广告或崩溃'
          '上报 SDK，默认也不会向作者或任何第三方服务器发送数据。',
    ),
    LegalSection(
      '2. 保存在设备上的数据',
      '首次启动时，APK 内置的 Debian 镜像会校验并解压到应用私有目录。终端会话、'
          '你的文件、安装的软件包与日志都保存在该目录内。卸载应用或清除应用数据会'
          '删除全部内容，且无法恢复；如需保留，请先备份 home 目录。',
    ),
    LegalSection(
      '3. 网络访问',
      '应用仅声明 INTERNET 权限，用于你主动发起的操作，例如在终端运行 apt update、'
          'apt install、curl 或下载文件。这些请求由你安装的软件直接发往对应服务器'
          '（如 Debian 镜像、Termux 仓库），作者不参与、也无法查看其内容。',
    ),
    LegalSection(
      '4. 权限清单',
      '应用只申请 INTERNET 权限，不申请存储、位置、通讯录、相机、麦克风与电话'
          '权限。文件读写范围限于应用私有目录。',
    ),
    LegalSection(
      '5. 剪贴板',
      '只有在你长按选择终端文本并点击“复制”时，选中的内容才会写入系统剪贴板；'
          '应用不会读取剪贴板中的其他内容。',
    ),
    LegalSection(
      '6. 第三方服务',
      '你在终端中使用的软件可能自行联网，并遵循其自身的隐私政策与许可条款。请在'
          '安装前自行评估。',
    ),
    LegalSection(
      '7. 儿童隐私',
      '本软件不面向儿童收集任何个人信息，也不会有意处理未成年人的个人数据。',
    ),
    LegalSection(
      '8. 数据删除',
      '卸载 AnKoo 即删除全部本地数据。应用内没有云端备份，也不会保留你的数据副本。',
    ),
    LegalSection(
      '9. 变更与联系',
      '本政策随版本更新，重要变更会在应用内说明。隐私相关问题请联系 '
          'ux459@foxmail.com。',
    ),
  ],
);

const _licenseEnglish = LegalDocument(
  title: 'AnKoo Licence Agreement',
  summary:
      'AGPL-3.0 application, MIT engine and UI, third-party components under '
      'their own licences.',
  updated: legalUpdatedDate,
  sections: [
    LegalSection(
      '1. Scope',
      'This agreement covers the AnKoo Linux Android application, its bundled '
          'Debian root filesystem, the Termux PRoot runtime, and the project '
          'documentation. Installing, copying, or distributing AnKoo means you '
          'have read and accepted this agreement. If you do not agree, stop '
          'using AnKoo and delete it.',
    ),
    LegalSection(
      '2. Open-source licences',
      'The AnKoo application is released under the GNU Affero General Public '
          'License version 3 (AGPL-3.0). The modules/engine and modules/ui '
          'packages are released under the MIT licence. Debian packages, PRoot, '
          'libtalloc, libandroid-shmem, Flutter, and Dart dependencies keep their '
          'own licences. The complete texts are shipped in LICENSE, LICENSES.md, '
          'and LICENSES/ and are also available in the repository.',
    ),
    LegalSection(
      '3. Your rights',
      'Subject to AGPL-3.0 you may run, study, modify, and redistribute AnKoo. '
          'When you distribute a modified version you must provide the '
          'corresponding source code and keep the original copyright and licence '
          'notices.',
    ),
    LegalSection(
      '4. Restrictions',
      'You may not remove or hide licence and copyright notices, use AnKoo for '
          'unlawful purposes, or imply that the original authors endorse your '
          'modified build.',
    ),
    LegalSection(
      '5. No warranty',
      'AnKoo is provided "as is", without warranty of any kind, express or '
          'implied, including merchantability, fitness for a particular purpose, '
          'title, and non-infringement.',
    ),
    LegalSection(
      '6. Limitation of liability',
      'To the maximum extent permitted by law, the authors and contributors are '
          'not liable for any direct, indirect, incidental, special, or '
          'consequential damages, including data loss, device damage, or lost '
          'profits.',
    ),
    LegalSection(
      '7. Third parties and trademarks',
      'Debian is a registered trademark of Software in the Public Interest, '
          'Inc. Android, Flutter, and Termux belong to their respective owners. '
          'AnKoo is not affiliated with or endorsed by those projects.',
    ),
    LegalSection(
      '8. Changes and termination',
      'This agreement may change with new releases; updated text is published '
          'inside the app. Your rights under this agreement terminate if you '
          'breach it, while obligations for copies you already distributed under '
          'AGPL-3.0 remain.',
    ),
    LegalSection(
      '9. Contact',
      'For licensing questions, email ux459@foxmail.com or open an issue at '
          'https://github.com/ux459/AnKoo.',
    ),
  ],
);

const _privacyEnglish = LegalDocument(
  title: 'AnKoo Privacy Policy',
  summary: 'Local-first: no accounts, no telemetry, no uploads in the background.',
  updated: legalUpdatedDate,
  sections: [
    LegalSection(
      '1. Overview',
      'AnKoo is designed to run locally. It requires no account, bundles no '
          'analytics, advertising, or crash-reporting SDK, and by default sends '
          'no data to the authors or to third-party servers.',
    ),
    LegalSection(
      '2. Data stored on your device',
      'On first launch the embedded Debian image is verified and extracted into '
          'the app private directory. Terminal sessions, your files, installed '
          'packages, and logs stay inside that directory. Uninstalling AnKoo or '
          'clearing app data deletes everything and cannot be undone, so back up '
          'the home directory first if you need it.',
    ),
    LegalSection(
      '3. Network access',
      'AnKoo declares the INTERNET permission only, for actions you start '
          'yourself, such as running apt update, apt install, or curl in the '
          'terminal. Those requests go from the software you installed directly '
          'to the servers you choose (Debian mirrors, Termux repositories), and '
          'the authors neither take part in nor can inspect them.',
    ),
    LegalSection(
      '4. Permissions',
      'AnKoo requests INTERNET and nothing else: no storage, location, contacts, '
          'camera, microphone, or phone permissions. File access is limited to '
          'the app private directory.',
    ),
    LegalSection(
      '5. Clipboard',
      'Terminal text is written to the system clipboard only when you select it '
          'and tap Copy. AnKoo never reads other clipboard contents.',
    ),
    LegalSection(
      '6. Third-party services',
      'Software you run inside the terminal may access the network under its own '
          'privacy policy and licence terms. Review them before installing.',
    ),
    LegalSection(
      '7. Children',
      'AnKoo does not collect personal information from children and does not '
          'knowingly process data belonging to minors.',
    ),
    LegalSection(
      '8. Data deletion',
      'Uninstalling AnKoo removes all local data. There is no cloud backup and no '
          'copy of your data is retained.',
    ),
    LegalSection(
      '9. Changes and contact',
      'This policy is updated with new releases and material changes are '
          'described in the app. For privacy questions, email ux459@foxmail.com.',
    ),
  ],
);
