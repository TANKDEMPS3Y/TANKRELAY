import 'package:material_ui/material_ui.dart';

import '../core/core_controller.dart';
import 'browser_signin.dart';

/// Sends one locally signed-in Firefox account to a temporary TANK Relay
/// portal. Mozilla credentials stay in Mozilla's own sign-in page.
class AccountBridgePage extends StatefulWidget {
  const AccountBridgePage({super.key, required this.core});

  final CoreController core;

  @override
  State<AccountBridgePage> createState() => _AccountBridgePageState();
}

class _AccountBridgePageState extends State<AccountBridgePage> {
  final _server = TextEditingController();
  final _sessionPassword = TextEditingController();
  final _email = TextEditingController();
  bool _busy = false;
  String? _error;
  String? _success;

  @override
  void dispose() {
    _server.dispose();
    _sessionPassword.dispose();
    _email.dispose();
    super.dispose();
  }

  Future<void> _start() async {
    final address = _server.text.trim();
    final password = _sessionPassword.text.trim();
    if (address.isEmpty || password.isEmpty) {
      setState(() => _error = 'Enter the server address and session password.');
      return;
    }
    if (widget.core.api == null) {
      setState(() => _error = 'The local Core is not available.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
      _success = null;
    });
    try {
      await startBridgeSignIn(
        context,
        widget.core,
        email: _email.text.trim(),
        onAccountAdded: (accountId) async {
          final api = widget.core.api;
          if (api == null) throw Exception('The local Core is not available.');
          final result = await api.transferAccount(
            accountId,
            serverAddress: address,
            sessionPassword: password,
          );
          await widget.core.refresh(accountsToo: true);
          if (mounted) {
            _sessionPassword.clear();
            setState(
              () => _success =
                  'Transferred ${result.email} to the TANK Relay server.',
            );
          }
        },
      );
    } on Exception catch (e) {
      if (mounted) setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: const Text('TANK Relay account transfer')),
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 560),
          child: ListView(
            padding: const EdgeInsets.all(24),
            shrinkWrap: true,
            children: [
              const Icon(Icons.sync_alt_rounded, size: 42),
              const SizedBox(height: 16),
              Text(
                'Transfer one Firefox account',
                style: theme.textTheme.headlineSmall,
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 10),
              Text(
                'Start “tankrelay accounts add” on the server, then enter the temporary address and password shown there. Sign in on Mozilla’s official page; your Firefox password stays on this device.',
                style: theme.textTheme.bodyMedium,
              ),
              const SizedBox(height: 22),
              TextField(
                controller: _server,
                enabled: !_busy,
                keyboardType: TextInputType.url,
                autocorrect: false,
                decoration: const InputDecoration(
                  labelText: 'Server address',
                  hintText: 'http://203.0.113.10:8080/upload/…',
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: _sessionPassword,
                enabled: !_busy,
                obscureText: true,
                autocorrect: false,
                enableSuggestions: false,
                decoration: const InputDecoration(
                  labelText: 'Session password',
                  border: OutlineInputBorder(),
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: _email,
                enabled: !_busy,
                keyboardType: TextInputType.emailAddress,
                autocorrect: false,
                decoration: const InputDecoration(
                  labelText: 'Firefox account email (optional)',
                  border: OutlineInputBorder(),
                ),
              ),
              if (_error != null) ...[
                const SizedBox(height: 14),
                Text(
                  _error!,
                  style: TextStyle(color: theme.colorScheme.error),
                ),
              ],
              if (_success != null) ...[
                const SizedBox(height: 14),
                Text(
                  _success!,
                  style: TextStyle(color: theme.colorScheme.primary),
                ),
              ],
              const SizedBox(height: 20),
              FilledButton.icon(
                onPressed: _busy ? null : _start,
                icon: _busy
                    ? const SizedBox.square(
                        dimension: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.public_rounded),
                label: Text(
                  _busy ? 'Waiting for Mozilla sign-in…' : 'Sign in with Mozilla',
                ),
              ),
              const SizedBox(height: 12),
              Text(
                'The local Core creates an account-only Arman ZIP, encrypts it with AES-256-GCM, and waits for the server to confirm the native import.',
                style: theme.textTheme.bodySmall,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
