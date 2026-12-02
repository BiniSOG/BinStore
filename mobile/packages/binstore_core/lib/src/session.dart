import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import 'models.dart';

/// Tokens and user of the signed-in account.
class Session {
  const Session({required this.accessToken, required this.refreshToken, required this.user});

  final String accessToken;
  final String refreshToken;
  final AppUser user;

  factory Session.fromJson(Map<String, dynamic> j) => Session(
        accessToken: j['access_token'] as String,
        refreshToken: j['refresh_token'] as String,
        user: AppUser.fromJson(j['user'] as Map<String, dynamic>),
      );

  Map<String, dynamic> toJson() => {'access_token': accessToken, 'refresh_token': refreshToken, 'user': user.toJson()};
}

/// Persists the session in the platform keychain / keystore and notifies
/// listeners (the router) when it changes.
class SessionStore extends ChangeNotifier {
  SessionStore(this.role);

  final String role;
  static const _storage = FlutterSecureStorage();
  String get _key => 'binstore.session.$role';

  Session? _current;
  Session? get current => _current;
  bool get isSignedIn => _current != null;

  bool _loaded = false;
  bool get loaded => _loaded;

  Future<void> load() async {
    try {
      final raw = await _storage.read(key: _key);
      if (raw != null) _current = Session.fromJson(jsonDecode(raw) as Map<String, dynamic>);
    } catch (_) {
      _current = null;
    }
    _loaded = true;
    notifyListeners();
  }

  Future<void> save(Session s) async {
    _current = s;
    await _storage.write(key: _key, value: jsonEncode(s.toJson()));
    notifyListeners();
  }

  Future<void> updateUser(AppUser u) async {
    if (_current == null) return;
    await save(Session(accessToken: _current!.accessToken, refreshToken: _current!.refreshToken, user: u));
  }

  Future<void> clear() async {
    _current = null;
    await _storage.delete(key: _key);
    notifyListeners();
  }

  Completer<bool>? _refreshing;

  /// Exchanges the refresh token for a new session (single-flight).
  Future<bool> refresh(Dio dio) async {
    if (_refreshing != null) return _refreshing!.future;
    final c = _refreshing = Completer<bool>();
    try {
      final r = await Dio(BaseOptions(baseUrl: dio.options.baseUrl)).post('/auth/refresh', data: {'refresh_token': _current?.refreshToken});
      await save(Session.fromJson(r.data as Map<String, dynamic>));
      c.complete(true);
    } catch (_) {
      await clear();
      c.complete(false);
    } finally {
      _refreshing = null;
    }
    return c.future;
  }
}

/// Overridden in each app's ProviderScope with the app's role.
final sessionStoreProvider = Provider<SessionStore>((ref) => throw UnimplementedError('override sessionStoreProvider'));

/// Rebuilds dependents whenever the session changes.
final sessionProvider = Provider<Session?>((ref) {
  final store = ref.watch(sessionStoreProvider);
  void listener() => ref.invalidateSelf();
  store.addListener(listener);
  ref.onDispose(() => store.removeListener(listener));
  return store.current;
});
