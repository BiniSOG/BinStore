import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';

import 'config.dart';
import 'session.dart';

/// Error returned by the BinStore API (`{"error": {code, message, details}}`).
class ApiException implements Exception {
  ApiException(this.status, this.code, this.message, [this.details = const {}]);

  final int status;
  final String code;
  final String message;
  final Map<String, dynamic> details;

  /// Human readable text, including per-field validation messages.
  String get display => details.isEmpty ? message : details.values.join('\n');

  @override
  String toString() => display;
}

/// Thin wrapper around Dio that attaches the access token, refreshes it on
/// 401 and converts error bodies into [ApiException].
class ApiClient {
  ApiClient(this._session) {
    _dio = Dio(BaseOptions(
      baseUrl: AppConfig.apiBase,
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 20),
      contentType: 'application/json',
    ));
    _dio.interceptors.add(InterceptorsWrapper(
      onRequest: (options, handler) {
        final token = _session.current?.accessToken;
        if (token != null) options.headers['Authorization'] = 'Bearer $token';
        handler.next(options);
      },
      onError: (e, handler) async {
        final req = e.requestOptions;
        if (e.response?.statusCode == 401 && req.extra['retried'] != true && _session.current != null) {
          if (await _session.refresh(_dio)) {
            req.extra['retried'] = true;
            req.headers['Authorization'] = 'Bearer ${_session.current!.accessToken}';
            try {
              return handler.resolve(await _dio.fetch(req));
            } on DioException catch (e2) {
              return handler.next(e2);
            }
          }
        }
        handler.next(e);
      },
    ));
  }

  final SessionStore _session;
  late final Dio _dio;

  Future<T> _wrap<T>(Future<Response<dynamic>> Function() call) async {
    try {
      final r = await call();
      return r.data as T;
    } on DioException catch (e) {
      final data = e.response?.data;
      if (data is Map && data['error'] is Map) {
        final err = data['error'] as Map;
        final ex = ApiException(
          e.response?.statusCode ?? 0,
          '${err['code'] ?? 'error'}',
          '${err['message'] ?? 'Request failed'}',
          Map<String, dynamic>.from(err['details'] as Map? ?? {}),
        );
        if (ex.code == 'account_blocked') _session.clear();
        throw ex;
      }
      if (e.type == DioExceptionType.connectionError || e.type == DioExceptionType.connectionTimeout) {
        throw ApiException(0, 'offline', 'Cannot reach BinStore. Check your connection.');
      }
      throw ApiException(e.response?.statusCode ?? 0, 'error', 'Something went wrong. Please try again.');
    }
  }

  Future<T> get<T>(String path, {Map<String, dynamic>? query}) => _wrap<T>(() => _dio.get(path, queryParameters: query));
  Future<T> post<T>(String path, [Object? body]) => _wrap<T>(() => _dio.post(path, data: body ?? {}));
  Future<T> put<T>(String path, [Object? body]) => _wrap<T>(() => _dio.put(path, data: body));
  Future<T> patch<T>(String path, [Object? body]) => _wrap<T>(() => _dio.patch(path, data: body));
  Future<T> delete<T>(String path) => _wrap<T>(() => _dio.delete(path));

  /// Uploads an image or PDF to the media service and returns its URL.
  Future<String> upload(XFile file, String kind) async {
    final form = FormData.fromMap({
      'kind': kind,
      'file': await MultipartFile.fromFile(file.path, filename: file.name),
    });
    final res = await _wrap<Map<String, dynamic>>(() => _dio.post('/media/upload', data: form));
    return res['url'] as String;
  }

  /// Posts a multipart file (e.g. product CSV).
  Future<T> postFile<T>(String path, String filePath, String filename) async {
    final form = FormData.fromMap({'file': await MultipartFile.fromFile(filePath, filename: filename)});
    return _wrap<T>(() => _dio.post(path, data: form));
  }
}

final apiProvider = Provider<ApiClient>((ref) => ApiClient(ref.watch(sessionStoreProvider)));
