[Overview](../README.md) · [Installation](installation.md) · [Request format](protocol.md)

# Build from source

## Build the library

On Linux x86-64, install Go 1.26.10 or later, a C compiler and system C headers. Run the following command from the repository root.

```sh
go run ./cmd/package -build-only
```

The build produces `dist/linux_amd64/azure-translator.so` for [manual installation](installation.md#manual-installation). The library embeds the management page, logo and language list. Rebuild after editing those assets.

## Package for the store

```sh
go run ./cmd/package
```

The packager checks the x86-64 ELF shared library and its native exports. It writes the following files using the [plugin version](../internal/version/version.go).

```text
dist/
├── linux_amd64/azure-translator.so
├── azure-translator_<version>_linux_amd64.zip
└── checksums.txt
```

The ZIP contains only `azure-translator.so` at its root. The SHA-256 checksum covers the ZIP. Keep the ZIP and checksum together. The manual **Build package** workflow wraps both in a single Actions artifact. Extract the outer artifact once to retrieve them.

For a cross-build, keep Go on the build machine's native platform and pass a Linux x86-64 C compiler to the packager. For example, with Zig on the path, run

```sh
go run ./cmd/package -cc "zig cc -target x86_64-linux-gnu.2.17"
```

## Host interfaces

The host must support C ABI v1, a compatible RPC schema of 16 or newer and the following capabilities.

| Capability | Required behavior |
|---|---|
| Lifecycle | Register, reconfigure, quiesce and shut down the native plugin. |
| Models | Register and route the exact `azure-translator` model. |
| Execution | Dispatch non-streaming Chat Completions to a static executor. |
| Management | Serve public resources and authenticate settings and language requests before dispatch. |

The native entry point is [cmd/azure-translator](../cmd/azure-translator). [internal/plugin](../internal/plugin) handles host calls, [internal/protocol](../internal/protocol) validates batches and restores lines, [internal/translator](../internal/translator) talks to Azure and [internal/management](../internal/management) provides the page and settings storage.
