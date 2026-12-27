import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:flutter_localizations/flutter_localizations.dart'
    as flutter_localizations;
import 'package:material_ui/material_ui.dart';

import 'startup_screen.dart';

class AnKooApp extends StatelessWidget {
  const AnKooApp({super.key, required this.runtimeProvider});

  final RuntimeProvider runtimeProvider;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'AnKoo Linux',
      debugShowCheckedModeBanner: false,
      localizationsDelegates:
          flutter_localizations.GlobalMaterialLocalizations.delegates,
      supportedLocales: const [Locale('en'), Locale('zh')],
      theme: ThemeData(
        colorScheme: ColorScheme.fromSeed(
          seedColor: const Color(0xFF62D6A8),
          brightness: Brightness.dark,
        ),
        scaffoldBackgroundColor: const Color(0xFF101411),
        useMaterial3: true,
      ),
      home: StartupScreen(runtimeProvider: runtimeProvider),
    );
  }
}
