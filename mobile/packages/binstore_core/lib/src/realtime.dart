import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import 'config.dart';
import 'session.dart';

/// A realtime message: `notification` (persisted alert), `driver.location`, etc.
class RealtimeMessage {
  RealtimeMessage(this.type, this.data);

  final String type;
  final Map<String, dynamic> data;

  /// For notifications, the notification type (e.g. `order.status`, `delivery.offer`).
  String get kind => type == 'notification' ? '${data['type']}' : type;
  String get title => '${data['title'] ?? ''}';
  String get body => '${data['body'] ?? ''}';
  bool get alert => data['alert'] == true;
  Map<String, dynamic> get payload => type == 'notification' ? Map<String, dynamic>.from(data['data'] as Map? ?? {}) : data;
}

/// Keeps a WebSocket open while signed in and reconnects with backoff.
class RealtimeClient {
  RealtimeClient(this._session) {
    _session.addListener(_sync);
    _sync();
  }

  final SessionStore _session;
  final _controller = StreamController<RealtimeMessage>.broadcast();
  WebSocketChannel? _channel;
  StreamSubscription<dynamic>? _sub;
  Timer? _retry;
  int _attempt = 0;
  String? _token;

  Stream<RealtimeMessage> get stream => _controller.stream;

  void _sync() {
    final token = _session.current?.accessToken;
    if (token == _token) return;
    _token = token;
    _close();
    if (token != null) _connect();
  }

  void _connect() {
    final token = _token;
    if (token == null) return;
    try {
      _channel = WebSocketChannel.connect(Uri.parse('${AppConfig.wsUrl}?token=${Uri.encodeQueryComponent(token)}'));
      _sub = _channel!.stream.listen(
        (raw) {
          _attempt = 0;
          try {
            final j = jsonDecode(raw as String) as Map<String, dynamic>;
            _controller.add(RealtimeMessage('${j['type']}', Map<String, dynamic>.from(j['data'] as Map? ?? {})));
          } catch (_) {}
        },
        onDone: _scheduleReconnect,
        onError: (_) => _scheduleReconnect(),
        cancelOnError: true,
      );
    } catch (_) {
      _scheduleReconnect();
    }
  }

  void _scheduleReconnect() {
    _sub?.cancel();
    _sub = null;
    if (_token == null) return;
    _attempt++;
    _retry?.cancel();
    _retry = Timer(Duration(seconds: min(30, pow(2, _attempt).toInt())), _connect);
  }

  void _close() {
    _retry?.cancel();
    _sub?.cancel();
    _channel?.sink.close();
    _channel = null;
  }

  void dispose() {
    _session.removeListener(_sync);
    _close();
    _controller.close();
  }
}

final realtimeProvider = Provider<RealtimeClient>((ref) {
  final c = RealtimeClient(ref.watch(sessionStoreProvider));
  ref.onDispose(c.dispose);
  return c;
});

final realtimeStreamProvider = StreamProvider<RealtimeMessage>((ref) => ref.watch(realtimeProvider).stream);
