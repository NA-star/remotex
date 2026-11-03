import 'dart:convert';
import 'package:http/http.dart' as http;
import 'package:web_socket_channel/web_socket_channel.dart';
import 'package:web_socket_channel/status.dart' as status;

class ApiClient {
  // Note: Use 127.0.0.1 to avoid Windows IPv6 localhost issues
  static const String baseUrl = 'http://127.0.0.1:8080/api/v1';
  String? _token;

  void setToken(String? token) {
    _token = token;
  }

  Map<String, String> get _headers => {
        'Content-Type': 'application/json',
        if (_token != null) 'Authorization': 'Bearer $_token',
      };

  Future<Map<String, dynamic>> login(String email, String password) async {
    final res = await http.post(
      Uri.parse('$baseUrl/auth/login'),
      headers: _headers,
      body: jsonEncode({'email': email, 'password': password}),
    );

    final data = jsonDecode(res.body);
    if (res.statusCode == 200 && data['success'] == true) {
      _token = data['data']['token']['access_token'];
      return data['data'];
    }
    throw Exception(data['message'] ?? 'Login failed');
  }

  Future<List<dynamic>> getOrganizations() async {
    final res = await http.get(Uri.parse('$baseUrl/organizations'), headers: _headers);
    final data = jsonDecode(res.body);
    if (res.statusCode == 200) {
      return data['data'] ?? [];
    }
    throw Exception('Failed to load organizations');
  }

  Future<List<dynamic>> getDevices(String orgId) async {
    final res = await http.get(Uri.parse('$baseUrl/devices/?organization_id=$orgId'), headers: _headers);
    final data = jsonDecode(res.body);
    if (res.statusCode == 200) {
      return data['data'] ?? [];
    }
    throw Exception('Failed to load devices');
  }

    // Connects to the Go Signaling server
  WebSocketChannel connectSignaling(String deviceId) {
    // Note: We pass the JWT token and device ID as query parameters
    final uri = Uri.parse('ws://127.0.0.1:8080/api/v1/signal?token=$_token&device_id=OP-Operator&role=operator');
    return WebSocketChannel.connect(uri);
  }
}