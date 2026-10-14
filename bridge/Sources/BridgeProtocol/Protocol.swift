import Foundation

public enum JSONValue: Codable, Sendable, Equatable {
    case null, bool(Bool), number(Double), string(String)
    case array([JSONValue]), object([String: JSONValue])

    public init(from decoder: any Decoder) throws {
        let value = try decoder.singleValueContainer()
        if value.decodeNil() { self = .null }
        else if let v = try? value.decode(Bool.self) { self = .bool(v) }
        else if let v = try? value.decode(String.self) { self = .string(v) }
        else if let v = try? value.decode(Double.self) { self = .number(v) }
        else if let v = try? value.decode([JSONValue].self) { self = .array(v) }
        else { self = .object(try value.decode([String: JSONValue].self)) }
    }

    public func encode(to encoder: any Encoder) throws {
        var value = encoder.singleValueContainer()
        switch self {
        case .null: try value.encodeNil()
        case .bool(let v): try value.encode(v)
        case .number(let v): try value.encode(v)
        case .string(let v): try value.encode(v)
        case .array(let v): try value.encode(v)
        case .object(let v): try value.encode(v)
        }
    }
}

public struct Request: Decodable, Sendable {
    public let id: JSONValue
    public let method: String
    public let params: JSONValue?

    public func validate() throws {
        switch id {
        case .number(let n):
            guard n >= 0, n <= 9_007_199_254_740_991, n.rounded() == n else { throw Failure.invalidRequest }
        case .string(let s):
            guard !s.isEmpty, s.utf8.count <= 128,
                  s.utf8.allSatisfy({ ($0 >= 48 && $0 <= 57) || ($0 >= 65 && $0 <= 90) || ($0 >= 97 && $0 <= 122) || $0 == 45 || $0 == 95 })
            else { throw Failure.invalidRequest }
        default: throw Failure.invalidRequest
        }
        guard !method.isEmpty, method.utf8.count <= 128 else { throw Failure.invalidRequest }
        if let params, params != .null {
            guard case .object = params else { throw Failure.invalidRequest }
        }
    }
}

public struct Failure: Error, Codable, Sendable, Equatable {
    public let code: String
    public let message: String
    public init(_ code: String, _ message: String) { self.code = code; self.message = message }
    public static let invalidRequest = Failure("BRIDGE_INVALID_REQUEST", "некорректный запрос bridge")
    public static let busy = Failure("BRIDGE_BUSY", "bridge занят")
    public static let cancelled = Failure("CANCELLED", "операция отменена")
}

public struct Response: Encodable, Sendable {
    public let id: JSONValue
    public let ok: Bool
    public let result: JSONValue?
    public let error: Failure?
    public init(id: JSONValue = .null, result: JSONValue) {
        self.id = id; self.ok = true; self.result = result; self.error = nil
    }
    public init(id: JSONValue = .null, error: Failure) {
        self.id = id; self.ok = false; self.result = nil; self.error = error
    }
}

public enum Wire {
    public static let version = 1
    public static let maxRequestBytes = 16 * 1024
    public static let maxResponseBytes = 1024 * 1024
    public static let upstream = "d802c719e43fb2d66a7c7879f7dff75bfdd96a27"
    public static func decode(_ data: Data) throws -> Request {
        guard data.count <= maxRequestBytes else { throw Failure.invalidRequest }
        let request = try JSONDecoder().decode(Request.self, from: data)
        try request.validate()
        return request
    }
    public static func encode(_ response: Response) throws -> Data {
        var data = try JSONEncoder().encode(response)
        guard data.count < maxResponseBytes else { throw Failure.invalidRequest }
        data.append(10)
        return data
    }
    public static var ping: JSONValue {
        .object([
            "protocol_version": .number(Double(version)),
            "upstream_revision": .string(upstream),
            "capabilities": .object([
                "device_probe": .bool(true), "install": .bool(false), "upgrade": .bool(false),
                "device_events": .bool(false), "developer_auth": .bool(false),
                "sms": .bool(false), "sign": .bool(false), "local_anisette": .bool(false),
            ]),
        ])
    }
}
