import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:flutter/services.dart';

class PlatformRuntimeProvider implements RuntimeProvider {
  static const _channel = MethodChannel('com.ux459.ankoo/runtime');

  @override
  Future<RuntimePaths> prepare() async {
    final result =
        await _channel.invokeMapMethod<String, Object?>('prepareRuntime');
    if (result == null) {
      throw const FormatException('Android returned no runtime information.');
    }
    return RuntimePaths.fromMap(result);
  }
}
