# Download authorization helper

`naga-store-auth` uses GenerateKBSync from Go ipatool commit
`b0fe32d8a1499c91969a490288cb32b30abd6072`. Build with
`bash scripts/build-store-auth.sh` or `... windows`. Product packaging builds
the matching CLI with `scripts/build-store-tools.sh` / `.ps1`.

Input is private JSON on stdin (guid, dsid); output is private JSON on stdout.
Invoke only from the native CLI, never directly in a terminal. Account data
does not enter argv. App signing and package decryption are not used.

Pinned frameworks are cached and verified by the upstream loader. Public
Range pages are bounded to 128 MiB. Preparation: 4-minute context; generation:
2-minute context; parent timeout: 390 seconds. Cancellation terminates the
process with its owning download process.

NAGA_STORE_AUTH_PROGRESS is research-only numeric progress; production removes
this variable. The CLI resolves the helper beside itself, never through PATH.
Windows runtime requires a real Windows check.
