import Foundation
import Testing
@testable import BridgeProtocol

@Test func roundTripRequestAndPing() throws {
    let request = try Wire.decode(Data(#"{"id":7,"method":"bridge.ping"}"#.utf8))
    let data = try Wire.encode(Response(id: request.id, result: Wire.ping))
    let json = try JSONSerialization.jsonObject(with: data) as! [String: Any]
    #expect(json["id"] as? Int == 7)
    #expect(json["ok"] as? Bool == true)
    let result = json["result"] as! [String: Any]
    #expect(result["protocol_version"] as? Int == 1)
    #expect((result["capabilities"] as? [String: Bool])?["install"] == false)
}

@Test(arguments: [#"{"id":null,"method":"bridge.ping"}"#, #"{"id":-1,"method":"bridge.ping"}"#, #"{"id":1,"method":"bridge.ping","params":[]}"#, #"{"id":"contains spaces","method":"bridge.ping"}"#])
func rejectsInvalidEnvelope(_ value: String) {
    #expect(throws: (any Error).self) { try Wire.decode(Data(value.utf8)) }
}

@Test func errorNeverEchoesRequest() throws {
    let data = try Wire.encode(Response(error: .invalidRequest))
    let json = try JSONSerialization.jsonObject(with: data) as! [String: Any]
    #expect(json["result"] == nil)
    #expect((json["error"] as? [String: String])?["code"] == "BRIDGE_INVALID_REQUEST")
    #expect(data.last == 10)
    #expect(!data.contains(13))
}

@Test func requestLimitIsEnforced() {
    #expect(throws: (any Error).self) { try Wire.decode(Data(repeating: 32, count: Wire.maxRequestBytes + 1)) }
}
