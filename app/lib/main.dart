import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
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
        // Assuming the first org for now (M1 architecture)
        final devs = await api.getDevices(orgs[0]['ID']);
        setState(() { _devices = devs; _loading = false; });
      } else {
        setState(() => _loading = false);
      }
    } catch (e) {
      setState(() => _loading = false);
    }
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
                                    onPressed: isOnline ? () {
                                      ScaffoldMessenger.of(context).showSnackBar(
                                        const SnackBar(content: Text("Connecting to Remote Engine... (M7)")),
                                      );
                                    } : null,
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