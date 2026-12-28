import 'dart:async';

import 'package:ankoo_engine/ankoo_engine.dart';
import 'package:flutter/services.dart';

class PlatformRuntimeProvider implements RuntimeProvider {
  static const _channel = MethodChannel('com.ux459.ankoo/runtime');
  static const _progressChannel = EventChannel('com.ux459.ankoo/runtime_progress');

  @override
  Future<RuntimePaths> prepare({
    void Function(RuntimeProgress progress)? onProgress,
  }) async {
    StreamSubscription<Object?>? progress;
    if (onProgress != null) {
      progress = _progressChannel.receiveBroadcastStream().listen(
        (event) {
          if (event is Map) {
            onProgress(RuntimeProgress.fromMap(Map<String, Object?>.from(event)));
          }
        },
        onError: (Object _) {},
      );
    }

    try {
      final result =
          await _channel.invokeMapMethod<String, Object?>('prepareRuntime');
      if (result == null) {
        throw const FormatException('Android returned no runtime information.');
      }
      return RuntimePaths.fromMap(result);
    } finally {
      await progress?.cancel();
    }
  }
}
