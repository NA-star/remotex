import 'dart:convert';
import 'dart:typed_data';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:web_socket_channel/web_socket_channel.dart';
import 'api_client.dart';

void main() {
  runApp(const ProviderScope(child: RemoteXApp()));
}

// --- Theme ---
const primaryColor = Color(0xFF2457D6);
const darkBg = Color(0xFF14233B);
const surfaceColor = Color(0xFF1E2D47);
const textColor = Colors.white;

class RemoteXApp extends StatelessWidget {
  const RemoteXApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'RemoteX',
      debugShowCheckedModeBanner: false,
      theme: ThemeData.dark().copyWith(
        scaffoldBackgroundColor: darkBg,
        primaryColor: primaryColor,
        inputDecorationTheme: InputDecorationTheme(
          filled: true,
          fillColor: surfaceColor,
          border: OutlineInputBorder(borderRadius: BorderRadius.circular(8), borderSide: BorderSide.none),
        ),
        elevatedButtonTheme: ElevatedButtonThemeData(
          style: ElevatedButton.styleFrom(
            backgroundColor: primaryColor,
            foregroundColor: textColor,
            padding: const EdgeInsets.symmetric(vertical: 16, horizontal: 24),
            shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
          ),
        ),
      ),
      home: const AuthGate(),
    );
  }
}

// --- Providers ---
final apiProvider = Provider((ref) => ApiClient());
final authStateProvider = StateNotifierProvider<AuthNotifier, bool>((ref) {
  return AuthNotifier(ref.watch(apiProvider));
});

class AuthNotifier extends StateNotifier<bool> {
  final ApiClient _api;
  AuthNotifier(this._api) : super(false);

  Future<void> login(String email, String password) async {
    await _api.login(email, password);
    state = true;
  }
  
  void logout() {
    _api.setToken(null);
    state = false;
  }
}

// --- Screens ---
class AuthGate extends ConsumerWidget {
  const AuthGate({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isLoggedIn = ref.watch(authStateProvider);
    return isLoggedIn ? const DashboardScreen() : const LoginScreen();
  }
}

class LoginScreen extends ConsumerStatefulWidget {
  const LoginScreen({super.key});
  @override
  ConsumerState<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends ConsumerState<LoginScreen> {
  final _email = TextEditingController(text: "test@example.com");
  final _password = TextEditingController(text: "CorrectHorse9!");
  bool _loading = false;
  String? _error;

  void _submit() async {
    setState(() { _loading = true; _error = null; });
    try {
      await ref.read(authStateProvider.notifier).login(_email.text, _password.text);
    } catch (e) {
      setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: Container(
          width: 400,
          padding: const EdgeInsets.all(32),
          decoration: BoxDecoration(
            color: surfaceColor,
            borderRadius: BorderRadius.circular(16),
            boxShadow: [BoxShadow(color: Colors.black26, blurRadius: 20)],
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.desktop_windows, size: 64, color: primaryColor),
              const SizedBox(height: 16),
              const Text("RemoteX", style: TextStyle(fontSize: 32, fontWeight: FontWeight.bold)),
              const SizedBox(height: 8),
              const Text("Enterprise Remote Access", style: TextStyle(color: Colors.grey)),
              const SizedBox(height: 32),
              TextField(controller: _email, decoration: const InputDecoration(labelText: "Email")),
              const SizedBox(height: 16),
              TextField(controller: _password, obscureText: true, decoration: const InputDecoration(labelText: "Password")),
              if (_error != null) ...[
                const SizedBox(height: 16),
                Text(_error!, style: const TextStyle(color: Colors.red)),
              ],
              const SizedBox(height: 24),
              SizedBox(
                width: double.infinity,
                child: ElevatedButton(
                  onPressed: _loading ? null : _submit,
                  child: _loading ? const CircularProgressIndicator(color: Colors.white) : const Text("Sign In"),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class DashboardScreen extends ConsumerStatefulWidget {
  const DashboardScreen({super.key});
  @override
  ConsumerState<DashboardScreen> createState() => _DashboardScreenState();
}

class _DashboardScreenState extends ConsumerState<DashboardScreen> {
  List<dynamic> _devices = [];
  bool _loading = true;
  Uint8List? _remoteScreenBytes;

  @override
  void initState() {
    super.initState();
    _loadDevices();
  }

  void _loadDevices() async {
    try {
      final api = ref.read(apiProvider);
      final orgs = await api.getOrganizations();
      if (orgs.isNotEmpty) {
        final devs = await api.getDevices(orgs[0]['ID']);
        setState(() { _devices = devs; _loading = false; });
      } else {
        setState(() => _loading = false);
      }
    } catch (e) {
      setState(() => _loading = false);
    }
  }

  void _connectToDevice(String deviceCode) {
    final sessionId = "session-${DateTime.now().millisecondsSinceEpoch}";
    
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text("Connecting to $deviceCode..."), backgroundColor: Colors.blue),
    );

    // 1. Connect to Go Signaling
    final signalChannel = ref.read(apiProvider).connectSignaling(deviceCode);
    
    signalChannel.stream.listen((message) {
      print("SIGNALING MSG: $message");
      final data = jsonDecode(message);
      if (data['type'] == 'session.approve') {
        print("APPROVED! Connecting to relay...");
        _connectToRelay(sessionId);
      }
    });

    // Send Request
    final requestPayload = {
      "version": 1,
      "messageId": "msg-${DateTime.now().millisecondsSinceEpoch}",
      "type": "session.request",
      "timestamp": DateTime.now().toUtc().toIso8601String(),
      "payload": {
        "session_id": sessionId,
        "target_device_id": deviceCode,
        "operator_id": "user-123",
        "operator_name": "Test Operator"
      }
    };
    signalChannel.sink.add(jsonEncode(requestPayload));
  }

  void _connectToRelay(String sessionId) {
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text("Approved! Connecting Video Feed..."), backgroundColor: Colors.green),
    );

    final relayUri = Uri.parse('ws://127.0.0.1:8081/relay?session_id=$sessionId&role=operator');
    final relayChannel = WebSocketChannel.connect(relayUri);

    relayChannel.stream.listen((data) {
      if (data is List<int>) {
        if (_remoteScreenBytes == null) {
          print("FIRST IMAGE RECEIVED! Size: ${data.length} bytes");
        }
        setState(() {
          _remoteScreenBytes = Uint8List.fromList(data);
        });
      }
    }, onError: (e) {
      print("Relay Error: $e");
    });
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        backgroundColor: surfaceColor,
        title: const Text("RemoteX Dashboard"),
        actions: [
          IconButton(
            icon: const Icon(Icons.logout),
            onPressed: () => ref.read(authStateProvider.notifier).logout(),
          )
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : Padding(
              padding: const EdgeInsets.all(24.0),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  // --- REMOTE SCREEN VIEWER ---
                  if (_remoteScreenBytes != null) ...[
                    Container(
                      height: 400,
                      width: double.infinity,
                      margin: const EdgeInsets.only(bottom: 24),
                      decoration: BoxDecoration(
                        color: Colors.black,
                        border: Border.all(color: primaryColor, width: 2),
                      ),
                      child: InteractiveViewer(
                        child: Image.memory(
                          _remoteScreenBytes!,
                          gaplessPlayback: true,
                          fit: BoxFit.contain,
                        ),
                      ),
                    ),
                    const Text("● LIVE REMOTE SCREEN", style: TextStyle(color: Colors.green, fontWeight: FontWeight.bold, fontSize: 16)),
                    const SizedBox(height: 32),
                  ],

                  // --- DEVICE LIST ---
                  const Text("My Devices", style: TextStyle(fontSize: 24, fontWeight: FontWeight.bold)),
                  const SizedBox(height: 16),
                  Expanded(
                    child: _devices.isEmpty
                        ? const Center(child: Text("No devices found. Enroll one via the API."))
                        : ListView.builder(
                            itemCount: _devices.length,
                            itemBuilder: (context, index) {
                              final dev = _devices[index];
                              final isOnline = dev['status'] == 'online';
                              return Card(
                                color: surfaceColor,
                                margin: const EdgeInsets.only(bottom: 12),
                                child: ListTile(
                                  leading: Icon(
                                    Icons.computer,
                                    color: isOnline ? Colors.green : Colors.grey,
                                    size: 32,
                                  ),
                                  title: Text(dev['device_name'], style: const TextStyle(fontWeight: FontWeight.bold)),
                                  subtitle: Text("${dev['device_code']} • ${dev['platform']}"),
                                  trailing: ElevatedButton(
                                    onPressed: isOnline ? () => _connectToDevice(dev['device_code']) : null,
                                    child: Text(isOnline ? "Connect" : "Offline"),
                                  ),
                                ),
                              );
                            },
                          ),
                  ),
                ],
              ),
            ),
    );
  }
}