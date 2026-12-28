import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:ankoo_ui/ankoo_ui.dart';
import 'package:flutter_test/flutter_test.dart';

class FailingRuntimeProvider implements RuntimeProvider {
  @override
  Future<RuntimePaths> prepare({
    void Function(RuntimeProgress progress)? onProgress,
  }) async {
    throw Exception('Runtime asset is unavailable.');
  }
}

void main() {
  testWidgets('shows a recoverable error when the runtime is unavailable',
      (tester) async {
    await tester.pumpWidget(
      AnKooApp(runtimeProvider: FailingRuntimeProvider()),
    );
    await tester.pumpAndSettle();

    expect(find.text('Could not prepare the Debian environment.'), findsOneWidget);
    expect(find.textContaining('Runtime asset is unavailable.'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);

    await tester.longPress(
      find.textContaining(
        'Runtime asset is unavailable.',
        findRichText: true,
      ),
    );
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('opens the licence agreement and privacy policy', (tester) async {
    await tester.pumpWidget(
      AnKooApp(runtimeProvider: FailingRuntimeProvider()),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.text('Legal & agreements'));
    await tester.pumpAndSettle();
    expect(find.text('AnKoo Licence Agreement'), findsOneWidget);
    expect(find.text('AnKoo Privacy Policy'), findsOneWidget);

    await tester.tap(find.text('AnKoo Licence Agreement'));
    await tester.pumpAndSettle();
    expect(find.textContaining('AGPL-3.0'), findsWidgets);
  });
}
