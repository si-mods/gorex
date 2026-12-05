import XCTest

nonisolated final class TailnetDiagnosticsTests: XCTestCase {
    @MainActor func testHiddenWhenDisabledAndStopped() {
        let row = TailnetDiagnosticRow.compute(
            enabled: false,
            state: "Stopped",
            signingIn: false,
            hasAuthURL: false,
            loginSheetOpen: false,
            ip: nil,
            tailnetName: nil,
            failure: nil
        )
        XCTAssertNil(row)
    }

    @MainActor func testSignInSteps() {
        let starting = TailnetDiagnosticRow.compute(
            enabled: true, state: "Starting", signingIn: true,
            hasAuthURL: false, loginSheetOpen: false,
            ip: nil, tailnetName: nil, failure: nil
        )
        XCTAssertEqual(starting?.tone, .reconnecting)
        XCTAssertEqual(starting?.subtitle, "Starting engine…")

        let requestingURL = TailnetDiagnosticRow.compute(
            enabled: true, state: "NeedsLogin", signingIn: true,
            hasAuthURL: false, loginSheetOpen: false,
            ip: nil, tailnetName: nil, failure: nil
        )
        XCTAssertEqual(requestingURL?.tone, .reconnecting)
        XCTAssertEqual(requestingURL?.subtitle, "Requesting sign-in URL…")

        let sheetOpen = TailnetDiagnosticRow.compute(
            enabled: true, state: "NeedsLogin", signingIn: true,
            hasAuthURL: true, loginSheetOpen: true,
            ip: nil, tailnetName: nil, failure: nil
        )
        XCTAssertEqual(sheetOpen?.tone, .reconnecting)
        XCTAssertEqual(sheetOpen?.subtitle, "Sign-in sheet open…")

        let awaitingApproval = TailnetDiagnosticRow.compute(
            enabled: true, state: "NeedsMachineAuth", signingIn: false,
            hasAuthURL: false, loginSheetOpen: false,
            ip: nil, tailnetName: nil, failure: nil
        )
        XCTAssertEqual(awaitingApproval?.tone, .reconnecting)
        XCTAssertEqual(awaitingApproval?.subtitle, "Awaiting admin approval")
    }

    @MainActor func testRunningAndFailureRows() {
        let running = TailnetDiagnosticRow.compute(
            enabled: true, state: "Running", signingIn: false,
            hasAuthURL: false, loginSheetOpen: false,
            ip: "100.64.0.10", tailnetName: "example.ts.net", failure: nil
        )
        XCTAssertEqual(running?.tone, .ready)
        XCTAssertEqual(running?.subtitle, "100.64.0.10 · example.ts.net")
        XCTAssertEqual(running?.reportLine, "Built-in Tailscale: 100.64.0.10 · example.ts.net (running)")

        let failed = TailnetDiagnosticRow.compute(
            enabled: true, state: "Stopped", signingIn: false,
            hasAuthURL: false, loginSheetOpen: false,
            ip: nil, tailnetName: nil, failure: "network unreachable"
        )
        XCTAssertEqual(failed?.tone, .offline)
        XCTAssertEqual(failed?.subtitle, "network unreachable")
        XCTAssertEqual(failed?.metric, "error")
    }

    @MainActor
    func testDiagnosticReportIncludesTailnetLine() {
        let row = TailnetDiagnosticRow(tone: .ready, subtitle: "100.64.0.10 · example.ts.net", metric: "running")
        let report = DeveloperModeSummary.diagnosticReport(
            version: "1.1",
            build: "42",
            system: "iOS 26.0",
            networkLine: "Wi-Fi · IPv4",
            hosts: [],
            entries: [],
            tailnet: row
        )
        XCTAssertTrue(report.contains("Built-in Tailscale: 100.64.0.10 · example.ts.net (running)"))
    }
}
