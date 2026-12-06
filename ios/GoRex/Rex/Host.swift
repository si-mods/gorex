import ActivityKit
import Foundation
import Network
import Observation
import SwiftUI

/// A server the app connects to, as the user added it.
struct HostConfig: Codable, Identifiable, Hashable {
    var id = UUID()
    var name: String
    var url: URL
    /// Set with the icon, for a list saved before the icon to read.
    var desktop = false
    /// The SF Symbol that stands for the host, one of Icon.all; nil is
    /// the laptop or desktop of a list saved before it.
    var icon: String?
    /// The program and arguments new windows run, as typed; nil or empty
    /// runs the host's login shell.
    var command: String?
    /// How the app reaches the host; nil is through the system. Optional,
    /// as a list saved without it must still decode.
    var transport: Transport?
    /// The GoRex machine's tailcat address, for a host paired by its Rex
    /// Go code; optional as transport is.
    var tailcat: Tailcat?
    /// An ssh:// host as its address names it, with the host key trusted
    /// on first connect; optional as transport is, and never a transport
    /// value, so a list read by a build without it stays whole
    /// (docs/IOS-023-ssh-hosts.md, Migration).
    var ssh: SSH?
    /// Whether the host is Demo Mode's: a Mac that answers on the phone,
    /// which the hosts saved never hold. Optional, as a list saved before
    /// Demo Mode must still decode.
    var demo: Bool?
    /// The LAN gateway's pairing token, from the code's #k=; nil for a
    /// code without one. It lives in the Keychain (LANTokens), never in
    /// the list saved, so CodingKeys leaves it out.
    var lanToken: String? = nil

    enum CodingKeys: String, CodingKey {
        case id, name, url, desktop, icon, command, transport, tailcat, ssh, demo
    }

    /// The token the host's requests carry: the LAN token of a host the
    /// system's network reaches by its address, and of an ssh:// host
    /// whose endpoint — named tcp:// or one discovery found — the LAN
    /// gateway asks for as a pairing token (docs/IOS-024-ssh-tcp.md);
    /// none for a tailcat, and an ssh:// host on a Unix socket simply
    /// never has one — SSH is the admission (docs/IOS-023-ssh-hosts.md).
    var auth: String? { sendsToken ? lanToken : nil }

    /// Whether the host's requests carry its LAN token (auth), and so
    /// whether the store reads one from the Keychain: not a tailcat or
    /// the demo host, and not an ssh:// host that names a socket.
    var sendsToken: Bool { tailcat == nil && demo != true && ssh?.socket == nil }

    enum Transport: String, Codable {
        /// The phone's own network, or the Tailscale app's VPN.
        case system
        /// The built-in Tailscale's proxy (docs/IOS-001-tailnet.md).
        case tailnet
        /// The engine's tailcat client, through the same proxy
        /// (docs/IOS-002-tailcat.md).
        case tailcat
        /// The engine's SSH client, through the same proxy
        /// (docs/IOS-023-ssh-hosts.md). reach(_:) derives it from a
        /// host's ssh member; it is never written to the list saved.
        case ssh
    }

    /// A GoRex machine as its Rex Go code names it: its tailcat address, a
    /// secret, and its name.
    struct Tailcat: Codable, Hashable {
        var address: String
        var machine: String
    }

    /// An ssh:// host as its address names it: the login, the port, the
    /// remote socket if the address gave one, and the host key
    /// fingerprint trusted on first connect (docs/IOS-023-ssh-hosts.md).
    struct SSH: Codable, Hashable {
        var user: String
        var host: String
        var port: Int
        var socket: String?
        /// A tcp:// endpoint, host:port, the channel forwards to instead
        /// of the socket; never with one (docs/IOS-024-ssh-tcp.md).
        var tcp: String?
        var hostKey: String?
        /// Specific local SSH key from SSHKeyStore; nil means Automatic
        /// (try default keys in order, docs/IOS-026-ssh-keys.md).
        var keyID: UUID?

        /// Whether a keyboard-interactive prompt asks for a one-time code,
        /// in any case ("OTP:", "Token:", "2FA Code"), for the secret
        /// card's OTP AutoFill, as rootshell's secret kinds classify it.
        static func asksOneTimeCode(_ prompt: String) -> Bool {
            prompt.range(of: "code|otp|verification|2fa|token|one-time", options: [.regularExpression, .caseInsensitive]) != nil
        }

        /// Whether a socket path is absolute, as an ssh:// socket must be.
        static func validSocket(_ path: String) -> Bool { path.hasPrefix("/") }

        /// Whether a tcp:// endpoint is host:port, as a direct-tcpip
        /// channel names it and the engine's tcpAddr (Go's
        /// net.SplitHostPort) reads it: a bracketed IPv6 or a host, one
        /// colon, and a port of 1 to 65535; no bracket inside the host.
        static func validTCP(_ endpoint: String) -> Bool {
            let host: Substring, port: Substring
            if endpoint.hasPrefix("[") {
                guard let close = endpoint.firstIndex(of: "]") else { return false }
                host = endpoint[endpoint.index(after: endpoint.startIndex)..<close]
                let after = endpoint[endpoint.index(after: close)...]
                guard after.hasPrefix(":") else { return false }
                port = after.dropFirst()
            } else {
                guard endpoint.filter({ $0 == ":" }).count == 1, let colon = endpoint.firstIndex(of: ":") else { return false }
                host = endpoint[..<colon]
                port = endpoint[endpoint.index(after: colon)...]
            }
            return !host.isEmpty && !host.contains("@") && !host.contains("[") && !host.contains("]")
                && validPort(port) != nil
        }

        /// A port as Go's strconv reads one: ASCII digits only — no sign,
        /// no space — from 1 to 65535; nil for anything else.
        static func validPort<S: StringProtocol>(_ s: S) -> Int? {
            guard !s.isEmpty, s.allSatisfy({ $0.isASCII && $0.isNumber }),
                  let n = Int(s), (1...65535).contains(n) else { return nil }
            return n
        }
    }
}

/// The built-in Tailscale's SOCKS5 proxy on loopback, as one run of the
/// engine uses it: user name "tsnet" and a password of its own. The
/// proxy lasts until iOS reclaims its listener in a suspension, when the
/// engine reads a new one (TailnetEngine.resume); its tailnet connections
/// end with the run, so another run is another value, even on the same
/// port.
struct LoopbackProxy: Equatable {
    let port: Int
    let password: String
    let run: Int

    /// A session whose connections go through the proxy, which resolves
    /// the hosts' names on the tailnet itself.
    func session() -> URLSession {
        let c = URLSessionConfiguration.default
        var p = ProxyConfiguration(socksv5Proxy: .hostPort(host: "127.0.0.1", port: NWEndpoint.Port(integerLiteral: UInt16(port))))
        p.applyCredential(username: "tsnet", password: password)
        c.proxyConfigurations = [p]
        return URLSession(configuration: c)
    }
}

extension HostConfig {
    /// The icons a host can take, as Rex offers them.
    static let icons: [(name: LocalizedStringKey, symbol: String)] = [
        ("Globe", "globe"),
        ("Server", "server.rack"),
        ("Cloud", "cloud"),
        ("MacBook", "laptopcomputer"),
        ("Mac mini", "macmini"),
        ("Mac Studio", "macstudio"),
        ("Desktop", "desktopcomputer"),
    ]

    /// The SF Symbol of the host's icon.
    var symbol: String { icon ?? (desktop ? "desktopcomputer" : "laptopcomputer") }
}

extension HostConfig {
    /// The transport of a host as entered: as switched, else the host's
    /// own while its address stays, else by its address (rule).
    static func transport(switched: Bool?, was old: HostConfig?, at url: URL, rule: @autoclosure () -> Transport?) -> Transport? {
        if let switched { return switched ? .tailnet : .system }
        if let old, old.url == url { return old.transport }
        return rule()
    }

    /// How the app reaches the host: over SSH when it has an ssh://
    /// address and over tailcat when it has a tailcat address, whether or
    /// not the built-in Tailscale is on; through the built-in Tailscale
    /// when the host is on it and it is on; else the system's way, as
    /// through the Tailscale app.
    func reach(tailnetOn: Bool) -> Transport {
        if ssh != nil { return .ssh }
        if tailcat != nil { return .tailcat }
        return transport == .tailnet && tailnetOn ? .tailnet : .system
    }

    /// The transport of a host added now: .tailnet while the built-in
    /// Tailscale is on, for a name under the tailnet's MagicDNS suffix or
    /// an address of Tailscale's, in 100.64.0.0/10 or fd7a:115c:a1e0::/48;
    /// else nil, the system's way.
    static func transport(of url: URL, tailnetOn: Bool, suffix: String?) -> Transport? {
        guard tailnetOn, let host = url.host()?.lowercased().trimmingCharacters(in: ["[", "]"]) else { return nil }
        if let s = suffix?.lowercased().trimmingCharacters(in: ["."]), !s.isEmpty,
           host.trimmingCharacters(in: ["."]).hasSuffix("." + s) { return .tailnet }
        if let a = IPv4Address(host) {
            let b = [UInt8](a.rawValue)
            return b[0] == 100 && b[1] & 0xC0 == 64 ? .tailnet : nil
        }
        if let a = IPv6Address(host) {
            return [UInt8](a.rawValue).starts(with: [0xFD, 0x7A, 0x11, 0x5C, 0xA1, 0xE0]) ? .tailnet : nil
        }
        return nil
    }
}

extension HostConfig {
    /// The host of a pairing QR code. GoRex and Rex show a plain address,
    /// http(s)://host[:port], with no path, query or user; GoRex's LAN
    /// code adds its token, http://host:port/#k=<token>. nil for anything
    /// else. The address kept has no path and no token.
    init?(pairing code: String) {
        guard var c = URLComponents(string: code.trimmingCharacters(in: .whitespacesAndNewlines)),
              let scheme = c.scheme?.lowercased(), ["http", "https"].contains(scheme),
              let host = c.host, !host.isEmpty,
              c.user == nil, c.password == nil, c.query == nil
        else { return nil }
        var token: String?
        if let f = c.fragment {
            guard f.hasPrefix("k="), Self.validToken(String(f.dropFirst(2))), ["", "/"].contains(c.path) else { return nil }
            token = String(f.dropFirst(2))
        } else if !c.path.isEmpty {
            return nil
        }
        c.scheme = scheme
        c.path = ""
        c.fragment = nil
        guard let url = c.url else { return nil }
        self.init(name: Self.name(host), url: url, lanToken: token)
    }

    /// Whether a LAN token reads as the gateway's: base64url, no padding.
    static func validToken(_ t: String) -> Bool {
        t.count <= 256 && t.wholeMatch(of: /[A-Za-z0-9_-]+/) != nil
    }

    /// The host of a Rex Go code, rexgo://tailcat?a=<address>&n=<machine>,
    /// as GoRex's Rex Go QR… shows it; nil for anything else. The engine
    /// checks the address in full as it pairs.
    init?(tailcat code: String) {
        guard let c = URLComponents(string: code.trimmingCharacters(in: .whitespacesAndNewlines)),
              c.scheme?.lowercased() == "rexgo", c.host?.lowercased() == "tailcat", c.path.isEmpty,
              c.user == nil, c.password == nil, c.port == nil, c.fragment == nil,
              let a = c.queryItems?.first(where: { $0.name == "a" })?.value,
              a.wholeMatch(of: /tc[A-Za-z0-9_-]+/) != nil
        else { return nil }
        let n = c.queryItems?.first { $0.name == "n" }?.value?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let id = UUID()
        self.init(id: id, name: n.isEmpty ? "GoRex" : n, url: Self.tailcatURL(id), tailcat: Tailcat(address: a, machine: n))
    }

    /// Whether TailcatPairSheet should remove an unapproved host when closing
    /// or timing out: never for an already-synced host being re-approved
    /// (docs/IOS-039-icloud-hosts-sync.md).
    static func shouldRemoveUnapprovedHost(reapprove: Bool, kept: Bool, online: Bool) -> Bool {
        !reapprove && !kept && !online
    }

    /// Matches the server's "allowed there already" response so pre-allowed
    /// devices succeed instead of failing.
    static func isAlreadyAllowed(_ error: Error) -> Bool {
        error.localizedDescription.localizedCaseInsensitiveContains("allowed there already")
    }

    /// Formats the remaining pairing window time as m:ss, clamped at 0:00.
    static func remainingPairingText(until deadline: Date, now: Date = .now) -> String {
        let secs = max(0, Int(deadline.timeIntervalSince(now).rounded()))
        return String(format: "%d:%02d", secs / 60, secs % 60)
    }

    /// The host of an ssh:// address,
    /// ssh://user@host[:port][/socket|/tcp://host:port][#k=token]
    /// (docs/IOS-023-ssh-hosts.md, The address; docs/IOS-024-ssh-tcp.md);
    /// nil for anything else. Its URL names it to the engine's proxy,
    /// <id>.ssh.invalid, as a tailcat host's does; its name is the login
    /// as typed.
    init?(ssh address: String) {
        let (s, t, _) = Self.sshParts(of: address)
        guard let s else { return nil }
        let id = UUID()
        self.init(id: id, name: "\(s.user)@\(s.host)", url: Self.sshURL(id), ssh: s, lanToken: t)
    }

    /// The SSH of an ssh:// address, its #k= token, or why it is refused:
    /// a space, a query or a fragment that is not a token's, no user, a
    /// password, no host, a bad port, a relative socket, a bad tcp://
    /// endpoint or a socket beside one; (nil, nil, nil) for an address
    /// that is not ssh://.
    static func sshParts(of address: String) -> (ssh: SSH?, token: String?, refusal: String?) {
        let s = address.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let r = s.range(of: "://"), s[..<r.lowerBound].lowercased() == "ssh" else { return (nil, nil, nil) }
        var body = s[r.upperBound...]
        // The #k= is the endpoint's pairing token, as a LAN code's: it
        // goes to the Keychain and never to the wire or the list saved.
        var token: String?
        if let hash = body.firstIndex(of: "#") {
            let f = body[body.index(after: hash)...]
            body = body[..<hash]
            guard f.hasPrefix("k="), Self.validToken(String(f.dropFirst(2))) else {
                return (nil, nil, Self.sshBadKey)
            }
            token = String(f.dropFirst(2))
        }
        guard body.rangeOfCharacter(from: .whitespacesAndNewlines) == nil,
              body.rangeOfCharacter(from: .controlCharacters) == nil,
              !body.contains("?") else {
            return (nil, nil, String(localized: "An ssh:// address has no spaces or query."))
        }
        let slash = body.firstIndex(of: "/")
        let authority = body[..<(slash ?? body.endIndex)]
        let path = slash.map { String(body[$0...]) } ?? ""
        guard let at = authority.firstIndex(of: "@") else {
            return (nil, nil, Self.sshNeedsUser)
        }
        let userinfo = authority[..<at]
        let hostport = authority[authority.index(after: at)...]
        guard !userinfo.isEmpty else { return (nil, nil, Self.sshNeedsUser) }
        guard !userinfo.contains(":") else {
            return (nil, nil, String(localized: "ssh:// addresses don't take a password."))
        }
        let user = String(userinfo).removingPercentEncoding ?? String(userinfo)
        guard !user.isEmpty else { return (nil, nil, Self.sshNeedsUser) }
        var hostPart = hostport, portText: Substring?
        if hostport.hasPrefix("[") {
            guard let close = hostport.firstIndex(of: "]") else { return (nil, nil, Self.sshNeedsHost) }
            hostPart = hostport[...close]
            let after = hostport[hostport.index(after: close)...]
            if !after.isEmpty {
                guard after.hasPrefix(":") else { return (nil, nil, Self.sshBadPort) }
                portText = after.dropFirst()
            }
        } else if hostport.filter({ $0 == ":" }).count == 1, let colon = hostport.firstIndex(of: ":") {
            hostPart = hostport[..<colon]
            portText = hostport[hostport.index(after: colon)...]
        }
        var host = String(hostPart)
        if host.hasPrefix("[") { host = String(host.dropFirst().dropLast()) }
        guard !host.isEmpty, !host.contains("@") else { return (nil, nil, Self.sshNeedsHost) }
        var port = 22
        if let p = portText {
            guard let n = SSH.validPort(p) else { return (nil, nil, Self.sshBadPort) }
            port = n
        }
        var socket: String?, tcp: String?
        if !path.isEmpty && path != "/" {
            let decoded = path.removingPercentEncoding ?? path
            if decoded.hasPrefix("/tcp://") {
                // A tcp:// endpoint names host:port; a path after it
                // would be a socket too, which it never takes
                // (docs/IOS-024-ssh-tcp.md).
                let ep = decoded.dropFirst("/tcp://".count)
                guard !ep.contains("/") else { return (nil, nil, Self.sshTCPAndSocket) }
                guard SSH.validTCP(String(ep)) else { return (nil, nil, Self.sshBadTCP) }
                tcp = String(ep)
            } else {
                guard SSH.validSocket(decoded) else { return (nil, nil, Self.sshBadSocket) }
                socket = decoded
            }
        }
        return (SSH(user: user, host: host, port: port, socket: socket, tcp: tcp), token, nil)
    }

    /// The SSH record the Add Host form's fields name, read by the
    /// grammar of an ssh:// address (sshParts), so that the fields take
    /// no value the address refuses; nil while they don't read as one.
    /// The user and the endpoint go in percent-encoded, as an address
    /// spells them: a Windows login such as alice@example.com and a
    /// socket path with a space are the address's too. An empty port is
    /// 22. The endpoint is empty, a socket's absolute path, or a tcp://
    /// endpoint's host:port, its tcp:// optional. A host with a colon is
    /// an IPv6 address, with or without brackets.
    static func ssh(user: String, host: String, port: String, endpoint: String) -> SSH? {
        let user = user.trimmingCharacters(in: .whitespaces)
        var host = host.trimmingCharacters(in: .whitespaces)
        if host.hasPrefix("["), host.hasSuffix("]") { host = String(host.dropFirst().dropLast()) }
        let port = port.trimmingCharacters(in: .whitespaces)
        let ep = endpoint.trimmingCharacters(in: .whitespaces)
        let path = ep.isEmpty || ep.hasPrefix("/") ? ep : "/tcp://" + (ep.hasPrefix("tcp://") ? String(ep.dropFirst(6)) : ep)
        guard user.rangeOfCharacter(from: .controlCharacters) == nil, !host.contains("#"),
              !host.contains(":") || IPv6Address(host) != nil,
              let u = user.addingPercentEncoding(withAllowedCharacters: .urlUserAllowed),
              let p = path.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed)
        else { return nil }
        let authority = host.contains(":") ? "[\(host)]" : host
        let address = "ssh://\(u)@\(authority):\(port.isEmpty ? "22" : port)\(p)"
        guard let s = sshParts(of: address).ssh, s.user == user, s.host == host else { return nil }
        return s
    }

    /// The refusals of sshParts, once for the two callers.
    private static var sshNeedsUser: String {
        String(localized: "An ssh:// address needs the user to log in as, like ssh://alice@alice-laptop.")
    }
    private static var sshNeedsHost: String {
        String(localized: "An ssh:// address needs a host, like ssh://alice@alice-laptop.")
    }
    private static var sshBadPort: String {
        String(localized: "The port of an ssh:// address is a number from 1 to 65535.")
    }
    private static var sshBadSocket: String {
        String(localized: "An ssh:// socket is an absolute path, like /run/rex/server.sock.")
    }
    private static var sshBadTCP: String {
        String(localized: "A tcp:// endpoint of an ssh:// address is host:port, like tcp://127.0.0.1:7297.")
    }
    private static var sshTCPAndSocket: String {
        String(localized: "An ssh:// address takes a socket or a tcp:// endpoint, not both.")
    }
    private static var sshBadKey: String {
        String(localized: "An ssh:// address takes its pairing token as #k=<token>.")
    }

    /// Why a typed address is refused, when it names a scheme other than
    /// http(s); nil for a bare host[:port], which reads as http, and for
    /// any other fault. An ssh:// address names its own fault, or none
    /// (docs/IOS-023-ssh-hosts.md).
    static func refusal(of address: String) -> String? {
        guard let r = address.range(of: "://") else { return nil }
        let scheme = address[..<r.lowerBound].trimmingCharacters(in: .whitespaces).lowercased()
        if ["", "http", "https"].contains(scheme) { return nil }
        if scheme == "ssh" {
            return sshParts(of: address).refusal
        }
        return String(localized: "Unsupported address. Enter an http:// or https:// address, like http://192.168.1.2:7297.")
    }

    /// Where the engine's proxy reaches a tailcat host: Rex's API port at
    /// <id>.tailcat.invalid, a name that resolves nowhere else.
    static func tailcatURL(_ id: UUID) -> URL {
        URL(string: "http://\(tailcatID(id)).tailcat.invalid:7297")!
    }

    /// Where the engine's proxy reaches an ssh:// host: at
    /// <id>.ssh.invalid, a name that resolves nowhere else.
    static func sshURL(_ id: UUID) -> URL {
        URL(string: "http://\(tailcatID(id)).ssh.invalid")!
    }

    /// The host's name to the engine (SetTailcatHosts), a DNS label.
    static func tailcatID(_ id: UUID) -> String { id.uuidString.lowercased() }

    /// A host's name by its address, as Rex's API tells no machine name: an
    /// IP address as is, else the first label of the DNS name, less the
    /// "-gorex" that GoRex's built-in Tailscale adds.
    static func name(_ host: String) -> String {
        let h = host.trimmingCharacters(in: ["[", "]"])
        if IPv4Address(h) != nil || IPv6Address(h) != nil { return h }
        let label = h.split(separator: ".").first.map(String.init) ?? h
        return label.hasSuffix("-gorex") && label.count > 6 ? String(label.dropLast(6)) : label
    }

    /// Splits a command shell-style: white space separates words, quotes
    /// group them, and a backslash outside single quotes takes the next
    /// character as is.
    static func argv(_ command: String) -> [String] {
        var words: [String] = [], word = "", inWord = false, quote: Character?, escaped = false
        for ch in command {
            if escaped {
                word.append(ch); escaped = false
            } else if ch == "\\" && quote != "'" {
                escaped = true; inWord = true
            } else if let q = quote {
                if ch == q { quote = nil } else { word.append(ch) }
            } else if ch == "\"" || ch == "'" {
                quote = ch; inWord = true
            } else if ch.isWhitespace {
                if inWord { words.append(word); word = ""; inWord = false }
            } else {
                word.append(ch); inWord = true
            }
        }
        if inWord { words.append(word) }
        return words
    }
}

/// One host's control connection and what it shows: its sessions, their
/// windows, and each window's title and program.
@Observable
final class Host: Identifiable {
    enum Status: Equatable {
        case connecting
        case online
        case offline(String)
    }

    struct Session: Identifiable {
        let id: String
        var label: String
        var view: SessionView?
        /// Its project, as the server reports it; nil for a session of no
        /// project, and on a host of before projects.
        var project: SessionView.Project?
    }

    /// A record a program in a terminal reported (OSC 7501), as
    /// program_status_changed and com.superlogical.terminal.program_status
    /// give it: its state is idle, working, blocked, done or error.
    struct ProgramStatus: Equatable {
        let id: String
        var state: String
        var kind: String?
        var progress: Int?
        var app: String?
        var title: String?
        var msg: String?
        /// The last message the record carried, kept when a later report
        /// carries none.
        var lastMsg: String?
        /// When it last changed; nil when the server doesn't say.
        var updated: Date?

        init?(json: Any) {
            guard let j = json as? [String: Any], let state = j["state"] as? String else { return nil }
            func text(_ k: String) -> String? { (j[k] as? String).flatMap { $0.isEmpty ? nil : $0 } }
            id = j["id"] as? String ?? ""
            self.state = state
            kind = text("kind")
            progress = j["progress"] as? Int
            app = text("effective_app") ?? text("app")
            title = text("title")
            msg = text("msg")
            lastMsg = text("last_msg")
            updated = Self.time(j["updated_at"])
        }

        /// A record Demo Mode shows; the server's arrive as JSON.
        init(id: String, state: String, kind: String? = nil, progress: Int? = nil, app: String? = nil,
             title: String? = nil, msg: String? = nil, lastMsg: String? = nil, updated: Date? = nil) {
            self.id = id
            self.state = state
            self.kind = kind
            self.progress = progress
            self.app = app
            self.title = title
            self.msg = msg
            self.lastMsg = lastMsg
            self.updated = updated
        }

        /// A time as the server writes updated_at and seen_at, in whole
        /// seconds; nil for none, and for Go's zero time.
        static func time(_ v: Any?) -> Date? {
            (v as? String).flatMap { try? Date($0, strategy: .iso8601) }.flatMap { $0.timeIntervalSince1970 > 0 ? $0 : nil }
        }

        /// How much the record needs the user, as the desktop orders them.
        var rank: Int { ["idle": 1, "working": 2, "done": 3, "error": 4, "blocked": 5][state] ?? 0 }
    }

    /// Called when a program turns blocked, as it waits for the user: the
    /// host, the session, the block and the record. A host that pushes
    /// (its gorex.push.register answered) alerts by push instead, while
    /// the phone has Live Activities on, so blocked is not called for it
    /// and the local notification does not post twice
    /// (docs/NET-003-push-relay.md).
    static var blocked: ((Host, String, String, ProgramStatus) -> Void)?
    /// Whether a block of the host is on screen, where the user sees its
    /// records as they come.
    static var shown: ((Host, String) -> Bool)?

    var config: HostConfig
    var id: UUID { config.id }
    /// Whether the host is Demo Mode's, which runs on the phone.
    var isDemo: Bool { config.demo == true }
    private(set) var status = Status.connecting
    /// True when this tailcat host was synced from another device and has not
    /// yet connected on this device, or when the server explicitly refused this
    /// device's key (docs/IOS-039-icloud-hosts-sync.md).
    var needsTailcatApproval = false
    /// Called when the host reaches `.online` so HostStore records approval on
    /// this device.
    var onOnline: (() -> Void)?

    /// Whether this offline tailcat host has a synced address and can open
    /// one-tap re-approval from the menu without scanning a QR code.
    var canReapproveTailcat: Bool {
        guard let addr = config.tailcat?.address, !addr.isEmpty else { return false }
        if case .offline = status { return true }
        return false
    }

    /// Whether the host row/section should prominently display Needs Approval
    /// and an inline Approve button.
    var showsNeedsApproval: Bool {
        canReapproveTailcat && needsTailcatApproval
    }
    /// The question an action of this host asks now, which the app shows
    /// and answers (docs/MOD-005-client-prompts.md); nil for none.
    private(set) var prompt: Prompt?
    /// The perform calls this host asked the app to do, each answered once
    /// (docs/IOS-036-url-open.md).
    @ObservationIgnored let perform = PerformCalls()
    private(set) var sessions: [Session] = []
    /// What each block shows, by block. The dictionary changes only as
    /// blocks come; a block's own changes redraw only the views that read
    /// that block, as titles spin many times a second.
    private(set) var blocks: [String: Block] = [:]

    @Observable
    final class Block {
        /// Its terminal's title and foreground program.
        var title: String?
        var program: String?
        /// What its programs reported.
        var statuses: [ProgramStatus]?
        /// CLI or delegated agent ownership (`agentActor` from #1281).
        var agentActor: AgentActor?
        /// Whether the session holds an active scheduled/loop task label (MOD-028).
        var scheduled = false
        /// Whether the block's child process has exited.
        var exited = false
        /// Latched when the user types or uploads in this pane locally, so
        /// stale server polls cannot re-light the highlight until newer CLI input arrives.
        var agentCleared = false
        var agentClearedAt: Date?
        /// Set on local human takeover so VoiceOver can announce the takeover edge.
        var tookOverLocally = false
        /// When the latest done or error record a client showed the user
        /// was updated: those till then were seen. The server keeps
        /// it for every client (seen_at, gorex.see_block); against one
        /// without it, only this app knows, till it quits.
        var seen: Date?

        /// Takes the server's seen_at, which only moves forward.
        func raiseSeen(_ t: Date?) {
            if let t, t > seen ?? .distantPast { seen = t }
        }

        /// Clears the block's agent highlight immediately on the UI thread when
        /// the user types, pastes, uploads, or answers in this pane.
        func clearAgentLocal() {
            if agentActor?.active == true {
                tookOverLocally = true
            }
            agentCleared = true
            agentClearedAt = agentActor?.lastCliInputAt
            if var cur = agentActor {
                cur.active = false
                if cur.tookOverAt == nil {
                    cur.tookOverAt = .now
                }
                agentActor = cur
            }
        }

        /// Reconciles a server `AgentActor` update against any local human-takeover latch.
        func applyAgentActor(_ incoming: AgentActor) {
            if !incoming.active || incoming.tookOverAt != nil {
                agentCleared = false
                agentActor = incoming
                return
            }
            if agentCleared {
                if let incAt = incoming.lastCliInputAt, incAt > (agentClearedAt ?? .distantPast) {
                    agentCleared = false
                    tookOverLocally = false
                    agentActor = incoming
                } else {
                    var suppressed = incoming
                    suppressed.active = false
                    if suppressed.tookOverAt == nil {
                        suppressed.tookOverAt = agentActor?.tookOverAt ?? .now
                    }
                    agentActor = suppressed
                }
                return
            }
            agentActor = incoming
        }
    }

    /// The welcome's feature of a server that keeps when a block's status
    /// was seen (gorex.see_block, docs/REF-005-rex-api.md).
    static let seeFeature = "gorex.see_block"

    /// The welcome's feature of a server that keeps projects; at version
    /// 2, as folders on the host in spaces (docs/MOD-002-projects.md, Rex API).
    static let projectsFeature = "gorex.projects"

    /// The welcome's feature of a server that lists its directories
    /// (`gorex.dir.list`).
    static let dirListFeature = "gorex.dir_list"

    /// The welcome's feature of a server that detects installed agent CLIs
    /// (`gorex.agents.list`, docs/MOD-010-agent-launchers.md).
    static let agentsFeature = "gorex.agents"

    /// An installed agent CLI reported by the host (`gorex.agents.list`).
    struct Agent: Equatable, Identifiable {
        var id: String
        var name: String
        var command: [String]

        static func parse(_ payload: [String: Any]) -> [Agent] {
            let list = payload["agents"] as? [[String: Any]] ?? []
            return list.compactMap { item in
                guard let id = item["id"] as? String, !id.isEmpty,
                      let cmd = item["command"] as? [String], !cmd.isEmpty else { return nil }
                let name = item["name"] as? String ?? Program.of(id).name
                return Agent(id: id, name: name, command: cmd)
            }
        }
    }

    /// Installed known agent CLIs on this host, in display order; empty
    /// when none are installed or the server lacks `gorex.agents`.
    private(set) var agents: [Agent] = []

    /// The most pinned agent CLIs a project's New Tab row shows as glyph
    /// buttons; its menu lists the remaining installed ones
    /// (docs/MOD-010-agent-launchers.md).
    static let launcherGlyphCap = 3

    /// The installed agent CLIs a project's pinned launchers keep, in
    /// display order; nil pins all of them, an empty list pins none.
    static func pinnedAgents(_ launchers: [String]?, of agents: [Agent]) -> [Agent] {
        guard let launchers else { return agents }
        let allowed = Set(launchers)
        return agents.filter { allowed.contains($0.id) }
    }

    /// The pinned agent CLIs a New Tab row shows as glyph buttons: the
    /// first launcherGlyphCap of them.
    static func launcherGlyphs(_ launchers: [String]?, of agents: [Agent]) -> [Agent] {
        Array(pinnedAgents(launchers, of: agents).prefix(launcherGlyphCap))
    }

    /// The installed agent CLIs a New Tab row's ▾ menu lists: those not
    /// already shown as glyph buttons on the row, in display order
    /// (docs/MOD-010-agent-launchers.md).
    static func launcherMenuAgents(_ launchers: [String]?, of agents: [Agent]) -> [Agent] {
        let shown = Set(launcherGlyphs(launchers, of: agents).map(\.id))
        return agents.filter { !shown.contains($0.id) }
    }

    /// The welcome's feature of a connection that reached the host on its
    /// own network, so a browser on the phone reaches a relay it opens for
    /// a pane's loopback port (`gorex.port_relay`, docs/IOS-014).
    static let portRelayFeature = "gorex.port_relay"

    /// The welcome's feature of a server that pushes the Live Activity's
    /// updates through the push relay (`gorex.push.register`,
    /// docs/NET-003-push-relay.md).
    static let pushFeature = "gorex.push"

    private(set) var control: ControlConnection?

    /// Whether this connection reached the host on its own network, so a
    /// relay's address opens in the phone's browser; a connection through
    /// GoRex's relay gets no such address.
    var canRelayPorts: Bool {
        !isDemo && status == .online && (control?.features.contains(Self.portRelayFeature) ?? false)
    }

    /// Developer Mode telemetry: when the current connect/reconnect cycle began,
    /// how long the last successful connect took, the latest WebSocket ping RTT,
    /// and whether a retry loop is active.
    enum DevStatus: Equatable {
        case ready
        case reconnecting
        case connecting
        case offline
    }
    private(set) var reconnectSince: Date?
    private(set) var connectDurationMs: Int?
    private(set) var pingMs: Int?
    private(set) var isRetrying = false

    var devStatus: DevStatus {
        if status == .online { return .ready }
        if isRetrying { return .reconnecting }
        if status == .connecting { return .connecting }
        return .offline
    }

    @ObservationIgnored private var gate = EventGate()
    @ObservationIgnored private var token: String?
    @ObservationIgnored private var retry: Task<Void, Never>?
    /// Connections that failed in a row, for the wait before the next.
    @ObservationIgnored private var attempts = 0
    /// Those waiting for the host to be online.
    @ObservationIgnored private var waiters: [(id: UUID, continuation: CheckedContinuation<ControlConnection, Error>)] = []
    /// Those waiting for the host to be online, for tests.
    var waitingCount: Int { waiters.count }
    /// The reads of blocks' titles, programs and statuses: a few at a time
    /// on the control connection, so that a reconnect's reads leave room
    /// for the calls of the moment, as opening a terminal.
    let describes = BoundedTasks(limit: 4)
    @ObservationIgnored private var refreshing: Set<String> = []
    /// Sessions whose read titles, programs and records are being read
    /// again, as after a reconnect.
    @ObservationIgnored private var reread: Set<String> = []
    @ObservationIgnored private var wanted: [String: Int] = [:]
    @ObservationIgnored private var stopped = false
    /// The built-in Tailscale's proxy of the moment; nil while it isn't
    /// running. The app sets it.
    static var tailnetProxy: () -> LoopbackProxy? = { nil }
    /// The proxy the tailcat hosts go through, the same one whether or not
    /// the built-in Tailscale runs; nil when there is none. The app sets it.
    static var tailcatProxy: () -> LoopbackProxy? = { nil }
    /// The proxy the ssh:// hosts go through, gated on local SSH keys being
    /// synced to the engine; defaults to tailcatProxy for tests. The app sets it.
    static var sshProxy: () -> LoopbackProxy? = { tailcatProxy() }
    /// Tells the engine the hosts, as their list changes, for it to reach
    /// those with a tailcat address. The app sets it.
    static var tailcatHosts: ([HostConfig]) -> Void = { _ in }
    /// Introduces this device's tailcat key over built-in Tailscale for a
    /// synced tailcat host; returns true when the matching server admitted it.
    static var tailcatIntroduce: (String) async -> Bool = { _ in false }
    /// Tells the engine the hosts, as their list changes, for it to reach
    /// those with an ssh:// address. The app sets it.
    static var sshHosts: ([HostConfig]) -> Void = { _ in }
    /// Pulls the LAN pairing token the engine learned over SSH for an
    /// ssh-tcp host into the Keychain and the host's config, so its next
    /// connect sends it; a no-op while the engine knows none
    /// (docs/IOS-024-ssh-tcp.md). The app sets it.
    static var sshHostToken: (UUID) -> Void = { _ in }
    /// Makes the engine forget the LAN pairing token it learned for an
    /// ssh host, so that its next dial reads the gateway's token again,
    /// as after gorex rexapi lan token rotate (docs/IOS-024-ssh-tcp.md).
    /// The app sets it.
    static var sshForgetHostToken: (UUID) -> Void = { _ in }
    /// Tells the engine a dial through its proxy failed, so that it reads
    /// the proxy again at once rather than at the next resume: iOS may
    /// have taken the listener in a suspension no resume has seen. The
    /// app sets it.
    static var proxyFailed: () -> Void = {}
    /// Waits for an in-flight foreground transport reset before resuming a
    /// terminal stream, so it does not race TailnetResetSockets and fall back
    /// to a fresh open. The app sets it.
    static var awaitResume: (HostConfig.Transport) async -> Void = { _ in }
    /// The coordinator of the activities' push tokens (PushTokens,
    /// docs/NET-003-push-relay.md); a test's stands in.
    static var pushTokens: () -> PushTokens = { PushTokens.shared }
    /// Whether the phone has Live Activities on, as gorex.push.register
    /// reports (registerPush); a test's stands in.
    static var liveActivitiesOn: () -> Bool = { TerminalLive.isEnabled && ActivityAuthorizationInfo().areActivitiesEnabled }
    /// Re-checks what the Live Activity of a host shows, so a seen
    /// report that could not go while the host was offline goes now
    /// (gorex.push.seen, TerminalLive.reportSeen). The app sets it.
    static var activitySeen: @MainActor (UUID) -> Void = { _ in }
    /// The terminal on screen the host's pushes are for, registered with
    /// it (pushTarget); nil while no terminal shows.
    @ObservationIgnored private(set) var pushTarget: (session: String, block: String)?
    @ObservationIgnored private var proxySession: (proxy: LoopbackProxy, session: URLSession)?
    /// Whether the LAN token of a refused ssh host is being read again,
    /// once, until the host is online or settles.
    @ObservationIgnored private var tokenRelearned = false
    /// Sessions attached on the current control connection (via
    /// `session.bootstrap`'s selected session or a completed `session.attach`).
    @ObservationIgnored private var attachedSessions: Set<String> = []
    /// In-flight `session.attach` tasks on the current control connection,
    /// keyed by session ID, so concurrent callers share one RPC.
    @ObservationIgnored private var attaching: [String: Task<Void, Error>] = [:]

    init(_ config: HostConfig) {
        self.config = config
        perform.send = { [weak self] callID, reply in self?.sendPerform(callID, reply) }
    }

    /// Whether the host's connections go through the built-in Tailscale.
    var viaTailnet: Bool { config.reach(tailnetOn: TailnetSettings.isOn) == .tailnet }

    /// The session the host's connections go through: the system's, or
    /// one through the engine's proxy of the moment, made anew for each
    /// run of the built-in Tailscale and each new proxy.
    func session() throws -> URLSession {
        let p: LoopbackProxy
        switch config.reach(tailnetOn: TailnetSettings.isOn) {
        case .system:
            return .shared
        case .tailnet:
            guard let t = Self.tailnetProxy() else {
                throw RexError(code: "offline", message: String(localized: "Tailscale is not running"))
            }
            p = t
        case .tailcat:
            if config.tailcat?.address.isEmpty == true {
                throw RexError(code: "offline", message: String(localized: "Turn on iCloud Keychain or scan the QR code again"))
            }
            guard let t = Self.tailcatProxy() else {
                throw RexError(code: "offline", message: String(localized: "Rex Go's connection to GoRex is not ready"))
            }
            p = t
        case .ssh:
            // The same SOCKS proxy the tailcat hosts use, gated on SSH
            // keys being synced to the engine so a cold start with a
            // locked Keychain retries instead of prompting for a password.
            guard let t = Self.sshProxy() else {
                throw RexError(code: "offline", message: String(localized: "Rex Go's SSH connection is not ready"))
            }
            p = t
        }
        if let s = proxySession, s.proxy == p { return s.session }
        proxySession?.session.invalidateAndCancel()
        let s = p.session()
        proxySession = (p, s)
        return s
    }

    /// Connects, unless connected or connecting. Tried again after a
    /// failure, the host stays offline until it is online.
    func connect(again: Bool = false) {
        guard control == nil, !stopped else { return }
        if isDemo {
            // Nothing to reach: the demo host's windows and statuses live
            // on the phone. Connecting again, as the app comes back to the
            // foreground, keeps what the user has done since.
            retry?.cancel()
            if sessions.isEmpty { becomeDemo() }
            if agents.isEmpty { agents = Demo.agents }
            status = .online
            reconnectSince = nil
            isRetrying = false
            return
        }
        retry?.cancel()
        if reconnectSince == nil {
            reconnectSince = .now
        }
        if !again {
            attempts = 0
            isRetrying = false
            status = .connecting
        } else {
            isRetrying = true
        }
        let name = "control \(config.url.host() ?? "")"
        let session: URLSession
        do {
            session = try self.session()
        } catch {
            ConnectionLog.note("\(name): \(error.diagnosis)")
            status = .offline(error.localizedDescription)
            scheduleRetry(reason: error.localizedDescription)
            return
        }
        let sent = config.lanToken
        let c = ControlConnection(base: config.url, auth: config.auth, session: session)
        control = c
        attachedSessions.removeAll()
        attaching.values.forEach { $0.cancel() }
        attaching.removeAll()
        describes.cancelAll()
        gate = EventGate()
        c.onPing = { [weak self, weak c] rtt in
            guard let self, c === self.control else { return }
            self.pingMs = max(0, Int(rtt / .milliseconds(1)))
        }
        c.onEvent = { [weak self, weak c] e in
            guard let self, c === self.control else { return }
            for e in self.gate.receive(e) { self.apply(e) }
        }
        c.onClose = { [weak self, weak c] error in
            guard let self, c === self.control else { return }
            ConnectionLog.note("\(name): closed: \(error?.diagnosis ?? "by the app")\(c?.peerClose.map { ", \($0)" } ?? "")")
            self.control = nil
            self.attachedSessions.removeAll()
            self.attaching.values.forEach { $0.cancel() }
            self.attaching.removeAll()
            self.describes.cancelAll()
            self.pingMs = nil
            self.prompt = nil
            let offline = Status.offline(error?.localizedDescription ?? "")
            if self.status != offline { self.status = offline }
            // Refused, it waits for a change: the engine running again, as
            // after a sign-in, or the app back in the foreground. An ssh
            // host whose LAN token the refusal just learned is that
            // change, and dials again with it; otherwise the engine reads
            // the token again once, as after a rotate, and then it waits
            // for the user (docs/IOS-024-ssh-tcp.md).
            if let error, (error as? RexError)?.code == "refused" {
                if self.config.tailcat != nil { self.needsTailcatApproval = true }
                self.isRetrying = false
                switch Self.refusalStep(sent: sent, now: self.config.lanToken,
                                        ssh: self.config.ssh != nil && self.config.sendsToken,
                                        relearned: self.tokenRelearned) {
                case .retry:
                    self.scheduleRetry(reason: error.localizedDescription)
                case .relearn:
                    self.tokenRelearned = true
                    Self.sshForgetHostToken(self.id)
                    self.scheduleRetry(reason: error.localizedDescription)
                case .settle:
                    self.tokenRelearned = false
                    self.settle(.failure(error))
                }
            } else {
                if self.reconnectSince == nil { self.reconnectSince = .now }
                self.scheduleRetry(reason: error?.localizedDescription)
            }
        }
        let began = ContinuousClock.now
        ConnectionLog.note("\(name): opening via \(config.reach(tailnetOn: TailnetSettings.isOn).rawValue)")
        let isReconnect = token != nil
        Task {
            do {
                try await c.open(token: token)
                token = c.reconnectToken
                try await bootstrap(c, isReconnect: isReconnect)
                let elapsed = began.duration(to: .now)
                connectDurationMs = max(0, Int(elapsed / .milliseconds(1)))
                reconnectSince = nil
                isRetrying = false
                tokenRelearned = false
                needsTailcatApproval = false
                status = .online
                onOnline?()
                attempts = 0
                settle(.success(c))
                ConnectionLog.note("\(name): online, \(elapsed.ms)")
            } catch let e as RexError where e.code == "refused" && viaTailnet {
                // The gateway lets in only whom it says (docs/IOS-001-tailnet.md, Server).
                c.close(RexError(code: e.code, message: String(localized: "Refused: sign Rex Go in as the Tailscale user who signed in the GoRex machine, not with a tagged key, or turn on --allow-tailnet-members there.")))
            } catch {
                // A dial through the proxy that fails may be a listener
                // iOS took: the engine reads the proxy again at once.
                if config.reach(tailnetOn: TailnetSettings.isOn) != .system {
                    ConnectionLog.note("\(name): dial through the proxy failed")
                    Self.proxyFailed()
                }
                // An ssh host's listener may be a tcp one wanting the
                // LAN pairing token, which the engine learns over SSH;
                // kept, the next try sends it (docs/IOS-024-ssh-tcp.md).
                // A refused connect's second try reads it again.
                if config.ssh != nil, config.lanToken == nil || tokenRelearned {
                    Self.sshHostToken(id)
                }
                c.close(error)
            }
        }
    }

    /// What a refused connect does next: dial again when the host has a
    /// token the connect did not send (one the engine just learned); for
    /// an ssh host, once, make the engine read the gateway's token again
    /// and dial once more (relearn) — the token kept was refused, as
    /// after a rotate, or the engine kept none from a read before the
    /// gateway had one; else wait for the user.
    enum RefusalStep: Equatable { case retry, relearn, settle }

    static func refusalStep(sent: String?, now: String?, ssh: Bool, relearned: Bool) -> RefusalStep {
        if let now, now != sent { return .retry }
        if ssh, !relearned { return .relearn }
        return .settle
    }

    /// Disconnects for good, as when the host is removed.
    func stop() {
        stopped = true
        isRetrying = false
        reconnectSince = nil
        pingMs = nil
        retry?.cancel()
        unregisterPush()
        Self.pushTokens().drop(host: id)
        control?.close()
        attachedSessions.removeAll()
        attaching.values.forEach { $0.cancel() }
        attaching.removeAll()
        describes.cancelAll()
        proxySession?.session.invalidateAndCancel()
        proxySession = nil
        settle(.failure(CancellationError()))
    }

    /// Connects anew, as to a new address: the old connection and its
    /// client end.
    func reconnect() {
        token = nil
        control?.close()
        connect()
    }

    /// Connects anew, continuing the client, as after a suspension: the
    /// connection can look open while its path died. It goes away
    /// instead of closing, so the server keeps the client, its streams
    /// and its tickets for the reconnect; a normal close would end them
    /// at once.
    func resume() {
        control?.drop()
        connect()
    }

    /// Reconnects now, as after the app returns to the foreground.
    func reconnectIfNeeded() {
        if control == nil { connect() }
    }

    /// Connects again after a failure, waiting longer each time in a row,
    /// up to ten seconds, as long as it takes.
    private func scheduleRetry(reason: String? = nil) {
        retry?.cancel()
        attempts += 1
        isRetrying = true
        if reconnectSince == nil { reconnectSince = .now }
        if let reason, !reason.isEmpty {
            ConnectionLog.note("\(config.name) reconnecting \(attempts) (\(reason))")
        }
        let wait = Self.backoff(after: attempts)
        retry = Task {
            try? await Task.sleep(for: wait)
            if !Task.isCancelled { connect(again: true) }
        }
    }

    /// The wait before connecting again after failures in a row: a
    /// terminal's, which never gives up here.
    /// The wait before dialing a host again after failures in a row: half a
    /// second, doubling up to ten. A host is dialed again while the app runs.
    static func backoff(after failures: Int) -> Duration {
        let n = min(max(failures, 1), 6)
        return min(.milliseconds(500) * (1 << (n - 1)), .seconds(10))
    }

    /// The control connection, once the host is online: bootstrapped, so
    /// that its blocks can be opened. It waits while the host connects or
    /// is offline, and fails when the host is removed or refused.
    func online() async throws -> ControlConnection {
        // Demo Mode has no server: a caller that wants one fails rather
        // than waiting here for an answer that never comes.
        if isDemo { throw RexError(code: "offline", message: String(localized: "Demo Mode has no server.")) }
        if status == .online, let control { return control }
        if stopped { throw CancellationError() }
        // A waiter cancelled, as when its terminal closes, stops waiting
        // now rather than when the host is next online.
        let id = UUID()
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { c in
                if Task.isCancelled {
                    c.resume(throwing: CancellationError())
                } else {
                    waiters.append((id, c))
                }
            }
        } onCancel: {
            Task { @MainActor [weak self] in self?.cancelWaiter(id) }
        }
    }

    /// The control connection, once the host is online and `sessionID` is
    /// attached on it (`session.bootstrap` or `session.attach`), so calls
    /// such as `data.connect` and `session.own_block` cannot race deferred
    /// or background attaches.
    func online(attaching sessionID: String) async throws -> ControlConnection {
        let c = try await online()
        try await ensureAttached(sessionID, on: c)
        return c
    }

    /// Ensures `id` is attached on `c`, deduplicating concurrent attaches.
    private func ensureAttached(_ id: String, on c: ControlConnection) async throws {
        guard c === control else {
            throw RexError(code: "offline", message: String(localized: "Connection closed"))
        }
        if attachedSessions.contains(id) { return }
        if let pending = attaching[id] {
            try await pending.value
            return
        }
        let task = Task<Void, Error> { [weak self, weak c] in
            guard let self, let c else { throw CancellationError() }
            let raw = try await c.call("session.attach", ["session_id": id]).raw
            guard c === self.control else { return }
            self.attachedSessions.insert(id)
            if let view = try? SessionView.attached(response: raw) {
                self.setView(view)
            }
        }
        attaching[id] = task
        defer {
            if attaching[id] == task { attaching.removeValue(forKey: id) }
        }
        try await task.value
    }

    private func cancelWaiter(_ id: UUID) {
        guard let i = waiters.firstIndex(where: { $0.id == id }) else { return }
        waiters.remove(at: i).continuation.resume(throwing: CancellationError())
    }

    /// Resumes those waiting for the host to be online.
    private func settle(_ r: Result<ControlConnection, Error>) {
        let w = waiters
        waiters = []
        w.forEach { $0.continuation.resume(with: r) }
    }

    /// session.bootstrap for every session, then session.attach for those
    /// it didn't attach, so that every window can be opened. On a reconnect,
    /// background attaches and metadata lists wait briefly so the active
    /// terminal's RESUME and own_block get the pipe first.
    private func bootstrap(_ c: ControlConnection, isReconnect: Bool = false) async throws {
        var params: [String: Any] = ["event_scope": "all"]
        if let preferred = pushTarget?.session {
            params["preferred_session_id"] = preferred
        }
        let (seq, r, raw) = try await c.call("session.bootstrap", params)
        let all = (r["attach_all"] as? [String: Any])?["sessions"] as? [[String: Any]] ?? []
        sessions = all.compactMap { s in
            (s["session_id"] as? String).map { Session(id: $0, label: s["label"] as? String ?? "", project: .of(s["project"])) }
        }
        // What was read before keeps showing, as after a reconnect from
        // the background; each session's view reads it again in place.
        reread = Set(sessions.map(\.id))
        if let view = try SessionView.selected(response: raw) {
            attachedSessions.insert(view.session_id)
            setView(view)
        }
        for e in gate.open(at: seq) { apply(e) }
        registerPush()
        let deferred = { [weak self, weak c] in
            guard let self, let c, c === self.control else { return }
            for s in self.sessions where s.view == nil && !self.attachedSessions.contains(s.id) { self.attach(s.id) }
            self.listSpaces()
            self.listAgents()
        }
        if isReconnect {
            Task {
                try? await Task.sleep(for: .milliseconds(300))
                deferred()
            }
        } else {
            deferred()
        }
    }

    /// The spaces the host offers though no project of it carries one, as
    /// those of a layout of before projects, for the picker to list too
    /// (gorex.space.list); none from a host of before projects.
    private(set) var offeredSpaces: [String] = []
    /// The spaces where this host is hidden (gorex.space.list); "" is Default.
    private(set) var hiddenSpaces: [String] = []

    static let spaceVisibilityFeature = "gorex.space_visibility"

    /// Whether the connected host supports gorex.space.set_visibility.
    var hasSpaceVisibility: Bool {
        isDemo || (control?.features.contains(Self.spaceVisibilityFeature) ?? false)
    }

    /// Reads the spaces the host offers, on the connection of the moment.
    private func listSpaces() {
        guard hasProjects, !isDemo, let c = control else { return }
        Task {
            guard let r = try? await c.call("gorex.space.list").payload, c === control else { return }
            let all = r["spaces"] as? [String] ?? []
            let carried = Set(sessions.compactMap(\.project?.space))
            let offered = all.filter { !carried.contains($0) }
            if offered != offeredSpaces { offeredSpaces = offered }
            let hidden = r["hidden_spaces"] as? [String] ?? []
            if hidden != hiddenSpaces { hiddenSpaces = hidden }
        }
    }

    /// Reads the installed agent CLIs the host offers (gorex.agents.list).
    private func listAgents() {
        guard !isDemo, let c = control, c.features.contains(Self.agentsFeature) else { return }
        Task {
            guard let r = try? await c.call("gorex.agents.list").payload, c === control else { return }
            let found = Agent.parse(r)
            if found != agents { agents = found }
        }
    }

    /// The terminal on screen, as the Live Activity's pushes are for it
    /// (docs/NET-003-push-relay.md): registered with the host on each
    /// change, and again on each connect (bootstrap). nil registers with
    /// no target, as the screen closing does.
    func setPushTarget(session: String? = nil, block: String? = nil) {
        let next = session.flatMap { s in block.map { (session: s, block: $0) } }
        guard next?.session != pushTarget?.session || next?.block != pushTarget?.block else { return }
        pushTarget = next
        registerPush()
    }

    /// Re-sends gorex.push.register with the current liveActivitiesOn flag
    /// (e.g. after toggling Live Activities in Settings).
    func refreshPushRegistration() {
        registerPush()
    }

    /// Registers the device key and the terminal on screen with the host
    /// (gorex.push.register, docs/NET-003-push-relay.md): its answer — the
    /// host's push key and the relay's URL — goes to PushTokens for the
    /// activity's tokens to bind to. At feature version 2 it also sends
    /// the host's id and name as the phone knows them, so that an
    /// activity a start push begins shows and opens it right. Nothing on
    /// a demo host or a server without gorex.push, which keeps phase 1.
    private func registerPush() {
        guard !isDemo, let c = control, c.features.contains(Self.pushFeature) else { return }
        let tokens = Self.pushTokens()
        let device = tokens.deviceKey
        guard !device.isEmpty else { return }
        var args: [String: Any] = ["device": device,
                                   "live_activities": Self.liveActivitiesOn()]
        if let t = pushTarget {
            args["session_id"] = t.session
            args["block_id"] = t.block
        }
        if (c.featureVersions[Self.pushFeature] ?? 0) >= 2 {
            args["host"] = id.uuidString
            args["host_name"] = TerminalActivity.cut(config.name)
        }
        Task {
            guard let r = try? await c.call("gorex.push.register", args).payload, c === control else { return }
            guard let key = r["host"] as? String, !key.isEmpty else { return }
            let relay = (r["relay"] as? String).flatMap { URL(string: $0) } ?? PushTokens.defaultRelay
            tokens.set(host: id, target: PushTarget(key: key, relay: relay))
            // Its pushes are live: a seen report that could not go
            // while the connection was down goes now (gorex.push.seen).
            Self.activitySeen(id)
        }
    }

    /// The host is removed: the device unregisters
    /// (gorex.push.unregister, docs/NET-003-push-relay.md), sent without
    /// its answer awaited as the connection closes right after.
    private func unregisterPush() {
        guard !isDemo, let c = control, c.features.contains(Self.pushFeature) else { return }
        let device = Self.pushTokens().deviceKey
        guard !device.isEmpty else { return }
        c.tell("gorex.push.unregister", ["device": device])
    }

    /// The done or error records the Live Activity showed are seen
    /// (gorex.push.seen, docs/NET-003-push-relay.md): told of them as
    /// the app comes back to the foreground, the host stops counting
    /// them as new, on every client — as the screen's gorex.see_block
    /// does. Its answer is whether the report went: a server without
    /// gorex.push, or one not connected, is not told; one without the
    /// method answers an error nothing reads.
    @discardableResult
    func pushSeen(session: String, block: String, records: [String]) -> Bool {
        guard !isDemo, !records.isEmpty, let c = control, c.features.contains(Self.pushFeature) else { return false }
        c.tell("gorex.push.seen", ["session_id": session, "block_id": block, "record_ids": records])
        return true
    }

    /// The key this device's caches know the host by, as the pane last
    /// viewed of each tab: its ID.
    var cacheKey: String { "host:\(id.uuidString)" }

    private func attach(_ id: String) {
        guard let c = control else { return }
        Task { try? await ensureAttached(id, on: c) }
    }

    private func apply(_ e: RexEvent) {
        switch e.type {
        case "session_created":
            if let s = e.payload["session"] as? [String: Any], let id = s["session_id"] as? String,
               !sessions.contains(where: { $0.id == id }) {
                sessions.append(Session(id: id, label: s["label"] as? String ?? "", project: .of(s["project"])))
                attach(id)
            }
        case "session_destroyed":
            let id = e.payload["session_id"] as? String ?? e.sessionID
            sessions.removeAll { $0.id == id }
            if let id {
                reread.remove(id)
                attachedSessions.remove(id)
                attaching.removeValue(forKey: id)?.cancel()
            }
            prune()
        case "session_label_changed":
            if let i = sessions.firstIndex(where: { $0.id == e.sessionID }) {
                sessions[i].label = e.payload["label"] as? String ?? sessions[i].label
            }
        case "session_view_changed":
            if let id = e.sessionID, let rev = e.payload["revision"] as? Int, rev > revision(id) {
                wanted[id] = max(wanted[id] ?? 0, rev)
                refresh(id)
            }
        case "client_prompt_requested":
            prompt = Prompt.from(e.payload)
        case "client_prompt_ended":
            if let id = e.payload["call_id"] as? String, prompt?.callID == id { prompt = nil }
        case "client_perform_requested":
            guard let call = ClientPerform.from(e.payload) else { return }
            perform.begin(call.callID)
            URLOpenRunner.run(call, host: self, replies: perform)
        case "client_perform_ended":
            if let id = e.payload["call_id"] as? String { perform.end(id) }
        case "gorex.spaces_changed":
            if let all = e.payload["spaces"] as? [String] {
                let carried = Set(sessions.compactMap(\.project?.space))
                let offered = all.filter { !carried.contains($0) }
                if offered != offeredSpaces { offeredSpaces = offered }
            }
            if let hidden = e.payload["hidden_spaces"] as? [String], hidden != hiddenSpaces {
                hiddenSpaces = hidden
            }
        case "block_event":
            guard let block = e.payload["block_id"] as? String else { return }
            let eventName = e.payload["name"] as? String
            if eventName == "child_exited" {
                self.block(block).exited = true
            }
            guard let p = e.payload["payload"] as? [String: Any] else { return }
            // Observation skips a value set again unchanged.
            switch eventName {
            case "title_changed": self.block(block).title = p["title"] as? String
            case "process_changed":
                let b = self.block(block)
                b.program = Self.program(p["foreground"])
                if let act = AgentActor(json: p["agentActor"] ?? p["agent_actor"]) {
                    b.applyAgentActor(act)
                }
            case "program_status_changed":
                let b = self.block(block)
                let was = b.statuses ?? []
                let now = (p["records"] as? [Any] ?? []).compactMap(ProgramStatus.init)
                b.statuses = now
                b.scheduled = (p["scheduled"] as? Bool) ?? false
                b.raiseSeen(ProgramStatus.time(p["seen_at"]))
                if let act = AgentActor(json: p["agentActor"] ?? p["agent_actor"]) {
                    b.applyAgentActor(act)
                }
                if let s = e.sessionID, Self.shown?(self, block) == true { see(session: s, block: block) }
                for r in now where r.state == "blocked" && !was.contains(where: { $0.id == r.id && $0.state == "blocked" }) {
                    // A host that pushes alerts by push, while the phone has Live Activities on.
                    if let s = e.sessionID, Self.pushTokens().targets[id] == nil || !Self.liveActivitiesOn() {
                        Self.blocked?(self, s, block, r)
                    }
                }
            case "program_status_removed":
                let ids = p["ids"] as? [String] ?? []
                if let b = blocks[block] { b.statuses = b.statuses?.filter { !ids.contains($0.id) } }
            case "agent_actor_changed":
                if let act = AgentActor(json: p["agentActor"] ?? p["agent_actor"] ?? p) {
                    self.block(block).applyAgentActor(act)
                }
            default: break
            }
        default:
            break
        }
    }

    /// A pane's name, as the desktop names it: the label the user gave it,
    /// else its terminal's title.
    func paneTitle(_ block: String, in w: SessionView.Window) -> String? {
        w.blockName(block)
            ?? blocks[block]?.title.flatMap { $0.isEmpty ? nil : $0 }
    }

    /// A window's title, as the desktop names a tab: its name when it has
    /// one, else its focused pane's name, else its terminal's title, else
    /// its project's name, or its folder's name when it has none, else its
    /// program; never the server's "Window <ID>".
    func title(_ w: SessionView.Window) -> String {
        if let t = w.name ?? w.block.flatMap({ paneTitle($0, in: w) }) { return t }
        let session = sessions.first { $0.view?.windows?.contains { $0.window_id == w.window_id } == true }
        if let dir = session?.project?.dir, !dir.isEmpty {
            let name = session?.label ?? ""
            return name.isEmpty ? ProjectFolder.name(of: dir) : name
        }
        if let p = w.block.flatMap({ blocks[$0]?.program }), !p.isEmpty { return p }
        return String(localized: "Shell")
    }

    /// A window's title for the pane shown, as its row names it: the name
    /// the user gave the window, else that pane's name or terminal title;
    /// nil when the pane has none, for `title(_:)`'s fallbacks to run.
    func title(_ w: SessionView.Window, pane block: String) -> String? {
        w.name ?? paneTitle(block, in: w)
    }

    /// The program tile representing `w`: prefers `preferred` (or `w.block`)
    /// when it runs a non-shell program, else falls back to the first
    /// non-shell program among `w.blockIDs` so splitting a plain shell beside
    /// an agent or editor keeps its brand tile instead of reverting to the
    /// default shell icon.
    func windowProgram(_ w: SessionView.Window, preferring preferred: String? = nil) -> String? {
        let primary = preferred ?? w.block
        if let primary, let p = blocks[primary]?.program, !p.isEmpty, !Program.of(p).shell {
            return p
        }
        for b in w.blockIDs {
            if let p = blocks[b]?.program, !p.isEmpty, !Program.of(p).shell {
                return p
            }
        }
        return primary.flatMap { blocks[$0]?.program }
    }

    /// The active agent-highlight state for `block` at `now`, or nil when
    /// human-operated, taken over, exited, or (for human-created panes) past
    /// the 60 s CLI idle window.
    func agentState(for block: String, at now: Date = .now) -> AgentHighlight.State? {
        guard let b = blocks[block] else { return nil }
        return AgentHighlight.state(
            actor: b.agentActor,
            exited: b.exited,
            cleared: b.agentCleared,
            enabled: AgentHighlight.isEnabled,
            now: now
        )
    }

    /// The active agent-highlight state for a window row at `now`, preferring
    /// the window's focused block and otherwise a persistent or freshest pane.
    func windowAgentState(_ w: SessionView.Window, at now: Date = .now) -> AgentHighlight.State? {
        if let front = w.block, let st = agentState(for: front, at: now) {
            return st
        }
        var best: AgentHighlight.State?
        for id in w.blockIDs {
            if let st = agentState(for: id, at: now), best == nil || st.remaining > best!.remaining {
                best = st
            }
        }
        return best
    }

    /// Clears a block's active agent highlight locally as soon as the user
    /// types, pastes, uploads, or answers in that pane.
    func clearAgentLocal(block: String) {
        blocks[block]?.clearAgentLocal()
    }

    /// Marks a human-created `block`'s `agentActor.active` false once its 60 s
    /// CLI idle window has elapsed. Agent-created blocks (`cli` / `delegate`)
    /// stay persistent (`remaining == .infinity`) until human takeover or exit.
    func expireAgentIfNeeded(block: String, at now: Date = .now) {
        guard let b = blocks[block], b.agentActor?.active == true else { return }
        let stillActive = AgentHighlight.state(
            actor: b.agentActor,
            exited: b.exited,
            cleared: b.agentCleared,
            enabled: true,
            now: now
        ) != nil
        if !stillActive {
            b.agentActor?.active = false
        }
    }

    /// Expires any blocks in `w` whose 60 s CLI idle window has elapsed.
    func expireWindowAgentsIfNeeded(_ w: SessionView.Window, at now: Date = .now) {
        for id in w.blockIDs {
            expireAgentIfNeeded(block: id, at: now)
        }
    }

    /// The record of blocks that most needs the user, as the desktop's dot
    /// shows it: one blocked first; done and error records seen do not count.
    func status(_ blocks: [String]) -> ProgramStatus? {
        blocks.compactMap { self.blocks[$0].flatMap { ProgramStatus.mostUrgent($0.statuses ?? [], seen: $0.seen) } }.max { $0.rank < $1.rank }
    }

    /// Whether any block in `blocks` carries an active scheduled/loop task (MOD-028).
    func isScheduled(_ blocks: [String]) -> Bool {
        blocks.contains { self.blocks[$0]?.scheduled == true }
    }

    /// Marks a block's done and error records seen, as the desktop's pane
    /// does when it shows, and tells the server, which tells every client.
    /// A server that keeps it is told first, and its answer marks them, so
    /// that a call that failed is made again as the block is seen next;
    /// against one that doesn't, this app marks them itself.
    func see(session: String, block: String) {
        guard let b = blocks[block] else { return }
        let finished = (b.statuses ?? []).filter { $0.state == "done" || $0.state == "error" }
        guard !finished.isEmpty else { return }
        // A record without a time is seen as any time is.
        let latest = finished.compactMap(\.updated).max() ?? .distantPast
        if let seen = b.seen, latest <= seen { return }
        guard latest != .distantPast, let c = control, c.features.contains(Self.seeFeature) else {
            b.seen = latest
            return
        }
        Task {
            guard (try? await c.call("gorex.see_block", ["session_id": session, "block_id": block, "seen_at": latest.formatted(.iso8601)])) != nil else { return }
            b.raiseSeen(latest)
        }
    }

    /// A block's values, made as the block first comes.
    private func block(_ id: String) -> Block {
        if let b = blocks[id] { return b }
        let b = Block()
        blocks[id] = b
        return b
    }

    private func revision(_ id: String) -> Int {
        sessions.first { $0.id == id }?.view?.revision ?? -1
    }

    /// Reads a session's view again; one read at a time, repeated while
    /// a newer revision was announced meanwhile. A view that changes
    /// nothing, as of a session the host doesn't have, ends it.
    private func refresh(_ id: String) {
        guard refreshing.insert(id).inserted else { return }
        Task {
            defer { refreshing.remove(id) }
            while let want = wanted[id], want > revision(id),
                  let raw = try? await control?.call("session.view", ["session_id": id]).raw,
                  let view = try? SessionView(response: raw) {
                let had = revision(id)
                setView(view)
                if revision(id) == had { break }
            }
        }
    }

    private func setView(_ v: SessionView) {
        guard let i = sessions.firstIndex(where: { $0.id == v.session_id }) else { return }
        if let old = sessions[i].view, old.revision >= v.revision { return }
        sessions[i].view = v
        if let label = v.label { sessions[i].label = label }
        // Every view carries the home: one without has no folder.
        let project = v.project.flatMap { $0.dir.isEmpty ? nil : $0 }
        if sessions[i].project != project { sessions[i].project = project }
        let again = reread.remove(v.session_id) != nil
        for w in v.windows ?? [] {
            for layer in w.layers ?? [] {
                for blk in layer.blocks ?? [] {
                    if let act = blk.agentActor {
                        self.block(blk.block_id).applyAgentActor(act)
                    }
                }
            }
            for b in w.blockIDs where blocks[b]?.title == nil || again { describe(session: v.session_id, block: b) }
        }
        prune()
    }

    /// Forgets the blocks no window holds, as after a tab closes or a
    /// session ends. Not while a session has no view, as after a
    /// reconnect: its blocks would look gone.
    private func prune() {
        guard sessions.allSatisfy({ $0.view != nil }) else { return }
        let held = Set(sessions.flatMap { $0.view?.windows ?? [] }.flatMap(\.blockIDs))
        for id in blocks.keys where !held.contains(id) { blocks[id] = nil }
    }

    /// Reads a block's title, program and status, which its events keep up
    /// to date. When the block's values were read before, as after a
    /// reconnect, they keep showing and this read refreshes them in place:
    /// an answer applies when nothing has changed what it read since, so
    /// an event that arrived while it was in flight wins.
    private func describe(session: String, block: String) {
        let b = self.block(block)
        let hadTitle = b.title
        let hadProgram = b.program
        let hadRecords = b.statuses
        if hadTitle == nil { b.title = "" }
        // A few at a time; a disconnect cancels them, and the reconnect
        // reads every block again.
        describes.add(block) { [weak self] in
            guard let self, let c = control else { return }
            if let t = try? await c.callBlock("title", session: session, block: block)["title"] as? String,
               b.title == "" || b.title == hadTitle {
                b.title = t
            }
            guard !Task.isCancelled else { return }
            if let p = try? await c.callBlock("process", session: session, block: block) {
                let program = Self.program(p["foreground"])
                if let program, b.program == nil || b.program == hadProgram {
                    b.program = program
                }
                if let lastExit = p["last_exit"], !(lastExit is NSNull) {
                    b.exited = true
                }
                if let act = AgentActor(json: p["agentActor"] ?? p["agent_actor"]) {
                    b.applyAgentActor(act)
                }
            }
            guard !Task.isCancelled else { return }
            if let p = try? await c.callBlock("program_status", session: session, block: block), let r = p["records"] as? [Any] {
                b.raiseSeen(ProgramStatus.time(p["seen_at"]))
                b.scheduled = (p["scheduled"] as? Bool) ?? false
                if let act = AgentActor(json: p["agentActor"] ?? p["agent_actor"]) {
                    b.applyAgentActor(act)
                }
                if b.statuses == nil || b.statuses == hadRecords {
                    b.statuses = r.compactMap(ProgramStatus.init)
                    if Self.shown?(self, block) == true { see(session: session, block: block) }
                }
            }
        }
    }

    /// The name of a foreground process, from process or process_changed:
    /// script first (when an interpreter runs a CLI), then argv0, then name.
    static func program(_ p: Any?) -> String? {
        guard let p = p as? [String: Any] else { return nil }
        let script = (p["script"] as? String).map { s in
            var name = String(s[(s.lastIndex { $0 == "/" || $0 == "\\" }.map(s.index(after:)) ?? s.startIndex)...])
            let lower = name.lowercased()
            for suf in ["-script.pyw", "-script.py", ".exe", ".js", ".mjs", ".cjs", ".ts", ".pyw", ".py", ".rb"] {
                if lower.hasSuffix(suf), name.count > suf.count {
                    name.removeLast(suf.count)
                    break
                }
            }
            if name.hasSuffix("-cli"), name.count > 4 { name.removeLast(4) }
            return name
        }
        let argv0 = (p["argv0"] as? String).map { a in
            var name = String(a[(a.lastIndex { $0 == "/" || $0 == "\\" }.map(a.index(after:)) ?? a.startIndex)...])
            if name.lowercased().hasSuffix(".exe") { name.removeLast(4) }
            return name
        }
        return [script, argv0, p["name"] as? String].compactMap { $0 }.first { !$0.isEmpty }
    }

    /// Opens a relay from the host's own address to a pane's loopback
    /// port, for the phone's browser, and returns the address to open.
    func openPort(session: String, block: String, port: Int) async throws -> URL {
        let r = try await live().call("gorex.port.open",
                                      ["session_id": session, "block_id": block, "port": port]).payload
        guard let text = r["url"] as? String, let url = URL(string: text) else {
            throw RexError(code: "internal", message: String(localized: "The host answered no address."))
        }
        return url
    }

    /// Closes a relay that openPort opened.
    func closePort(session: String, block: String, port: Int) async {
        _ = try? await live().call("gorex.port.close",
                                   ["session_id": session, "block_id": block, "port": port])
    }

    /// Answers the host's question, which ends it on the other apps, and
    /// on this one.
    func answer(_ prompt: Prompt, _ answer: Prompt.Answer) {
        guard let c = control else { return }
        if self.prompt?.callID == prompt.callID { self.prompt = nil }
        let result = answer.result
        Task {
            do {
                _ = try await c.call("client.reply", ["call_id": prompt.callID, "result": result])
            } catch {
                ConnectionLog.note("\(self.config.name): prompt answer: \(error.localizedDescription)")
            }
        }
    }

    /// The pane a perform call works from, for the relay a loopback link
    /// needs or the file a `file:` link downloads: the terminal on screen,
    /// else the first pane of the first session.
    var performPane: (session: String, block: String)? {
        if let t = pushTarget, sessions.contains(where: { $0.id == t.session }) { return t }
        for s in sessions {
            if let block = s.view?.windows?.lazy.compactMap({ $0.block ?? $0.blockIDs.first }).first {
                return (s.id, block)
            }
        }
        return nil
    }

    /// Tells the host a perform call's answer, as `client.reply`.
    private func sendPerform(_ callID: String, _ reply: ClientReply) {
        guard let c = control else {
            ConnectionLog.note("\(config.name): perform \(callID): not connected")
            return
        }
        var args = reply.body
        args["call_id"] = callID
        Task {
            do {
                _ = try await c.call("client.reply", args)
            } catch {
                ConnectionLog.note("\(config.name): perform \(callID): \(error.localizedDescription)")
            }
        }
    }

    /// The TCP ports a block's programs listen on, with the processes
    /// that hold them.
    func ports(session: String, block: String) async throws -> Ports {
        let raw = try await live().call("com.superlogical.terminal.ports",
                                        ["session_id": session, "block_id": block, "args": [String: Any]()]).raw
        return try Ports(response: raw)
    }

    /// Whether the server supports rev 11+ file uploads.
    var canUpload: Bool {
        (control?.apiRevision ?? 0) >= RexProtocol.uploadRevision
    }

    /// Sends a file into the temporary folder of the host's machine, for
    /// block; the server types its path into the terminal once uploaded.
    /// As one of a batch, the file's path waits for the batch's files, and
    /// they are typed together, in index order.
    func upload(_ file: URL, block: String, session: String? = nil,
                batch: (id: String, index: Int, count: Int)? = nil) async throws {
        clearAgentLocal(block: block)
        let c = try live()
        guard c.apiRevision >= RexProtocol.uploadRevision, let sid = session ?? sessionID(forBlock: block) else {
            throw RexError(code: "not_supported", message: String(localized: "Server does not accept uploads"))
        }
        try await Upload.send(file, name: file.lastPathComponent, session: sid, block: block,
                              control: c, to: config.url, auth: config.auth, batch: batch,
                              urlSession: { try self.session() })
    }

    /// Whether the server supports rev 13+ file downloads.
    var canDownload: Bool {
        (control?.apiRevision ?? 0) >= RexProtocol.downloadRevision
    }

    /// Downloads a file from the working directory of block over rev 13 download_begin.
    func download(_ path: String, block: String, session: String? = nil,
                  ifNoneMatch: String? = nil, maxBytes: Int? = nil) async throws -> DownloadResult {
        let c = try live()
        guard c.apiRevision >= RexProtocol.downloadRevision, let sid = session ?? sessionID(forBlock: block) else {
            throw RexError(code: "not_supported", message: String(localized: "Server does not accept downloads"))
        }
        return try await Download.fetch(path: path, session: sid, block: block,
                                        ifNoneMatch: ifNoneMatch, maxBytes: maxBytes,
                                        control: c, to: config.url, auth: config.auth, urlSession: { try self.session() })
    }

    /// Whether the server supports rev 14+ com.superlogical.tunnel blocks.
    var canTunnel: Bool {
        (control?.apiRevision ?? 0) >= RexProtocol.tunnelRevision
    }

    /// Opens a dial tunnel block targeting host:port inside session.
    func openDialTunnel(host: String, port: Int, session: String,
                        clientAddress: String? = nil) async throws -> String {
        let c = try live()
        guard c.apiRevision >= RexProtocol.tunnelRevision else {
            throw RexError(code: "not_supported", message: String(localized: "Server does not support tunnels"))
        }
        return try await Tunnel.openDial(session: session, host: host, port: port,
                                         clientAddress: clientAddress, control: c)
    }

    /// Opens a listen tunnel block on address:port inside session.
    func openListenTunnel(address: String = "127.0.0.1", port: Int = 0, session: String,
                          clientTarget: String? = nil) async throws -> String {
        let c = try live()
        guard c.apiRevision >= RexProtocol.tunnelRevision else {
            throw RexError(code: "not_supported", message: String(localized: "Server does not support tunnels"))
        }
        return try await Tunnel.openListen(session: session, address: address, port: port,
                                           clientTarget: clientTarget, control: c)
    }

    /// Queries metadata for a tunnel block.
    func tunnelInfo(session: String, block: String) async throws -> Tunnel.Info {
        let c = try live()
        guard c.apiRevision >= RexProtocol.tunnelRevision else {
            throw RexError(code: "not_supported", message: String(localized: "Server does not support tunnels"))
        }
        return try await Tunnel.info(session: session, block: block, control: c)
    }

    /// Connects a `rex.data.bytes.v1` stream to a tunnel block.
    func connectTunnel(session: String, block: String, dataRefID: String? = nil) async throws -> BytesStream {
        let c = try live()
        guard c.apiRevision >= RexProtocol.tunnelRevision else {
            throw RexError(code: "not_supported", message: String(localized: "Server does not support tunnels"))
        }
        return try await Tunnel.connect(session: session, block: block, dataRefID: dataRefID,
                                        control: c, to: config.url, auth: config.auth, urlSession: { try self.session() })
    }

    private func sessionID(forBlock block: String) -> String? {
        for s in sessions {
            for w in s.view?.windows ?? [] {
                if (w.layers ?? []).contains(where: { ($0.blocks ?? []).contains(where: { $0.block_id == block }) }) {
                    return s.id
                }
            }
        }
        return nil
    }

    /// The control connection; offline, an error to tell.
    func live() throws -> ControlConnection {
        guard let control else { throw RexError(code: "offline", message: String(localized: "Offline")) }
        return control
    }

    // MARK: Demo Mode

    /// Fills the host as Demo Mode's: the session it shows, its windows
    /// and what runs in them, all on the phone.
    private func becomeDemo() {
        sessions = Demo.sessions()
        blocks = Demo.blocks()
    }

    /// A command typed in a demo terminal changes what the list shows, as
    /// the server's events would: the program's tile, and whether it works
    /// or waits for the user.
    func demoCommand(_ text: String, block: String) {
        guard isDemo else { return }
        let b = self.block(block)
        let first = text.split(separator: " ", maxSplits: 1, omittingEmptySubsequences: true)
            .first.map { $0.lowercased() } ?? ""
        switch first {
        case "claude":
            b.title = "Claude Code"
            b.program = "claude"
            b.statuses = [.init(id: "claude", state: "working", app: "claude", title: "Claude Code",
                                msg: "Reading Tabs.swift", updated: .now)]
        case "swift":
            b.title = "Tests"
            b.program = "swift"
            b.statuses = [.init(id: "swift-test", state: "done", app: "swift", title: "Tests",
                                msg: "312 tests passed in 4.2s", updated: .now)]
        case "npm":
            b.title = "Dashboard"
            b.program = "node"
            b.statuses = [.init(id: "vite", state: "working", progress: 10, app: "node", title: "Dashboard",
                                msg: "Starting Vite", updated: .now)]
        case "y", "yes":
            // The demo's question answered: nothing waits for the user now.
            let rest = (b.statuses ?? []).filter { $0.state != "blocked" }
            b.statuses = rest.isEmpty ? nil : rest
        default:
            break
        }
    }

    private static func demoID(_ prefix: String) -> String {
        prefix + "-" + UUID().uuidString.prefix(8).lowercased()
    }

    /// The blocks a session's windows hold.
    private static func demoBlocks(_ s: Session) -> [String] {
        (s.view?.windows ?? []).flatMap { w in
            [w.focused_block_id].compactMap { $0 } + (w.layers ?? []).flatMap { ($0.blocks ?? []).map(\.block_id) }
        }
    }

    /// Splits a demo window's pane, a new shell to its right, as the server
    /// would: the pane's place halves, the new block after it.
    private func demoAddSplit(beside anchor: String, in session: String, direction: String = "horizontal") -> String? {
        guard let i = sessions.firstIndex(where: { $0.id == session }),
              var view = sessions[i].view, var windows = view.windows,
              let w = windows.firstIndex(where: { $0.holds(anchor) }) else { return nil }
        let block = Self.demoID("b")
        var layer = windows[w].layers?.first ?? .init(blocks: [.init(block_id: anchor)])
        var tiled = layer.blocks ?? [.init(block_id: anchor)]
        let at = tiled.firstIndex { $0.block_id == anchor }.map { $0 + 1 } ?? tiled.count
        tiled.insert(.init(block_id: block), at: at)
        layer.blocks = tiled
        let root = layer.layout ?? PaneLayout(rect: [0, 0, 1, 1], block_id: anchor)
        func leaf(_ n: PaneLayout) -> PaneLayout? {
            if n.block_id == anchor { return n }
            guard let s = n.split else { return nil }
            return leaf(s.before) ?? leaf(s.after)
        }
        if let n = leaf(root), let r = n.rect, r.count == 4 {
            if direction == "vertical" {
                let half = r[3] / 2
                n.split = PaneSplit(direction: "vertical", ratio: 0.5,
                                    before: PaneLayout(rect: [r[0], r[1], r[2], half], block_id: anchor),
                                    after: PaneLayout(rect: [r[0], r[1] + half, r[2], half], block_id: block))
            } else {
                let half = r[2] / 2
                n.split = PaneSplit(direction: "horizontal", ratio: 0.5,
                                    before: PaneLayout(rect: [r[0], r[1], half, r[3]], block_id: anchor),
                                    after: PaneLayout(rect: [r[0] + half, r[1], half, r[3]], block_id: block))
            }
            n.block_id = nil
        }
        layer.layout = root
        windows[w].layers = [layer] + (windows[w].layers ?? []).dropFirst()
        view.windows = windows
        view.revision += 1
        sessions[i].view = view
        let b = Block()
        b.title = "Shell"
        b.program = "zsh"
        blocks[block] = b
        return block
    }

    /// Adds a window to a demo session, as the server would.
    @discardableResult
    private func demoAddWindow(_ id: String, block: String, to i: Int, command: [String]? = nil) -> String {
        var view = sessions[i].view ?? SessionView(revision: 0, session_id: sessions[i].id)
        view.windows = (view.windows ?? []) + [
            SessionView.Window(window_id: id, focused_block_id: block,
                               layers: [.init(blocks: [.init(block_id: block)])]),
        ]
        view.revision += 1
        sessions[i].view = view
        let b = Block()
        if let first = command?.first, !first.isEmpty {
            let p = Program.of(first)
            b.title = p.name.isEmpty ? first : p.name
            b.program = first
        } else {
            b.title = "Shell"
            b.program = "zsh"
        }
        blocks[block] = b
        return block
    }

    /// Opens a new window running the shell (or command when given), in cwd
    /// when given, and returns its block. Without a cwd, a session whose
    /// project's home is this host starts it in the folder, or fails with
    /// conflict (folder_missing) when the folder is gone.
    func newWindow(in session: String, cwd: String? = nil, command: [String]? = nil) async throws -> String? {
        if isDemo {
            guard let i = sessions.firstIndex(where: { $0.id == session }) else { return nil }
            let window = Self.demoID("w"), block = Self.demoID("b")
            return demoAddWindow(window, block: block, to: i, command: command)
        }
        let r = try await live().call("session.new_window", [
            "session_id": session, "focus": false, "layout": ["block": shell(cwd: cwd, command: command)],
        ]).payload
        return (r["block_ids"] as? [Any])?.first as? String
    }

    /// Splits a pane of a window where it is: a new shell to its right, as
    /// the desktop's Split Right, and returns its block. The shared layout's
    /// focus stays where it is.
    func newSplit(beside block: String, in session: String, direction: String = "horizontal") async throws -> String? {
        if isDemo { return demoAddSplit(beside: block, in: session, direction: direction) }
        let r = try await live().call("session.new_split", [
            "session_id": session, "anchor_id": block, "direction": direction, "side": "after",
            "focus": false, "layout": ["block": shell],
        ]).payload
        return (r["block_ids"] as? [Any])?.first as? String
    }

    /// Moves the split border between `beforeBlock` and `afterBlock` to `ratio`
    /// via `session.resize_pane` (docs/IOS-041-ipad-multiplexer.md).
    func resizePane(direction: String, beforeBlock: String, afterBlock: String, ratio: Double, in session: String) async throws {
        if isDemo {
            demoResizePane(direction: direction, beforeBlock: beforeBlock, afterBlock: afterBlock, ratio: ratio, in: session)
            return
        }
        _ = try await live().call("session.resize_pane", [
            "session_id": session,
            "direction": direction,
            "before_block_id": beforeBlock,
            "after_block_id": afterBlock,
            "ratio": ratio,
        ])
    }

    private func demoResizePane(direction: String, beforeBlock: String, afterBlock: String, ratio: Double, in session: String) {
        guard let i = sessions.firstIndex(where: { $0.id == session }),
              var view = sessions[i].view, var windows = view.windows,
              let w = windows.firstIndex(where: { $0.holds(beforeBlock) && $0.holds(afterBlock) }),
              var layer = windows[w].layers?.first,
              let root = layer.layout else { return }
        func contains(_ n: PaneLayout, _ id: String) -> Bool {
            if n.block_id == id { return true }
            guard let s = n.split else { return false }
            return contains(s.before, id) || contains(s.after, id)
        }
        func update(_ n: PaneLayout) -> Bool {
            guard let s = n.split else { return false }
            if s.direction == direction && contains(s.before, beforeBlock) && contains(s.after, afterBlock) {
                if update(s.before) || update(s.after) { return true }
                s.ratio = min(max(ratio, 0.15), 0.85)
                return true
            }
            return update(s.before) || update(s.after)
        }
        func place(_ n: PaneLayout, _ r: [Double]) {
            n.rect = r
            guard let s = n.split else { return }
            if s.direction == "horizontal" {
                let a = r[2] * s.ratio
                place(s.before, [r[0], r[1], a, r[3]])
                place(s.after, [r[0] + a, r[1], r[2] - a, r[3]])
            } else {
                let a = r[3] * s.ratio
                place(s.before, [r[0], r[1], r[2], a])
                place(s.after, [r[0], r[1] + a, r[2], r[3] - a])
            }
        }
        guard update(root) else { return }
        place(root, [0, 0, 1, 1])
        layer.layout = root
        windows[w].layers = [layer] + (windows[w].layers ?? []).dropFirst()
        view.windows = windows
        sessions[i].view = view
    }

    /// Minimum Rex API revision that supports `undoable` closes and `client.undo_close`.
    static let undoCloseRevision = 20

    /// Whether the connected host supports undoable closes (`client.undo_close`).
    var canUndoClose: Bool {
        isDemo || (control?.apiRevision ?? 0) >= Self.undoCloseRevision
    }

    /// Snapshot of a demo close so demo mode mirrors server-side `client.undo_close`.
    private struct DemoUndo {
        let sessions: [Session]
        let blocks: [String: Block]
        let result: UndoCloseResult
    }
    @ObservationIgnored private var demoUndoStack: [DemoUndo] = []

    /// Closes a pane of a window, as the server would: its neighbor takes
    /// its place in the layout, and the window's focus moves off it.
    private func demoClosePane(_ block: String, in session: String, undoable: Bool) {
        guard let i = sessions.firstIndex(where: { $0.id == session }),
              var view = sessions[i].view, var windows = view.windows,
              let w = windows.firstIndex(where: { $0.holds(block) }),
              var layer = windows[w].layers?.first, var tiled = layer.blocks,
              let at = tiled.firstIndex(where: { $0.block_id == block }), tiled.count > 1 else { return }
        if undoable {
            demoPushUndo(UndoCloseResult(sessionID: session, windowID: windows[w].window_id, blockID: block))
        }
        tiled.remove(at: at)
        layer.blocks = tiled
        // The kept side fills the room both had, laid out again from it.
        func place(_ n: PaneLayout, _ r: [Double]) {
            n.rect = r
            guard let s = n.split else { return }
            if s.direction == "horizontal" {
                let a = r[2] * s.ratio
                place(s.before, [r[0], r[1], a, r[3]])
                place(s.after, [r[0] + a, r[1], r[2] - a, r[3]])
            } else {
                let a = r[3] * s.ratio
                place(s.before, [r[0], r[1], r[2], a])
                place(s.after, [r[0], r[1] + a, r[2], r[3] - a])
            }
        }
        func prune(_ n: PaneLayout) {
            guard let s = n.split else { return }
            for (gone, kept) in [(s.before, s.after), (s.after, s.before)] where gone.block_id == block {
                n.block_id = kept.block_id
                n.split = kept.split
                if let r = n.rect, r.count == 4 { place(n, r) }
                return
            }
            prune(s.before)
            prune(s.after)
        }
        if let root = layer.layout { prune(root) }
        windows[w].layers = [layer] + (windows[w].layers ?? []).dropFirst()
        if windows[w].focused_block_id == block { windows[w].focused_block_id = tiled[min(at, tiled.count - 1)].block_id }
        view.windows = windows
        view.revision += 1
        sessions[i].view = view
        blocks[block] = nil
    }

    private func demoPushUndo(_ result: UndoCloseResult) {
        demoUndoStack.append(DemoUndo(sessions: sessions, blocks: blocks, result: result))
        if demoUndoStack.count > UndoCloseStore.maxEntries {
            demoUndoStack.removeFirst(demoUndoStack.count - UndoCloseStore.maxEntries)
        }
    }

    /// Closes a pane and ends its program; the window's last pane stays.
    func closePane(_ block: String, in session: String, undoable: Bool = false) async throws {
        if isDemo { return demoClosePane(block, in: session, undoable: undoable) }
        let c = try live()
        var params: [String: Any] = ["session_id": session, "block_id": block, "keep_last": true]
        if undoable && canUndoClose {
            try? await ensureAttached(session, on: c)
            params["undoable"] = true
        }
        try await c.call("block.close", params)
    }

    /// Makes a session, named by `label` or by the server, with a window
    /// running the shell (or `command` when given), and returns the session
    /// and the window's block.
    func newSession(label: String? = nil, cwd: String? = nil, command: [String]? = nil) async throws -> (String, String)? {
        let trimmed = label?.trimmingCharacters(in: .whitespaces)
        let customLabel = (trimmed?.isEmpty == false) ? trimmed : nil
        if isDemo {
            let id = Self.demoID("s"), window = Self.demoID("w"), block = Self.demoID("b")
            let label = customLabel ?? String(localized: "New Session")
            let view = SessionView(revision: 1, session_id: id, label: label, windows: [
                .init(window_id: window, focused_block_id: block, layers: [.init(blocks: [.init(block_id: block)])]),
            ])
            sessions.append(Session(id: id, label: label, view: view))
            let b = Block()
            if let first = command?.first, !first.isEmpty {
                let p = Program.of(first)
                b.title = p.name.isEmpty ? first : p.name
                b.program = first
            } else {
                b.title = "Shell"
                b.program = "zsh"
            }
            blocks[block] = b
            return (id, block)
        }
        var args: [String: Any] = ["initial_windows": [["layout": ["block": shell(cwd: cwd, command: command)]]]]
        if let customLabel { args["label"] = customLabel }
        let r = try await live().call("session.create", args).payload
        guard let s = r["session_id"] as? String,
              let w = (r["initial_windows"] as? [[String: Any]])?.first,
              let b = (w["block_ids"] as? [Any])?.first as? String else { return nil }
        return (s, b)
    }

    /// The block a new window runs: the shell, or the command of the host,
    /// in cwd when given.
    private var shell: [String: Any] { shell(cwd: nil) }

    private func shell(cwd: String?, command: [String]? = nil) -> [String: Any] {
        var block: [String: Any] = ["flavor": "com.superlogical.terminal.shell"]
        var options: [String: Any] = [:]
        let argv = (command?.isEmpty == false ? command : nil) ?? HostConfig.argv(config.command ?? "")
        if !argv.isEmpty { options["command"] = argv }
        if let cwd, !cwd.isEmpty { options["cwd"] = cwd }
        if !options.isEmpty { block["options"] = options }
        return block
    }

    // MARK: Projects

    /// Whether the host keeps projects in spaces, gorex.projects at version
    /// 2 (docs/MOD-002-projects.md): the list shows its projects and its tabs with
    /// no project. A host of before shows its sessions as before. Demo
    /// Mode's keeps them on the phone.
    var hasProjects: Bool {
        isDemo || (control?.featureVersions[Self.projectsFeature] ?? 0) >= 2
    }

    /// Whether the host lists its folders (gorex.dir.list), for a project's
    /// folder to be chosen there.
    var listsFolders: Bool {
        isDemo || (status == .online && control?.features.contains(Self.dirListFeature) ?? false)
    }

    /// A directory's folders, as gorex.dir.list answers.
    struct Folders: Equatable {
        var path: String
        var parent: String
        var home: String
        var dirs: [String]
        var more = false
        /// "not_found" or "denied", with path, parent and home still set.
        var code: String?

        init(path: String, parent: String, home: String, dirs: [String], more: Bool = false, code: String? = nil) {
            self.path = path
            self.parent = parent
            self.home = home
            self.dirs = dirs
            self.more = more
            self.code = code
        }

        init(_ p: [String: Any]) {
            path = p["path"] as? String ?? ""
            parent = p["parent"] as? String ?? ""
            home = p["home"] as? String ?? ""
            dirs = p["dirs"] as? [String] ?? []
            more = p["more"] as? Bool ?? false
            code = (p["code"] as? String).flatMap { $0.isEmpty ? nil : $0 }
        }

        /// A child's path: path and name joined with "/", which the server
        /// cleans; at Windows' drives each name is a path of its own.
        func child(_ name: String) -> String {
            if path.isEmpty || name.hasSuffix(":\\") || name.hasSuffix(":/") { return name }
            return path.hasSuffix("/") || path.hasSuffix("\\") ? path + name : path + "/" + name
        }
    }

    /// Lists the folders of path on the host: "" is the home directory.
    func folders(_ path: String, hidden: Bool = false) async throws -> Folders {
        if isDemo { return Demo.folders(path) }
        var p: [String: Any] = ["path": path]
        if hidden { p["hidden"] = true }
        return Folders(try await live().call("gorex.dir.list", p).payload)
    }

    /// What gorex.project.create did: made the project with its first tab,
    /// or found the folder a project of the host already.
    enum ProjectCreated: Equatable {
        case made(project: String, tab: String)
        case exists(project: String)
    }

    /// Makes a project of a folder on the host, in a space ("" is Default),
    /// with its first tab in the folder (gorex.project.create). A folder
    /// that is a project already gives that project.
    func createProject(name: String, dir: String, space: String) async throws -> ProjectCreated {
        if isDemo { return demoCreateProject(name: name, dir: dir, space: space) }
        do {
            let r = try await live().call("gorex.project.create", ["name": name, "dir": dir, "space": space]).payload
            guard let project = r["project_id"] as? String, !project.isEmpty else {
                throw RexError(code: "protocol", message: "gorex.project.create gave no project_id")
            }
            if r["code"] as? String == "exists" { return .exists(project: project) }
            guard let tab = r["tab_id"] as? String else {
                throw RexError(code: "protocol", message: "gorex.project.create gave no tab_id")
            }
            return .made(project: project, tab: tab)
        } catch let e as RexError where e.code == "exists" {
            // Told as an error, which names the project, else the project
            // is the one of the folder as the host lists it.
            if let id = e.projectID, !id.isEmpty { return .exists(project: id) }
            guard let s = sessions.first(where: { $0.project?.dir == dir }) else { throw e }
            return .exists(project: s.id)
        }
    }

    /// Moves a tab, with its panes and their programs, to another project
    /// of the host, or with "" to its tabs with no project
    /// (gorex.project.move).
    func moveTab(_ tab: String, to project: String) async throws {
        if isDemo { return demoMoveTab(tab, to: project) }
        try await live().call("gorex.project.move", ["tab_id": tab, "project_id": project])
    }

    /// Moves a single pane to another project (creating a new tab in that
    /// project automatically), or to No Project when `project` is empty.
    /// Single-pane windows move the tab directly; multi-pane windows first pop
    /// the pane into its own tab (`gorex.move_block_to_new_window`) and then
    /// move that tab (`gorex.project.move`) without interrupting its program.
    func movePane(_ block: String, in session: String, window: SessionView.Window, to project: String) async throws {
        if window.panes.count <= 1 {
            try await moveTab(window.window_id, to: project)
            return
        }
        if isDemo {
            demoMovePane(block, in: session, windowID: window.window_id, to: project)
            return
        }
        let r = try await live().call("gorex.move_block_to_new_window", [
            "session_id": session,
            "block_id": block,
        ]).payload
        guard let newWindowID = r["window_id"] as? String, !newWindowID.isEmpty else {
            throw RexError(code: "internal", message: String(localized: "The host returned no tab for the moved pane."))
        }
        try await moveTab(newWindowID, to: project)
    }

    /// Changes a project's name, color, space or pinned launchers; nil leaves
    /// a field as it is (gorex.project.update). The color "default" gives the
    /// default one back: the server takes "" as no change. For launchers,
    /// `.some(nil)` resets to all detected CLIs, `.some(ids)` pins those IDs.
    func updateProject(_ project: String, name: String? = nil, color: String? = nil, space: String? = nil, launchers: [String]?? = nil) async throws {
        if isDemo { return demoUpdateProject(project, name: name, color: color, space: space, launchers: launchers) }
        var p: [String: Any] = ["project_id": project]
        p["name"] = name
        p["color"] = color
        p["space"] = space
        if let launchers {
            p["launchers"] = launchers ?? NSNull()
        }
        try await live().call("gorex.project.update", p)
    }

    /// Renames a space on every project of the host (gorex.space.rename).
    func renameSpace(from: String, to: String) async throws {
        if isDemo {
            for i in sessions.indices where sessions[i].project?.space == from { sessions[i].project?.space = to }
            return
        }
        try await live().call("gorex.space.rename", ["from": from, "to": to])
        listSpaces()
    }

    /// Deletes a space on the host: its projects move to Default and no
    /// tab closes (gorex.space.delete). A server of before it (v0.41.0)
    /// does not know the method; a rename to Default does the same there.
    /// Gives the number of projects moved.
    @discardableResult
    func deleteSpace(_ name: String) async throws -> Int {
        if isDemo {
            let moved = sessions.indices.filter { sessions[$0].project?.space == name }
            for i in moved { sessions[i].project?.space = "" }
            return moved.count
        }
        let c = try live()
        let r: [String: Any]
        do {
            r = try await c.call("gorex.space.delete", ["name": name]).payload
        } catch let e as RexError where e.code == "method_not_found" {
            r = try await c.call("gorex.space.rename", ["from": name, "to": ""]).payload
        }
        listSpaces()
        return r["projects"] as? Int ?? 0
    }

    /// Hides or shows this host in a space (gorex.space.set_visibility).
    func setSpaceVisibility(_ space: String, hidden: Bool, offer: Bool = false) async throws {
        if isDemo {
            if hidden {
                if !hiddenSpaces.contains(space) { hiddenSpaces.append(space) }
            } else {
                hiddenSpaces.removeAll { $0 == space }
                if offer, !space.isEmpty, !offeredSpaces.contains(space) {
                    offeredSpaces.append(space)
                }
            }
            return
        }
        var args: [String: Any] = ["space": space, "hidden": hidden]
        if offer { args["offer"] = true }
        let r = try await live().call("gorex.space.set_visibility", args).payload
        if let next = r["hidden_spaces"] as? [String] {
            hiddenSpaces = next
        }
        if !hidden, offer, !space.isEmpty, !offeredSpaces.contains(space) {
            offeredSpaces.append(space)
        }
    }

    /// The block a tab's row opens, as the host shows it, else as the
    /// project's view reads it now, as for the tab a call just made.
    func block(ofTab tab: String, in project: String) async throws -> String? {
        if let w = sessions.first(where: { $0.id == project })?.view?.windows?.first(where: { $0.window_id == tab }) {
            return w.block
        }
        if isDemo { return nil }
        let v = try SessionView(response: try await live().call("session.view", ["session_id": project]).raw)
        setView(v)
        return v.windows?.first { $0.window_id == tab }?.block
    }

    /// Opens a tab with no project, in the host's home directory, and
    /// returns its session and block: in the session of the host's tabs
    /// with no project. A host that has none yet, as a fresh one, makes it
    /// with session.create, with the tab in it; the server lets the first
    /// one be made (docs/MOD-002-projects.md, Phases).
    func newLooseTab(command: [String]? = nil) async throws -> (String, String)? {
        if let s = sessions.first(where: { $0.project == nil }) {
            return try await newWindow(in: s.id, command: command).map { (s.id, $0) }
        }
        return try await newSession(command: command)
    }

    private func demoCreateProject(name: String, dir: String, space: String) -> ProjectCreated {
        if let s = sessions.first(where: { $0.project?.dir == dir }) { return .exists(project: s.id) }
        let id = Self.demoID("s"), window = Self.demoID("w"), block = Self.demoID("b")
        sessions.append(Session(id: id, label: name, view: SessionView(revision: 0, session_id: id, label: name),
                                project: .init(dir: dir, space: space, used: .now)))
        demoAddWindow(window, block: block, to: sessions.count - 1)
        return .made(project: id, tab: window)
    }

    private func demoMoveTab(_ tab: String, to project: String) {
        guard let from = sessions.firstIndex(where: { $0.view?.windows?.contains { $0.window_id == tab } == true }),
              var source = sessions[from].view, let j = source.windows?.firstIndex(where: { $0.window_id == tab }),
              let moved = source.windows?.remove(at: j) else { return }
        let to = project.isEmpty ? sessions.firstIndex { $0.project == nil } : sessions.firstIndex { $0.id == project }
        guard let to, to != from else { return }
        source.revision += 1
        sessions[from].view = source
        var target = sessions[to].view ?? SessionView(revision: 0, session_id: sessions[to].id)
        target.windows = (target.windows ?? []) + [moved]
        target.revision += 1
        sessions[to].view = target
    }

    private func demoMovePane(_ block: String, in session: String, windowID: String, to project: String) {
        guard let from = sessions.firstIndex(where: { $0.id == session }),
              var source = sessions[from].view, var windows = source.windows,
              let w = windows.firstIndex(where: { $0.window_id == windowID }),
              var layer = windows[w].layers?.first, var tiled = layer.blocks,
              let at = tiled.firstIndex(where: { $0.block_id == block }), tiled.count > 1 else { return }
        let toIndex: Int
        if project.isEmpty {
            if let existing = sessions.firstIndex(where: { $0.project == nil }) {
                toIndex = existing
            } else {
                let looseID = Self.demoID("s")
                sessions.append(Session(id: looseID, label: "Shell", view: SessionView(revision: 0, session_id: looseID, label: "Shell")))
                toIndex = sessions.count - 1
            }
        } else if let existing = sessions.firstIndex(where: { $0.id == project }) {
            toIndex = existing
        } else {
            return
        }
        guard toIndex != from else { return }

        let movedBlock = tiled.remove(at: at)
        layer.blocks = tiled
        func place(_ n: PaneLayout, _ r: [Double]) {
            n.rect = r
            guard let s = n.split else { return }
            if s.direction == "horizontal" {
                let a = r[2] * s.ratio
                place(s.before, [r[0], r[1], a, r[3]])
                place(s.after, [r[0] + a, r[1], r[2] - a, r[3]])
            } else {
                let a = r[3] * s.ratio
                place(s.before, [r[0], r[1], r[2], a])
                place(s.after, [r[0], r[1] + a, r[2], r[3] - a])
            }
        }
        func prune(_ n: PaneLayout) {
            guard let s = n.split else { return }
            for (gone, kept) in [(s.before, s.after), (s.after, s.before)] where gone.block_id == block {
                n.block_id = kept.block_id
                n.split = kept.split
                if let r = n.rect, r.count == 4 { place(n, r) }
                return
            }
            prune(s.before)
            prune(s.after)
        }
        if let root = layer.layout { prune(root) }
        windows[w].layers = [layer] + (windows[w].layers ?? []).dropFirst()
        if windows[w].focused_block_id == block {
            windows[w].focused_block_id = tiled[min(at, tiled.count - 1)].block_id
        }
        source.windows = windows
        source.revision += 1
        sessions[from].view = source

        let newWindowID = Self.demoID("w")
        let newLayer = SessionView.Layer(
            blocks: [movedBlock],
            layout: PaneLayout(rect: [0, 0, 1, 1], block_id: block)
        )
        let newWindow = SessionView.Window(
            window_id: newWindowID,
            focused_block_id: block,
            layers: [newLayer]
        )
        var target = sessions[toIndex].view ?? SessionView(revision: 0, session_id: sessions[toIndex].id)
        target.windows = (target.windows ?? []) + [newWindow]
        target.revision += 1
        sessions[toIndex].view = target
    }

    private func demoUpdateProject(_ project: String, name: String?, color: String?, space: String?, launchers: [String]?? = nil) {
        guard let i = sessions.firstIndex(where: { $0.id == project }), sessions[i].project != nil else { return }
        if let name, !name.isEmpty { sessions[i].label = name }
        if let color, !color.isEmpty { sessions[i].project?.color = color == "default" ? nil : color }
        if let space { sessions[i].project?.space = space }
        if let launchers { sessions[i].project?.launchers = launchers }
    }

    /// Names a window; an empty name gives back its default.
    func renameWindow(_ window: String, in session: String, to label: String) async throws {
        if isDemo {
            guard let i = sessions.firstIndex(where: { $0.id == session }), var view = sessions[i].view,
                  var windows = view.windows, let j = windows.firstIndex(where: { $0.window_id == window })
            else { return }
            windows[j].label = label.isEmpty ? nil : label
            view.windows = windows
            view.revision += 1
            sessions[i].view = view
            return
        }
        try await live().call("session.set_window_label", ["session_id": session, "window_id": window, "label": label])
    }

    /// Moves a window before another, or to the end when before is nil.
    func moveWindow(_ window: String, in session: String, before: String?) async throws {
        if isDemo {
            guard let i = sessions.firstIndex(where: { $0.id == session }), var view = sessions[i].view,
                  var windows = view.windows, let from = windows.firstIndex(where: { $0.window_id == window })
            else { return }
            let moved = windows.remove(at: from)
            if let before, let to = windows.firstIndex(where: { $0.window_id == before }) {
                windows.insert(moved, at: to)
            } else {
                windows.append(moved)
            }
            view.windows = windows
            view.revision += 1
            sessions[i].view = view
            return
        }
        var p: [String: Any] = ["session_id": session, "window_id": window]
        if let before { p["before_window_id"] = before }
        try await live().call("session.move_window", p)
    }

    /// The window to move a window before, for it to take the place of
    /// another row shown: before that row when it is above, else just
    /// after it, before the next window in the server's order, nil at the
    /// end. The server's order also has windows the list leaves out.
    static func before(_ window: String, onto target: String, shown: [String], all: [String]) -> String? {
        guard let from = shown.firstIndex(of: window), let to = shown.firstIndex(of: target), to > from else { return target }
        let after = all.firstIndex(of: target).map { $0 + 1 } ?? all.count
        return after < all.count ? all[after] : nil
    }

    /// Names a session; an empty name gives back its default.
    func renameSession(_ session: String, to label: String) async throws {
        if isDemo {
            guard let i = sessions.firstIndex(where: { $0.id == session }) else { return }
            sessions[i].label = label
            if var view = sessions[i].view {
                view.label = label.isEmpty ? nil : label
                view.revision += 1
                sessions[i].view = view
            }
            return
        }
        try await live().call("session.set_label", ["session_id": session, "label": label])
    }

    /// Closes a session, its windows and their panes.
    func closeSession(_ session: String, undoable: Bool = false) async throws {
        if isDemo {
            guard let i = sessions.firstIndex(where: { $0.id == session }) else { return }
            if undoable {
                let activeWin = sessions[i].view?.windows?.first
                demoPushUndo(UndoCloseResult(sessionID: session, windowID: activeWin?.window_id, blockID: activeWin?.block))
            }
            let held = Self.demoBlocks(sessions[i])
            sessions.remove(at: i)
            for b in held { blocks[b] = nil }
            return
        }
        let c = try live()
        var params: [String: Any] = ["session_id": session]
        if undoable && canUndoClose {
            try? await ensureAttached(session, on: c)
            params["undoable"] = true
        }
        try await c.call("session.destroy", params)
    }

    /// Closes a window and its panes.
    func closeWindow(_ window: String, in session: String, undoable: Bool = false) async throws {
        if isDemo {
            guard let i = sessions.firstIndex(where: { $0.id == session }), var view = sessions[i].view,
                  var windows = view.windows, let j = windows.firstIndex(where: { $0.window_id == window })
            else { return }
            if undoable {
                demoPushUndo(UndoCloseResult(sessionID: session, windowID: window, blockID: windows[j].block))
            }
            let closed = windows.remove(at: j)
            view.windows = windows
            view.revision += 1
            sessions[i].view = view
            for b in [closed.focused_block_id].compactMap({ $0 }) + (closed.layers ?? []).flatMap({ ($0.blocks ?? []).map(\.block_id) }) {
                blocks[b] = nil
            }
            return
        }
        let c = try live()
        var params: [String: Any] = ["session_id": session, "window_id": window]
        if undoable && canUndoClose {
            try? await ensureAttached(session, on: c)
            params["undoable"] = true
        }
        try await c.call("session.close_window", params)
    }

    /// Reopens the newest undoable close held by this host (`client.undo_close`, rev 20+).
    func undoClose() async throws -> UndoCloseResult? {
        if isDemo {
            guard let item = demoUndoStack.popLast() else {
                throw RexError(code: "not_found", message: String(localized: "Nothing to undo"))
            }
            sessions = item.sessions
            blocks = item.blocks
            return item.result
        }
        let c = try live()
        guard c.apiRevision >= Self.undoCloseRevision else {
            throw RexError(code: "not_supported", message: String(localized: "Server does not support Undo Close"))
        }
        let response = try await c.call("client.undo_close")
        guard let result = UndoCloseResult(payload: response.payload) else { return nil }
        // Ensure the restored session's view is up to date for immediate navigation.
        if let raw = try? await c.call("session.view", ["session_id": result.sessionID]).raw,
           let view = try? SessionView(response: raw) {
            if !sessions.contains(where: { $0.id == result.sessionID }) {
                sessions.append(Session(id: result.sessionID, label: view.label ?? "", view: view))
            } else {
                setView(view)
            }
        }
        return result
    }
}

/// The hosts the user added, kept in UserDefaults.
@Observable
final class HostStore {
    private(set) var hosts: [Host]
    /// The hosts' LAN tokens, kept apart from the list saved.
    @ObservationIgnored private let tokens: LANTokens
    @ObservationIgnored private let defaults: UserDefaults
    /// Called on local user mutations so CloudHosts can mirror them to iCloud.
    @ObservationIgnored var onLocalChange: ((CloudHosts.LocalChange) -> Void)?
    /// Tailcat host IDs already approved on this device (local-only).
    @ObservationIgnored private var approvedTailcatIDs: Set<String>
    /// Unapproved tailcat hosts currently attempting Tailscale auto-introduction.
    @ObservationIgnored private var introducingTailcatIDs: Set<UUID> = []
    private static let approvedTailcatKey = "tailcatApprovedHostIDs"

    init(tokens: LANTokens = KeychainLANTokens(), defaults: UserDefaults = .standard) {
        self.tokens = tokens
        self.defaults = defaults
        var approved = Set(defaults.stringArray(forKey: Self.approvedTailcatKey) ?? [])
        // A saved list never holds the demo host; one from an older build
        // that did is dropped, as it answers nothing.
        var saved = (defaults.data(forKey: "hosts")
            .flatMap { try? JSONDecoder().decode([HostConfig].self, from: $0) } ?? []).filter { $0.demo != true }
        // Existing local tailcat hosts from before iCloud sync are already approved here.
        let hadApprovedKey = defaults.object(forKey: Self.approvedTailcatKey) != nil
        if !hadApprovedKey {
            for c in saved where c.tailcat != nil { approved.insert(c.id.uuidString.lowercased()) }
            defaults.set(Array(approved), forKey: Self.approvedTailcatKey)
        }
        self.approvedTailcatIDs = approved
        // The token of a host that sends one: the system's way, and an
        // ssh:// host whose endpoint is tcp:// or discovered — the hosts
        // add and learnToken keep one for (docs/IOS-024-ssh-tcp.md).
        for i in saved.indices where saved[i].sendsToken {
            saved[i].lanToken = tokens.token(for: saved[i].id)
        }
        hosts = saved.map(Host.init)
        for h in hosts {
            if h.config.tailcat != nil, !approved.contains(h.id.uuidString.lowercased()) {
                h.needsTailcatApproval = true
            }
            wireApproval(h)
        }
        Host.tailcatHosts(saved)
        Host.sshHosts(saved)
        hosts.forEach { $0.connect() }
        Self.current = self
    }

    private func wireApproval(_ h: Host) {
        h.onOnline = { [weak self, id = h.id] in
            self?.markTailcatApproved(id)
        }
    }

    private func markTailcatApproved(_ id: UUID) {
        let key = id.uuidString.lowercased()
        guard approvedTailcatIDs.insert(key).inserted else { return }
        defaults.set(Array(approvedTailcatIDs), forKey: Self.approvedTailcatKey)
    }

    /// Tries Tailscale auto-introduction (docs/IOS-039-icloud-hosts-sync.md)
    /// for every unapproved synced tailcat host with a non-empty address.
    func introduceUnapprovedTailcatHosts() async {
        let candidates = hosts.filter { h in
            !h.isDemo
                && h.needsTailcatApproval
                && h.status != .online
                && !(h.config.tailcat?.address.isEmpty ?? true)
                && !introducingTailcatIDs.contains(h.id)
        }
        for h in candidates {
            guard let addr = h.config.tailcat?.address, !addr.isEmpty else { continue }
            let id = h.id
            introducingTailcatIDs.insert(id)
            let ok = await Host.tailcatIntroduce(addr)
            introducingTailcatIDs.remove(id)
            if ok, let current = host(id) {
                current.needsTailcatApproval = false
                markTailcatApproved(id)
                current.resume()
                ConnectionLog.note("\(current.config.name): introduced via Tailscale")
            }
        }
    }

    /// The Demo Mode host, while the user explores one.
    var demo: Host? { hosts.first(where: \.isDemo) }

    /// Adds the demo host, once: the list shows its windows as a real
    /// host's, and nothing is saved.
    func enterDemo() {
        guard demo == nil else { return }
        let h = Host(Demo.config())
        hosts.append(h)
        h.connect()
    }

    /// Leaves Demo Mode, closing its windows and their terminals.
    func exitDemo() {
        guard let h = demo else { return }
        h.stop()
        hosts.removeAll { $0 === h }
    }

    /// Adds a host; the engine hears of it before it connects.
    func add(_ config: HostConfig) {
        let h = Host(config)
        if config.tailcat != nil { markTailcatApproved(config.id) }
        wireApproval(h)
        hosts.append(h)
        tokens.set(config.auth, for: config.id)
        save()
        h.connect()
        if config.demo != true {
            onLocalChange?(.upsert(config))
            onLocalChange?(.reorder(realHostIDs))
        }
    }

    func remove(_ id: UUID) {
        let wasDemo = hosts.first { $0.id == id }?.isDemo ?? false
        hosts.first { $0.id == id }?.stop()
        hosts.removeAll { $0.id == id }
        tokens.set(nil, for: id)
        save()
        if !wasDemo {
            onLocalChange?(.remove(id))
            onLocalChange?(.reorder(realHostIDs))
        }
    }

    /// Keeps the LAN pairing token the engine learned over SSH for an
    /// ssh-tcp host: in the Keychain as a #k= one's, and on the host's
    /// config, so its next connect sends it (docs/IOS-024-ssh-tcp.md).
    func learnToken(_ token: String, for id: UUID) {
        guard let h = host(id) else { return }
        tokens.set(token, for: id)
        h.config.lanToken = token
    }

    /// Changes a host; one with a new address or transport connects
    /// again. The host stays the same, for the terminals open on it.
    func update(_ config: HostConfig) {
        guard let h = host(config.id) else { return }
        let moved = h.config.url != config.url || h.config.transport != config.transport || h.config.auth != config.auth
        if h.config.auth != config.auth { tokens.set(config.auth, for: config.id) }
        h.config = config
        if moved { h.reconnect() }
        save()
        if config.demo != true {
            onLocalChange?(.upsert(config))
        }
    }

    /// Back in the foreground. After a suspension (suspended), ssh://,
    /// tailcat, and built-in Tailscale hosts each resume as soon as their own
    /// transport resets — SSH hosts do not wait for Tailscale/tailcat UDP
    /// resets, and tailcat hosts do not wait for the built-in Tailscale
    /// device. When priorityHostID is set (the terminal currently on screen),
    /// that host resumes immediately while other hosts in the same transport
    /// group stagger briefly so they don't compete on DERP/SSH handshakes.
    func foreground(
        suspended: Bool,
        priorityHostID: UUID? = nil,
        stagger: Duration = .zero,
        sshResume: (() async -> Void)? = nil,
        tailcatResume: (() async -> Void)? = nil,
        resume: @escaping () async -> Bool
    ) async {
        let forced = { (h: Host) in suspended && h.config.reach(tailnetOn: TailnetSettings.isOn) != .system }
        hosts.filter { !forced($0) }.forEach { $0.reconnectIfNeeded() }
        guard suspended else { return }
        let proxied = hosts.filter(forced)
        let resumeGroup: ([Host]) -> Void = { group in
            let active = group.filter { $0.id == priorityHostID }
            let others = group.filter { $0.id != priorityHostID }
            let start = { (h: Host) in
                h.resume()
                ConnectionLog.note("\(h.config.name): resumed after a suspension")
            }
            if active.isEmpty || stagger == .zero {
                group.forEach(start)
            } else {
                active.forEach(start)
                if !others.isEmpty {
                    Task {
                        try? await Task.sleep(for: stagger)
                        others.forEach(start)
                    }
                }
            }
        }
        let sshHosts = proxied.filter { $0.config.ssh != nil }
        let tailcatHosts = proxied.filter { $0.config.tailcat != nil }
        let tailnetHosts = proxied.filter { $0.config.ssh == nil && $0.config.tailcat == nil }
        if sshResume != nil || tailcatResume != nil {
            if !sshHosts.isEmpty, let sshResume {
                await sshResume()
                resumeGroup(sshHosts)
            }
            if !tailcatHosts.isEmpty, let tailcatResume {
                let tailcatTask = Task {
                    await tailcatResume()
                    resumeGroup(tailcatHosts)
                }
                let tailnetTask = Task {
                    let kept = await resume()
                    if kept { resumeGroup(tailnetHosts) }
                    if sshResume == nil { resumeGroup(sshHosts) }
                }
                await tailcatTask.value
                await tailnetTask.value
                return
            }
        }
        let kept = await resume()
        var remaining = tailnetHosts.filter { _ in kept }
        if tailcatResume == nil { remaining.append(contentsOf: tailcatHosts) }
        if sshResume == nil { remaining.append(contentsOf: sshHosts) }
        // Preserve original host order for deterministic behavior when unsplit.
        let ids = Set(remaining.map(\.id))
        resumeGroup(proxied.filter { ids.contains($0.id) })
    }

    /// The phone changed network (NetworkPath). Unless in the background
    /// (inactive counts as the foreground), each host the system's way
    /// reaches connects anew, as its connection can look open while its
    /// path died; so does one waiting in its retry backoff, which dials
    /// now rather than after up to ten seconds. A host behind the engine
    /// is left to it: its connection rides the proxy's loopback, which a
    /// change of the phone's path cannot strand, and the engine hears the
    /// change itself (scheduleRetry retries one that comes too early).
    /// In the background, nothing: coming back to the foreground sees to
    /// it.
    func networkChanged(inBackground: Bool) {
        for h in Self.resumedOnNetworkChange(hosts, inBackground: inBackground) {
            h.resume()
            ConnectionLog.note("\(h.config.name): resumed after network change")
        }
    }

    /// The hosts a change of network resumes: out of the background, the
    /// real ones on the system's way — whose connection rides the path
    /// that changed, as a proxied one's does not — and those waiting to
    /// retry; in the background, none.
    static func resumedOnNetworkChange(_ hosts: [Host], inBackground: Bool, tailnetOn: Bool = TailnetSettings.isOn) -> [Host] {
        inBackground ? [] : hosts.filter {
            !$0.isDemo && ($0.isRetrying || ($0.control != nil && $0.config.reach(tailnetOn: tailnetOn) == .system))
        }
    }

    /// A pull to refresh in the host list (docs/IOS-016-pull-refresh.md):
    /// each real host that is not online connects anew at once — one
    /// waiting in its retry backoff dials now rather than after up to
    /// ten seconds, one refused dials again, one mid-dial starts over.
    func reconnectDown() {
        for h in Self.resumedOnRefresh(hosts) { h.resume() }
    }

    /// The hosts a pull to refresh resumes: the real ones not online.
    static func resumedOnRefresh(_ hosts: [Host]) -> [Host] {
        hosts.filter { !$0.isDemo && $0.status != .online }
    }

    /// Whether leaving the app asks iOS for a grace (BackgroundGrace): a
    /// real host has a control connection, or a terminal of one is open
    /// (terminal, its host). Demo Mode alone keeps nothing.
    static func needsGrace(_ hosts: [Host], terminal: UUID?) -> Bool {
        hosts.contains { !$0.isDemo && ($0.control != nil || $0.id == terminal) }
    }

    /// Whether the app, in the background since away, was likely
    /// suspended: more than 5 s ago.
    static func suspended(since away: Date?, now: Date = .now) -> Bool {
        away.map { now.timeIntervalSince($0) > 5 } ?? false
    }

    /// Reorders the real hosts, as Settings shows them: the demo host, not
    /// listed there, keeps its place.
    func move(from source: IndexSet, to destination: Int) {
        var real = hosts.filter { !$0.isDemo }
        real.move(fromOffsets: source, toOffset: destination)
        var next = real.makeIterator()
        hosts = hosts.map { $0.isDemo ? $0 : (next.next() ?? $0) }
        save()
        onLocalChange?(.reorder(realHostIDs))
    }

    /// Reorders the real hosts as the drag's order lists their ids, which
    /// the list's drop ends with (docs/IOS-022-host-drag.md): the demo host
    /// keeps its place, as in move(from:to:). An order whose real ids are
    /// not the store's — a host added or removed mid-drag — changes
    /// nothing.
    func move(toOrder order: [UUID]) {
        let real = hosts.filter { !$0.isDemo }
        let ids = order.filter { $0 != demo?.id }
        guard ids.count == real.count, Set(ids) == Set(real.map(\.id)) else { return }
        let byID = Dictionary(uniqueKeysWithValues: real.map { ($0.id, $0) })
        var next = ids.compactMap { byID[$0] }.makeIterator()
        hosts = hosts.map { $0.isDemo ? $0 : (next.next() ?? $0) }
        save()
        onLocalChange?(.reorder(realHostIDs))
    }

    /// Applies a host received from iCloud without echoing back to CloudHosts.
    func applyCloudUpsert(_ config: HostConfig) {
        guard config.demo != true else { return }
        if let h = host(config.id) {
            let moved = h.config.url != config.url
                || h.config.transport != config.transport
                || h.config.auth != config.auth
                || h.config.tailcat != config.tailcat
                || h.config.ssh != config.ssh
            h.config = config
            save()
            if moved { h.reconnect() }
        } else {
            let h = Host(config)
            if config.tailcat != nil, !approvedTailcatIDs.contains(config.id.uuidString.lowercased()) {
                h.needsTailcatApproval = true
            }
            wireApproval(h)
            hosts.append(h)
            save()
            h.connect()
        }
    }

    /// Removes a host deleted on another device without echoing back to CloudHosts.
    func applyCloudRemove(_ id: UUID) {
        guard let h = host(id), !h.isDemo else { return }
        h.stop()
        hosts.removeAll { $0.id == id }
        save()
    }

    /// Reorders real hosts from iCloud: known IDs follow the cloud order, and
    /// any local-only real hosts append at the end in their current order.
    func applyCloudOrder(_ cloudIDs: [UUID]) {
        let real = hosts.filter { !$0.isDemo }
        guard !real.isEmpty else { return }
        let byID = Dictionary(uniqueKeysWithValues: real.map { ($0.id, $0) })
        var ordered: [Host] = []
        var seen: Set<UUID> = []
        for id in cloudIDs {
            if let h = byID[id], seen.insert(id).inserted {
                ordered.append(h)
            }
        }
        for h in real where !seen.contains(h.id) {
            ordered.append(h)
        }
        guard ordered.map(\.id) != real.map(\.id) else { return }
        var next = ordered.makeIterator()
        hosts = hosts.map { $0.isDemo ? $0 : (next.next() ?? $0) }
        save()
    }

    private var realHostIDs: [UUID] {
        hosts.filter { !$0.isDemo }.map(\.id)
    }

    func host(_ id: UUID) -> Host? { hosts.first { $0.id == id } }

    func host(at url: URL) -> Host? { hosts.first { $0.config.url == url } }

    /// The host of a GoRex machine's tailcat address.
    func host(tailcat address: String) -> Host? { hosts.first { $0.config.tailcat?.address == address } }

    private func save() {
        let saved = hosts.filter { !$0.isDemo }.map(\.config)
        Host.tailcatHosts(saved)
        Host.sshHosts(saved)
        defaults.set(try? JSONEncoder().encode(saved), forKey: "hosts")
    }
}

extension String {
    /// The string as text to show, its symbols as text: a symbol that is
    /// text by default but may be an emoji, as the "✳" Claude Code puts
    /// in its title, gets U+FE0E unless it chose a presentation already;
    /// iOS would draw it as an emoji.
    nonisolated var asText: String {
        var out = String.UnicodeScalarView()
        let scalars = Array(unicodeScalars)
        for (i, c) in scalars.enumerated() {
            out.append(c)
            let next = i + 1 < scalars.count ? scalars[i + 1].value : 0
            if c.properties.isEmoji, !c.properties.isEmojiPresentation, c.value > 0x7F,
               next != 0xFE0E, next != 0xFE0F, next != 0x20E3 {
                out.append("\u{FE0E}")
            }
        }
        return String(out)
    }
}
