import Foundation
import Synchronization
import Testing
import InstallationProxyFixture
import SwiftyMobileDevice

private final class Marker: Sendable {}
private final class Counter: Sendable {
    private let count = Mutex<Int>(0)
    func increment() { count.withLock { $0 += 1 } }
    var value: Int { count.withLock { $0 } }
}
private final class WeakMarker: @unchecked Sendable {
    weak var value: Marker?
    init(_ value: Marker) { self.value = value }
}

@Suite(.serialized)
struct LifetimeTests {
    private func waitForStart(_ client: InstallationProxyClient) async throws {
        let clock = ContinuousClock()
        let deadline = clock.now + .seconds(2)
        while naga_fixture_started(client.raw) == 0 {
            try #require(clock.now < deadline, "native command was not started")
            try await Task.sleep(for: .milliseconds(1))
        }
    }

    private func operation(_ method: String, client: InstallationProxyClient,
                           marker: Marker, calls: Counter) async throws {
        let progress: @Sendable (InstallationProxyClient.RequestProgress) -> Void = { _ in
            withExtendedLifetime(marker) { calls.increment() }
        }
        switch method {
        case "install", "upgrade":
            try await client.install(package: URL(fileURLWithPath: "/fixture.ipa"),
                                     upgrade: method == "upgrade", progress: progress)
        case "uninstall": try await client.uninstall(bundleID: "test.app", progress: progress)
        case "archive": try await client.archive(app: "test.app", progress: progress)
        case "restore": try await client.restore(app: "test.app", progress: progress)
        case "removeArchive": try await client.removeArchive(app: "test.app", progress: progress)
        default:
            try await client.browse(resultType: String.self) { _, _, _ in
                withExtendedLifetime(marker) { calls.increment() }
            }
        }
    }

    @Test(arguments: ["install", "upgrade", "uninstall", "archive", "restore", "removeArchive", "browse"])
    func cancellationRetainsCallbackUntilNativeClose(_ method: String) async throws {
        let calls = Counter()
        var client: InstallationProxyClient? = InstallationProxyClient(raw: try #require(naga_fixture_create()))
        var marker: Marker? = Marker()
        let weakMarker = WeakMarker(try #require(marker))
        let freed = naga_fixture_freed()
        let task = Task { [client = try #require(client), marker = try #require(marker)] in
            do {
                try await operation(method, client: client, marker: marker, calls: calls)
                return false
            } catch is CancellationError { return true }
            catch { Issue.record("unexpected operation failure"); return false }
        }
        marker = nil
        try await waitForStart(try #require(client))
        task.cancel()
        #expect(await task.value, "cancellation must not become a successful operation")
        // Neither ending the Swift task nor late C statuses may free callback data.
        #expect(weakMarker.value != nil)
        naga_fixture_progress(try #require(client).raw)
        naga_fixture_complete(try #require(client).raw)
        #expect(calls.value == 0)
        client = nil
        #expect(naga_fixture_freed() == freed + 1, "browse must not retain its client in a cycle")
        #expect(weakMarker.value == nil, "callback data must be released after C joins")
    }

    @Test func completedCallbackSurvivesUntilClose() async throws {
        let calls = Counter()
        var client: InstallationProxyClient? = InstallationProxyClient(raw: try #require(naga_fixture_create()))
        var marker: Marker? = Marker()
        let weakMarker = WeakMarker(try #require(marker))
        let task = Task { [client = try #require(client), marker = try #require(marker)] in
            try await operation("install", client: client, marker: marker, calls: calls)
        }
        marker = nil
        try await waitForStart(try #require(client))
        naga_fixture_progress(try #require(client).raw)
        naga_fixture_complete(try #require(client).raw)
        try await task.value
        #expect(calls.value == 2)
        #expect(weakMarker.value != nil)
        naga_fixture_progress(try #require(client).raw)
        #expect(calls.value == 2, "terminal callbacks must not publish later progress")
        client = nil
        #expect(weakMarker.value == nil)
    }

    @Test func browseReportsImmediateNativeFailure() async throws {
        let client = InstallationProxyClient(raw: try #require(naga_fixture_create()))
        naga_fixture_fail(client.raw)
        do {
            try await client.browse(resultType: String.self) { _, _, _ in }
            Issue.record("native failure was reported as success")
        } catch let error as InstallationProxyClient.Error {
            #expect(error == .connFailed)
        }
        #expect(naga_fixture_started(client.raw) == 0)
    }

    @Test func callbackRetentionIsBounded() async throws {
        let client = InstallationProxyClient(raw: try #require(naga_fixture_create()))
        // Native failures also retain their opaque data until client close.
        naga_fixture_fail(client.raw)
        for _ in 0..<64 {
            do { try await client.removeArchive(app: "test.app") { _ in } }
            catch let error as InstallationProxyClient.Error { #expect(error == .connFailed) }
        }
        do {
            try await client.removeArchive(app: "test.app") { _ in }
            Issue.record("unbounded callback retention")
        } catch let error as InstallationProxyClient.Error {
            #expect(error == .requestLimitReached)
        }
    }
}
