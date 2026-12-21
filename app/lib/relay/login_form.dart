import 'package:material_ui/material_ui.dart';

class LoginInput {
  LoginInput(
    this.server,
    this.sessionPassword,
    this.email,
    this.firefoxPassword,
  );
  final String server;
  String sessionPassword;
  final String email;
  String firefoxPassword;
}

String? validateServer(String value) {
  final uri = Uri.tryParse(value.trim());
  if (uri == null ||
      !['http', 'https'].contains(uri.scheme) ||
      uri.host.isEmpty ||
      uri.userInfo.isNotEmpty ||
      uri.hasQuery ||
      uri.hasFragment ||
      !RegExp(r'^/upload/[0-9a-f]{32}$').hasMatch(uri.path)) {
    return 'Paste the full temporary upload URL from “tankrelay accounts add”.';
  }
  return null;
}

class LoginForm extends StatefulWidget {
  const LoginForm({super.key, required this.onLogin});
  final Future<String> Function(BuildContext context, LoginInput input) onLogin;

  @override
  State<LoginForm> createState() => _LoginFormState();
}

class _LoginFormState extends State<LoginForm> {
  static const _text = Color(0xFFF3F7FD);
  static const _muted = Color(0xFF9AACC2);
  static const _quiet = Color(0xFF71849C);
  static const _inputFill = Color(0xFF081423);
  static const _fieldEdge = Color(0xFF263B56);

  final _form = GlobalKey<FormState>();
  final _server = TextEditingController();
  final _session = TextEditingController();
  final _email = TextEditingController();
  final _password = TextEditingController();
  bool _busy = false;
  String? _result;
  bool _failed = false;

  @override
  void dispose() {
    for (final controller in [_server, _session, _email, _password]) {
      controller.clear();
      controller.dispose();
    }
    super.dispose();
  }

  Future<void> _login() async {
    if (!_form.currentState!.validate()) {
      return;
    }
    setState(() {
      _busy = true;
      _result = null;
      _failed = false;
    });
    final input = LoginInput(
      _server.text.trim(),
      _session.text.trim(),
      _email.text.trim(),
      _password.text,
    );
    try {
      _session.clear();
      _password.clear();
      final result = await widget.onLogin(context, input);
      if (mounted) setState(() => _result = result);
    } catch (_) {
      if (mounted) {
        setState(() {
          _failed = true;
          _result = 'Login or transfer did not complete. The browser shows transfer errors. Start a new server session if needed and try again.';
        });
      }
    } finally {
      input.sessionPassword = '';
      input.firefoxPassword = '';
      if (mounted) {
        _session.clear();
        _password.clear();
        setState(() => _busy = false);
      }
    }
  }

  Widget _field(
    String label,
    TextEditingController controller,
    String? Function(String) validate, {
    bool password = false,
    String? hint,
    required IconData icon,
    TextInputType keyboardType = TextInputType.text,
  }) => TextFormField(
    controller: controller,
    enabled: !_busy,
    obscureText: password,
    autocorrect: false,
    enableSuggestions: false,
    keyboardType: password ? TextInputType.visiblePassword : keyboardType,
    textDirection: TextDirection.ltr,
    textAlign: TextAlign.left,
    validator: (value) => validate(value ?? ''),
    decoration: InputDecoration(
      hintText: hint,
      prefixIcon: Icon(icon, size: 18, color: _quiet),
      filled: true,
      fillColor: _inputFill,
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 12),
      isDense: true,
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: _fieldEdge),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: _fieldEdge),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: Color(0xFF43A0FF), width: 1.4),
      ),
      errorBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: Color(0xFFC76C78)),
      ),
      focusedErrorBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(10),
        borderSide: const BorderSide(color: Color(0xFFFF8989), width: 1.4),
      ),
      hintStyle: const TextStyle(color: _quiet, fontSize: 12),
      errorStyle: const TextStyle(color: Color(0xFFFF8989), fontSize: 11),
    ),
  );

  @override
  Widget build(BuildContext context) => Scaffold(
    body: Container(
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomRight,
          colors: [Color(0xFF0A1728), Color(0xFF07111F), Color(0xFF080F1B)],
        ),
      ),
      child: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 22),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 440),
              child: Container(
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(17),
                  border: Border.all(color: const Color(0xFF1D3048)),
                  gradient: const LinearGradient(
                    begin: Alignment.topLeft,
                    end: Alignment.bottomRight,
                    colors: [Color(0xFF102034), Color(0xFF0A1626)],
                  ),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x55000000),
                      blurRadius: 42,
                      offset: Offset(0, 20),
                    ),
                  ],
                ),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(17),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Container(
                        height: 2,
                        decoration: const BoxDecoration(
                          gradient: LinearGradient(
                            colors: [
                              Color(0x00176FDB),
                              Color(0xFF176FDB),
                              Color(0xFF45BAFF),
                              Color(0xFF176FDB),
                              Color(0x00176FDB),
                            ],
                          ),
                        ),
                      ),
                      Padding(
                        padding: const EdgeInsets.fromLTRB(28, 25, 28, 21),
                        child: Form(
                          key: _form,
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              Row(
                                children: [
                                  Image.asset(
                                    'assets/brand/tank-relay-icon.png',
                                    width: 56,
                                    height: 56,
                                    excludeFromSemantics: true,
                                  ),
                                  const SizedBox(width: 13),
                                  Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      RichText(
                                        text: const TextSpan(
                                          style: TextStyle(
                                            color: Color(0xFFF7FAFF),
                                            fontSize: 18,
                                            fontWeight: FontWeight.w800,
                                            letterSpacing: 1.4,
                                          ),
                                          children: [
                                            TextSpan(text: 'TANK '),
                                            TextSpan(
                                              text: 'RELAY',
                                              style: TextStyle(
                                                color: Color(0xFF49A5FF),
                                              ),
                                            ),
                                          ],
                                        ),
                                      ),
                                      const SizedBox(height: 5),
                                      const Text(
                                        'MOZILLA ACCOUNT TRANSFER',
                                        style: TextStyle(
                                          color: Color(0xFF8AA0B9),
                                          fontSize: 9,
                                          fontWeight: FontWeight.w700,
                                          letterSpacing: 1.45,
                                        ),
                                      ),
                                    ],
                                  ),
                                ],
                              ),
                              const SizedBox(height: 24),
                              const Text(
                                'Transfer a Firefox account',
                                style: TextStyle(
                                  color: _text,
                                  fontSize: 22,
                                  fontWeight: FontWeight.w700,
                                  letterSpacing: -0.5,
                                ),
                              ),
                              const SizedBox(height: 6),
                              const Text(
                                'Start a one-time session on your server, then enter its details here.',
                                style: TextStyle(
                                  color: _muted,
                                  fontSize: 12,
                                  height: 1.5,
                                ),
                              ),
                              const SizedBox(height: 19),
                              _label('Server Address'),
                              const SizedBox(height: 6),
                              _field(
                                'Server Address',
                                _server,
                                validateServer,
                                icon: Icons.dns_outlined,
                                keyboardType: TextInputType.url,
                                hint: 'http://server:8080/upload/…',
                              ),
                              const SizedBox(height: 12),
                              _label('Session Password'),
                              const SizedBox(height: 6),
                              _field(
                                'Session Password',
                                _session,
                                (value) =>
                                    RegExp(r'^[A-Z2-7]{52}$').hasMatch(
                                      value.toUpperCase().replaceAll(
                                        RegExp(r'[\s-]'),
                                        '',
                                      ),
                                    )
                                    ? null
                                    : 'Enter the session password printed by the server.',
                                icon: Icons.key_outlined,
                                password: true,
                                hint: '52-character one-time password',
                              ),
                              const SizedBox(height: 12),
                              _label('Firefox Account Email'),
                              const SizedBox(height: 6),
                              _field(
                                'Firefox Account Email',
                                _email,
                                (value) =>
                                    RegExp(r'^[^\s@]+@[^\s@]+\.[^\s@]+$')
                                        .hasMatch(value.trim())
                                    ? null
                                    : 'Enter your Firefox account email.',
                                icon: Icons.alternate_email_rounded,
                                keyboardType: TextInputType.emailAddress,
                                hint: 'you@example.com',
                              ),
                              const SizedBox(height: 12),
                              _label('Firefox Account Password'),
                              const SizedBox(height: 6),
                              _field(
                                'Firefox Account Password',
                                _password,
                                (value) => value.isEmpty
                                    ? 'Enter your Firefox account password.'
                                    : null,
                                icon: Icons.lock_outline_rounded,
                                password: true,
                              ),
                              const SizedBox(height: 14),
                              Container(
                                padding: const EdgeInsets.all(11),
                                decoration: BoxDecoration(
                                  color: const Color(0xFF0B1A2B),
                                  borderRadius: BorderRadius.circular(9),
                                  border: Border.all(
                                    color: const Color(0xFF1C3048),
                                  ),
                                ),
                                child: const Row(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Icon(
                                      Icons.shield_outlined,
                                      size: 17,
                                      color: Color(0xFF55A9FF),
                                    ),
                                    SizedBox(width: 9),
                                    Expanded(
                                      child: Text(
                                        'Your Firefox password is entered only on Mozilla’s official page. Complete any CAPTCHA or confirmation in the browser. Password fields clear when you start.',
                                        style: TextStyle(
                                          color: _muted,
                                          fontSize: 10.5,
                                          height: 1.45,
                                        ),
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                              const SizedBox(height: 16),
                              DecoratedBox(
                                decoration: BoxDecoration(
                                  borderRadius: BorderRadius.circular(10),
                                  gradient: const LinearGradient(
                                    begin: Alignment.topCenter,
                                    end: Alignment.bottomCenter,
                                    colors: [
                                      Color(0xFF318FF8),
                                      Color(0xFF1974DF),
                                    ],
                                  ),
                                  boxShadow: const [
                                    BoxShadow(
                                      color: Color(0x33126ADC),
                                      blurRadius: 17,
                                      offset: Offset(0, 7),
                                    ),
                                  ],
                                ),
                                child: FilledButton.icon(
                                  onPressed: _busy ? null : _login,
                                  style: FilledButton.styleFrom(
                                    minimumSize: const Size.fromHeight(46),
                                    backgroundColor: Colors.transparent,
                                    disabledBackgroundColor: const Color(
                                      0xFF35658F,
                                    ),
                                    shadowColor: Colors.transparent,
                                    foregroundColor: Colors.white,
                                    shape: RoundedRectangleBorder(
                                      borderRadius: BorderRadius.circular(10),
                                    ),
                                    textStyle: const TextStyle(
                                      fontSize: 11,
                                      fontWeight: FontWeight.w800,
                                      letterSpacing: 0.8,
                                    ),
                                  ),
                                  icon: _busy
                                      ? const SizedBox.square(
                                          dimension: 17,
                                          child: CircularProgressIndicator(
                                            strokeWidth: 2,
                                            color: Colors.white,
                                          ),
                                        )
                                      : const Icon(Icons.login_rounded),
                                  label: Text(
                                    _busy
                                        ? 'LOGIN IN PROGRESS…'
                                        : 'LOGIN AND TRANSFER ACCOUNT',
                                  ),
                                ),
                              ),
                              if (_result != null) ...[
                                const SizedBox(height: 13),
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 11,
                                    vertical: 10,
                                  ),
                                  decoration: BoxDecoration(
                                    color:
                                        (_failed
                                                ? const Color(0xFFFF8989)
                                                : const Color(0xFF77DBA6))
                                            .withValues(alpha: 0.08),
                                    borderRadius: BorderRadius.circular(9),
                                    border: Border.all(
                                      color:
                                          (_failed
                                                  ? const Color(0xFFFF8989)
                                                  : const Color(0xFF77DBA6))
                                              .withValues(alpha: 0.3),
                                    ),
                                  ),
                                  child: Row(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      Icon(
                                        _failed
                                            ? Icons.error_outline_rounded
                                            : Icons
                                                  .check_circle_outline_rounded,
                                        size: 17,
                                        color: _failed
                                            ? const Color(0xFFFF8989)
                                            : const Color(0xFF77DBA6),
                                      ),
                                      const SizedBox(width: 8),
                                      Expanded(
                                        child: Text(
                                          _result!,
                                          style: TextStyle(
                                            color: _failed
                                                ? const Color(0xFFFFA0A0)
                                                : const Color(0xFF8CE8B6),
                                            fontSize: 11,
                                            height: 1.4,
                                          ),
                                        ),
                                      ),
                                    ],
                                  ),
                                ),
                              ],
                              const SizedBox(height: 15),
                              const Divider(
                                color: Color(0x223D5875),
                                height: 1,
                              ),
                              const SizedBox(height: 12),
                              const Text(
                                'ONE-TIME TRANSFER  ·  NO VPN OR SYSTEM PROXY CHANGES',
                                textAlign: TextAlign.center,
                                style: TextStyle(
                                  color: Color(0xFF71849C),
                                  fontSize: 8.5,
                                  fontWeight: FontWeight.w700,
                                  letterSpacing: 0.7,
                                ),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    ),
  );

  Widget _label(String value) => Text(
    value,
    style: const TextStyle(
      color: Color(0xFFDCE6F3),
      fontSize: 11,
      fontWeight: FontWeight.w600,
      letterSpacing: 0.2,
    ),
  );
}
