import 'package:material_ui/material_ui.dart';

/// The widest the content of a screen gets, in logical pixels: on a tablet or
/// a phone in landscape, wider lines and fields are hard to read and to reach
/// (#100). Material sizes windows as compact below 600 and medium up to 840:
/// a compact window keeps its whole width, and a wider one gets the single
/// column of a phone, a little wider than a compact window.
const readableWidth = 640.0;

/// Gives [child] the whole width of the screen up to [readableWidth], centred,
/// and its whole height. On a phone in portrait, the screen is narrower, and
/// the child takes it whole, as without this widget.
///
/// For the body of a [Scaffold]: it needs a bounded height, and throws in a
/// [ListView] or any other parent that does not bound it.
class ReadableWidth extends StatelessWidget {
  const ReadableWidth({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.topCenter,
    child: ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: readableWidth),
      // Align loosens the constraints: without this, a child that sizes
      // itself, such as a Column, would shrink to its content and be centred.
      child: SizedBox.expand(child: child),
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
