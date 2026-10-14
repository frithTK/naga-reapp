import Foundation
import Dispatch
import BridgeProtocol
import XKit
import SwiftyMobileDevice
#if os(Linux)
import Glibc
#else
import Darwin
#endif

// Native libraries never own the protocol descriptor. Their stdout/stderr is
// discarded; only our explicitly constructed messages leave this process.
private func protocolOutput() throws -> FileHandle {
    let fd = dup(STDOUT_FILENO)
    guard fd >= 0 else { throw Failure("BRIDGE_IO", "не удалось открыть канал bridge") }
    let sink = open("/dev/null", O_WRONLY)
    guard sink >= 0 else { close(fd); throw Failure("BRIDGE_IO", "не удалось изолировать вывод bridge") }
    defer { close(sink) }
    guard dup2(sink, STDOUT_FILENO) >= 0, dup2(sink, STDERR_FILENO) >= 0 else {
        close(fd); throw Failure("BRIDGE_IO", "не удалось изолировать вывод bridge")
    }
    return FileHandle(fileDescriptor: fd, closeOnDealloc: true)
}

private final class Server: @unchecked Sendable {
    private let output: FileHandle
    private let writer = NSLock()
    private let lock = NSLock()
    private let group = DispatchGroup()
    private var tasks: [UInt64: Task<Void, Never>] = [:]
    private var next: UInt64 = 0
    private var closing = false
    init(output: FileHandle) { self.output = output }

    func reply(_ response: Response) {
        guard let data = try? Wire.encode(response) else { return }
        writer.withLock { try? output.write(contentsOf: data) }
    }

    func submit(_ data: Data) {
        let request: Request
        do { request = try Wire.decode(data) }
        catch { reply(Response(error: .invalidRequest)); return }
        let admitted = lock.withLock { () -> Bool in
            guard !closing, tasks.count < 16 else { return false }
            next += 1
            let key = next
            group.enter()
            tasks[key] = Task.detached { [self] in
                defer { finished(key) }
                do {
                    try Task.checkCancellation()
                    let result = try await handle(request)
                    reply(Response(id: request.id, result: result))
                } catch let error as Failure {
                    reply(Response(id: request.id, error: error))
                } catch is CancellationError {
                    reply(Response(id: request.id, error: .cancelled))
                } catch {
                    reply(Response(id: request.id, error: Failure("BRIDGE_INTERNAL", "операция bridge не выполнена")))
                }
            }
            return true
        }
        if !admitted { reply(Response(id: request.id, error: .busy)) }
    }

    private func finished(_ key: UInt64) {
        _ = lock.withLock { tasks.removeValue(forKey: key) }
        group.leave()
    }

    func stop() {
        let active = lock.withLock { closing = true; return Array(tasks.values) }
        for task in active { task.cancel() }
        group.wait()
    }

    private func handle(_ request: Request) async throws -> JSONValue {
        switch request.method {
        case "bridge.ping": return Wire.ping
        case "device.probe": return try await probe()
        default: throw Failure("BRIDGE_UNKNOWN_METHOD", "метод bridge не поддерживается")
        }
    }

    // No UDID, DSID, device name, account or raw native error is returned.
    private func probe() async throws -> JSONValue {
        let devices: [USBMux.Device]
        do { devices = try USBMux.allDevices().filter { $0.connectionType == .usb } }
        catch { throw Failure("ENV_MISSING_DEVICE_STACK", "не удалось подключиться к стеку Apple USB") }
        guard !devices.isEmpty else { throw Failure("DEVICE_NOT_FOUND", "телефон по USB не найден") }
        guard devices.count == 1 else { throw Failure("DEVICE_SELECTION_REQUIRED", "для проверки оставьте один телефон по USB") }
        do {
            let connection = try await Connection.connection(forUDID: devices[0].udid, preferences: .init(lookupMode: .only(.usb))) { _ in }
            let afc: AFCClient = try await connection.startClient()
            let proxy: InstallationProxyClient = try await connection.startClient()
            return withExtendedLifetime((connection, afc, proxy)) {
                .object(["transport": .string("usb"), "handshake": .bool(true), "afc": .bool(true), "installation_proxy": .bool(true)])
            }
        } catch let error as LockdownClient.Error {
            switch error {
            case .passwordProtected: throw Failure("DEVICE_LOCKED", "разблокируйте телефон")
            case .pairingDialogResponsePending, .userDeniedPairing, .missingPairRecord:
                throw Failure("DEVICE_NOT_PAIRED", "подтвердите доверие компьютеру на телефоне")
            default: throw Failure("DEVICE_CONNECTION_FAILED", "не удалось открыть сервисы телефона")
            }
        } catch { throw Failure("DEVICE_CONNECTION_FAILED", "не удалось открыть сервисы телефона") }
    }
}

@main struct NagaAppleBridge {
    static func main() {
        guard let output = try? protocolOutput() else { exit(1) }
        let server = Server(output: output)
        var line = Data()
        var oversized = false
        var buffer = [UInt8](repeating: 0, count: 4096)
        while true {
            // Foundation's Linux read(upToCount:) may wait to fill the whole
            // buffer on a pipe. POSIX read returns the available bytes, keeping
            // a single request responsive while stdin stays open.
            let size = buffer.withUnsafeMutableBytes { read(STDIN_FILENO, $0.baseAddress, $0.count) }
            if size < 0 && errno == EINTR { continue }
            if size <= 0 { break }
            for byte in buffer.prefix(size) {
                if byte == 10 {
                    if oversized { server.reply(Response(error: .invalidRequest)) }
                    else if !line.isEmpty { server.submit(line) }
                    line.removeAll(keepingCapacity: true)
                    oversized = false
                } else if !oversized {
                    if line.count >= Wire.maxRequestBytes { oversized = true; line.removeAll(keepingCapacity: true) }
                    else { line.append(byte) }
                }
            }
        }
        // An unterminated request is not a frame. EOF cancels admitted workers.
        server.stop()
    }
}
