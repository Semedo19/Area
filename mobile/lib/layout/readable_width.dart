import 'package:material_ui/material_ui.dart';

/// The widest the content of a screen gets, in logical pixels: on a tablet or
/// a phone in landscape, wider lines and fields are hard to read and to reach
/// (#100). About the width of a large phone held in landscape.
const readableWidth = 640.0;

/// Keeps [child] to [readableWidth], centred, on a wider screen. On a phone in
/// portrait, the screen is narrower, and the child takes it whole.
class ReadableWidth extends StatelessWidget {
  const ReadableWidth({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.topCenter,
    child: ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: readableWidth),
      child: child,
    ),
  );
}

/// The body of a screen: [SafeArea], then [ReadableWidth].
class ReadableSafeArea extends StatelessWidget {
  const ReadableSafeArea({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) =>
      SafeArea(child: ReadableWidth(child: child));
}
