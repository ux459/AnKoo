import 'package:material_ui/material_ui.dart';

import 'legal_documents.dart';
import 'strings.dart';

class LegalScreen extends StatelessWidget {
  const LegalScreen({super.key});

  static Route<void> route() => MaterialPageRoute<void>(
        builder: (context) => const LegalScreen(),
      );

  @override
  Widget build(BuildContext context) {
    final strings = AnKooStrings.of(context);
    final theme = Theme.of(context);
    final documents = legalDocuments(chinese: strings.isChinese);
    const icons = [Icons.gavel, Icons.privacy_tip_outlined];

    return Scaffold(
      appBar: AppBar(title: Text(strings.legalTitle)),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 32),
          children: [
            Text(strings.legalIntro, style: theme.textTheme.bodyMedium),
            const SizedBox(height: 20),
            for (var index = 0; index < documents.length; index++)
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Card(
                  clipBehavior: Clip.antiAlias,
                  child: ListTile(
                    leading: Icon(icons[index]),
                    title: Text(documents[index].title),
                    subtitle: Text(documents[index].summary),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () => Navigator.of(context).push(
                      LegalDocumentScreen.route(documents[index]),
                    ),
                  ),
                ),
              ),
            const SizedBox(height: 8),
            Text(
              '${documents.first.updated} · ux459@foxmail.com',
              style: theme.textTheme.bodySmall,
            ),
          ],
        ),
      ),
    );
  }
}

class LegalDocumentScreen extends StatelessWidget {
  const LegalDocumentScreen({super.key, required this.document});

  final LegalDocument document;

  static Route<void> route(LegalDocument document) => MaterialPageRoute<void>(
        builder: (context) => LegalDocumentScreen(document: document),
      );

  @override
  Widget build(BuildContext context) {
    final strings = AnKooStrings.of(context);
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(document.title)),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 32),
          children: [
            Text(
              '${strings.legalUpdatedLabel}: ${document.updated}',
              style: theme.textTheme.bodySmall,
            ),
            const SizedBox(height: 18),
            for (final section in document.sections) ...[
              Text(section.heading, style: theme.textTheme.titleMedium),
              const SizedBox(height: 6),
              SelectableText(section.body, style: theme.textTheme.bodyMedium),
              const SizedBox(height: 20),
            ],
          ],
        ),
      ),
    );
  }
}
