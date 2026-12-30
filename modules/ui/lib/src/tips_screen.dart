import 'package:material_ui/material_ui.dart';

import 'legal_screen.dart';
import 'onboarding_copy.dart';
import 'strings.dart';

class TipsScreen extends StatelessWidget {
  const TipsScreen({super.key});

  static Route<void> route() => MaterialPageRoute<void>(
        builder: (context) => const TipsScreen(),
      );

  @override
  Widget build(BuildContext context) {
    final copy = OnboardingCopy(chinese: AnKooStrings.of(context).isChinese);
    return Scaffold(
      appBar: AppBar(title: Text(copy.tipsTitle)),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 32),
          children: [
            Text(copy.tipsBody, style: Theme.of(context).textTheme.bodyMedium),
            const SizedBox(height: 16),
            TipsList(tips: copy.buildTips()),
            const SizedBox(height: 8),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed: () =>
                    Navigator.of(context).push(LegalScreen.route()),
                icon: const Icon(Icons.gavel, size: 18),
                label: Text(copy.legalLabel),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class TipsList extends StatelessWidget {
  const TipsList({super.key, required this.tips});

  final List<TipItem> tips;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        for (final tip in tips)
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Card(
              child: ListTile(
                leading: Icon(tip.icon),
                title: Text(tip.title),
                subtitle: Text(tip.body),
                isThreeLine: true,
              ),
            ),
          ),
      ],
    );
  }
}
