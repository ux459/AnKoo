import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

/// Keeps the Android process alive while a Linux session is open.
class SessionService {
  static const _channel = MethodChannel('com.ux459.ankoo/session');

  Future<void> start() async {
    try {
      await _channel.invokeMethod<void>('start');
    } on PlatformException catch (error) {
      debugPrint('Session service unavailable: $error');
    } on MissingPluginException catch (error) {
      debugPrint('Session service unavailable: $error');
    }
  }

  Future<void> stop() async {
    try {
      await _channel.invokeMethod<void>('stop');
    } on PlatformException catch (error) {
      debugPrint('Session service unavailable: $error');
    } on MissingPluginException catch (error) {
      debugPrint('Session service unavailable: $error');
    }
  }
}
