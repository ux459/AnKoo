import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:ankoo_ui/ankoo_ui.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_test/flutter_test.dart';

class FailingRuntimeProvider implements RuntimeProvider {
  @override
  Future<RuntimePaths> prepare() async {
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

    await tester.longPress(find.byType(SelectableText));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });
}
