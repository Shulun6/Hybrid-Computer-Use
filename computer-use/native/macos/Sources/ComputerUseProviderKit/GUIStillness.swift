import Foundation

struct DesktopCaptureLayoutChangedError: Error, LocalizedError {
    var errorDescription: String? {
        "Desktop layout changed during screenshot capture."
    }
}

struct GUIStillnessDiagnostics: Equatable {
    let settleBudgetMS: Int
    let attempts: Int
    let layoutChangeRetries: Int
    let elapsedMS: Int
    let lastErrorCode: String?

    var wireDictionary: [String: Any] {
        var dict: [String: Any] = [
            "settle_budget_ms": settleBudgetMS,
            "attempts": attempts,
            "layout_change_retries": layoutChangeRetries,
            "elapsed_ms": elapsedMS,
        ]
        if let lastErrorCode, !lastErrorCode.isEmpty {
            dict["last_error_code"] = lastErrorCode
        }
        return dict
    }
}

struct GUIStillnessError: Error, LocalizedError {
    let underlying: Error
    let diagnostics: GUIStillnessDiagnostics

    var errorDescription: String? {
        (underlying as? LocalizedError)?.errorDescription ?? String(describing: underlying)
    }
}

struct GUIStillnessResult<Sample> {
    let sample: Sample
    let quiescent: Bool
    let diagnostics: GUIStillnessDiagnostics?

    init(sample: Sample, quiescent: Bool, diagnostics: GUIStillnessDiagnostics? = nil) {
        self.sample = sample
        self.quiescent = quiescent
        self.diagnostics = diagnostics
    }
}

private func stillnessErrorCode(_ error: Error) -> String {
    if error is DesktopCaptureLayoutChangedError {
        return "desktop_capture_layout_changed"
    }
    if let computerError = error as? ComputerUseError,
       case .permissionDenied = computerError {
        return "permission_denied"
    }
    return "capture_failed"
}

func sampleGUIStillness<Sample>(
    settleMS: Int,
    capture: (TimeInterval) throws -> Sample,
    identical: (Sample, Sample) -> Bool,
    clock: () -> TimeInterval = { ProcessInfo.processInfo.systemUptime },
    sleep: (TimeInterval) -> Void = { Thread.sleep(forTimeInterval: $0) }
) throws -> GUIStillnessResult<Sample> {
    guard (0...3000).contains(settleMS) else {
        throw ComputerUseError.invalidArguments("gui settle_ms must be between 0 and 3000")
    }
    let overallStart = clock()
    var attempts = 0
    var layoutChangeRetries = 0
    func makeDiagnostics(_ lastCode: String?) -> GUIStillnessDiagnostics {
        GUIStillnessDiagnostics(
            settleBudgetMS: settleMS,
            attempts: attempts,
            layoutChangeRetries: layoutChangeRetries,
            elapsedMS: max(0, Int(((clock() - overallStart) * 1000).rounded())),
            lastErrorCode: lastCode
        )
    }
    var previous: Sample?
    do {
        attempts += 1
        let first = try capture(screenshotCaptureTimeout)
        guard settleMS > 0 else {
            return GUIStillnessResult(
                sample: first,
                quiescent: false,
                diagnostics: makeDiagnostics(nil)
            )
        }
        previous = first
    } catch is DesktopCaptureLayoutChangedError where settleMS > 0 {
        // A rejected image supplies neither coordinates nor stability evidence.
        layoutChangeRetries += 1
        previous = nil
    } catch {
        throw GUIStillnessError(
            underlying: error,
            diagnostics: makeDiagnostics(stillnessErrorCode(error))
        )
    }
    // The first capture attempt precedes the settle budget, including when its
    // layout changed. Retries share this deadline; they never replay input.
    // Require four identical samples spanning 300ms, 100ms apart.
    let start = clock()
    let deadline = start + Double(settleMS) / 1000
    var stableStartedAt = start
    var stableSamples = previous == nil ? 0 : 1
    while true {
        let remaining = deadline - clock()
        guard remaining > 1e-9 else { break }
        sleep(min(0.1, remaining))
        guard deadline - clock() > 1e-9 else { break }
        // As on Linux, an in-flight capture may finish beyond the settle cap.
        // Keep its normal bounded timeout: a short settle budget must not turn
        // a healthy ScreenCaptureKit request into a provider reset.
        let current: Sample
        do {
            attempts += 1
            current = try capture(screenshotCaptureTimeout)
        } catch let error as DesktopCaptureLayoutChangedError {
            layoutChangeRetries += 1
            guard deadline - clock() > 1e-9 else {
                throw GUIStillnessError(
                    underlying: error,
                    diagnostics: makeDiagnostics(stillnessErrorCode(error))
                )
            }
            previous = nil
            stableSamples = 0
            continue
        } catch {
            throw GUIStillnessError(
                underlying: error,
                diagnostics: makeDiagnostics(stillnessErrorCode(error))
            )
        }
        let sampledAt = clock()
        if let previous, identical(previous, current) {
            stableSamples += 1
        } else {
            stableStartedAt = sampledAt
            stableSamples = 1
        }
        previous = current
        if sampledAt >= deadline {
            return GUIStillnessResult(
                sample: current,
                quiescent: false,
                diagnostics: makeDiagnostics(nil)
            )
        }
        if stableSamples >= 4, sampledAt - stableStartedAt + 1e-9 >= 0.3 {
            return GUIStillnessResult(
                sample: current,
                quiescent: true,
                diagnostics: makeDiagnostics(nil)
            )
        }
    }
    // Even a budget too short for a comparison must return a post-wait image.
    do {
        attempts += 1
        return GUIStillnessResult(
            sample: try capture(screenshotCaptureTimeout),
            quiescent: false,
            diagnostics: makeDiagnostics(nil)
        )
    } catch {
        throw GUIStillnessError(
            underlying: error,
            diagnostics: makeDiagnostics(stillnessErrorCode(error))
        )
    }
}
