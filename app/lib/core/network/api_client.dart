import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Base URL of the Go backend. Override with --dart-define=API_BASE_URL=...
const apiBaseUrl = String.fromEnvironment(
  'API_BASE_URL',
  defaultValue: 'http://localhost:8080',
);

/// Demo user id sent as X-User-ID until Firebase Auth is wired.
const demoUserId = String.fromEnvironment(
  'DEMO_USER_ID',
  defaultValue: 'demo-user',
);

class ApiException implements Exception {
  ApiException(this.message, {this.code, this.statusCode});
  final String message;
  final String? code;
  final int? statusCode;

  @override
  String toString() => message;
}

class ApiClient {
  ApiClient({Dio? dio})
    : _dio =
          dio ??
          Dio(
            BaseOptions(
              baseUrl: apiBaseUrl,
              connectTimeout: const Duration(seconds: 10),
              receiveTimeout: const Duration(seconds: 120),
              headers: {'X-User-ID': demoUserId},
            ),
          );

  final Dio _dio;

  Future<Map<String, dynamic>> get(String path) async {
    return _guard(() => _dio.get<Map<String, dynamic>>(path));
  }

  Future<Map<String, dynamic>> post(String path, {Object? data}) async {
    return _guard(() => _dio.post<Map<String, dynamic>>(path, data: data));
  }

  Future<Map<String, dynamic>> patch(String path, {Object? data}) async {
    return _guard(() => _dio.patch<Map<String, dynamic>>(path, data: data));
  }

  Future<Map<String, dynamic>> _guard(
    Future<Response<Map<String, dynamic>>> Function() request,
  ) async {
    try {
      final response = await request();
      return response.data ?? const {};
    } on DioException catch (e) {
      final data = e.response?.data;
      String? code;
      String? message;
      if (data is Map<String, dynamic>) {
        final error = data['error'];
        if (error is Map<String, dynamic>) {
          code = error['code'] as String?;
          message = error['message'] as String?;
        }
      }
      throw ApiException(
        message ?? _defaultMessage(e),
        code: code,
        statusCode: e.response?.statusCode,
      );
    }
  }

  String _defaultMessage(DioException e) {
    switch (e.type) {
      case DioExceptionType.connectionTimeout:
      case DioExceptionType.receiveTimeout:
      case DioExceptionType.sendTimeout:
        return 'การเชื่อมต่อหมดเวลา กรุณาลองอีกครั้ง';
      case DioExceptionType.connectionError:
        return 'เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาตรวจสอบว่า backend ทำงานอยู่';
      default:
        return 'เกิดข้อผิดพลาด กรุณาลองอีกครั้ง';
    }
  }
}

final apiClientProvider = Provider<ApiClient>((ref) => ApiClient());
