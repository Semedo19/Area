/// Four decimal numbers without leading zero: the only IPv4 form read as an
/// address. `010.0.0.1`, `10.1` or `167772161` are not: another reader could
/// take them for another address.
final _ipv4 = RegExp(
  r'^(0|[1-9]\d{0,2})\.(0|[1-9]\d{0,2})\.(0|[1-9]\d{0,2})\.(0|[1-9]\d{0,2})$',
);

/// Whether [host], the `host` of a [Uri], is a local address: the only ones
/// that `http://` may reach (ADR 0024).
///
/// Any name but `localhost` is refused, even one that points to the local
/// network: nothing says where it will point next time. So are the link-local
/// addresses, the range shared by carriers and VPNs (`100.64.0.0/10`), the
/// unspecified address, and an IPv4 address written in IPv6.
bool isLocalAddress(String host) {
  if (host == 'localhost') {
    return true;
  }
  if (host.contains(':')) {
    return _isLocalIPv6(host);
  }
  final match = _ipv4.firstMatch(host);
  if (match == null) {
    return false;
  }
  final bytes = [for (var i = 1; i <= 4; i++) int.parse(match.group(i)!)];
  return bytes.every((byte) => byte <= 255) && _isLocalIPv4(bytes);
}

bool _isLocalIPv4(List<int> bytes) => switch (bytes) {
  [127, ...] => true, // 127.0.0.0/8, loopback
  [10, ...] => true, // 10.0.0.0/8, with the 10.0.2.2 of the emulator
  [172, >= 16 && <= 31, ...] => true, // 172.16.0.0/12
  [192, 168, ...] => true, // 192.168.0.0/16
  _ => false,
};

bool _isLocalIPv6(String host) {
  final List<int> bytes;
  try {
    bytes = Uri.parseIPv6Address(host);
  } on FormatException {
    // A zone (`fe80::1%25eth0`) belongs to link-local addresses, refused.
    return false;
  }
  final isLoopback =
      bytes.last == 1 && bytes.take(15).every((byte) => byte == 0);
  final isUniqueLocal = bytes.first & 0xfe == 0xfc; // fc00::/7
  return isLoopback || isUniqueLocal;
}
