import 'package:ankoo_ui/ankoo_ui.dart';
import 'package:flutter/widgets.dart';

import 'runtime/runtime_bridge.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(AnKooApp(runtimeProvider: PlatformRuntimeProvider()));
}
