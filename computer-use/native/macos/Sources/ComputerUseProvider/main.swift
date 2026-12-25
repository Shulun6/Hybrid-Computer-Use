import ComputerUseProviderKit
import Darwin
import Foundation

@main
struct ComputerUseProviderMain {
    static func main() async {
        do {
            let transport = try ProviderLineTransport(
                arguments: CommandLine.arguments
            )
            let watchdog = try transport.watchOwner()
            defer { watchdog.cancel() }
            let bridge = ComputerUseRuntimeBridge(ownerConnected: { transport.ownerConnected })
            let server = ProviderServer(transport: transport, bridge: bridge)
            await server.run()
            Darwin._exit(EXIT_SUCCESS)
        } catch {
            fputs("computer-use provider startup failed: \(error)\n", stderr)
            exit(1)
        }
    }
}
