# Atomic modules

[简体中文](README.zh.md)

AnKoo modules live in directories in this repository. Git branches are release
and development lines, not module dependency sources.

The intended layers are:

- `engine`: module discovery, manifests, version constraints, and lifecycle.
- `als`: Android capability APIs, including file access, notifications, and
  Shizuku operations.
- `ui`: Flutter-native views and shared interaction patterns.
- `agent`: AnKoo's Agent session and integration layer.
- `os`: Debian rootfs composition and OS-specific defaults.

Implementations may use Dart, Kotlin, or Node.js. Modules publish one
capability manifest format and call one another through registered services.
Dependencies are declared and loaded in topological order; dependency cycles
are rejected. This milestone implements the AnKoo shell and rootfs bootstrap
before filling out the module runtime.
