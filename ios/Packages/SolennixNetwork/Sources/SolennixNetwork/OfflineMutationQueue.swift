import Foundation

struct QueuedMutation: Codable, Sendable {
    let id: String
    let endpoint: String
    let method: String
    let bodyBase64: String?
    let idempotencyKey: String
    let createdAt: Date
    /// Account that made the change. Nil only in entries saved by versions that did not record it.
    var ownerId: String?

    func belongs(to accountId: String?) -> Bool {
        ownerId == nil || ownerId == accountId
    }
}

actor OfflineMutationQueue {
    private let storageKey = "solennix.offlineMutationQueue"
    private let userDefaults: UserDefaults
    private let encoder = JSONEncoder()
    private let decoder = JSONDecoder()

    init(userDefaults: UserDefaults = .standard) {
        self.userDefaults = userDefaults
    }

    /// Enqueues a mutation. For PUT/PATCH/DELETE, coalesces by (method, endpoint)
    /// so a newer body replaces any older queued full-state write to the same path
    /// (prevents stale offline A clobbering a later online B after flush).
    /// Another account's write to the same path is a different change and stays.
    func enqueue(_ mutation: QueuedMutation) {
        var current = load()
        if Self.shouldCoalesce(method: mutation.method) {
            current.removeAll {
                $0.method == mutation.method && $0.endpoint == mutation.endpoint
                    && $0.belongs(to: mutation.ownerId)
            }
        }
        current.append(mutation)
        save(current)
    }

    /// Drops the account's queued mutations matching (method, endpoint).
    /// Call after a successful live PUT/PATCH/DELETE so a later flush cannot
    /// replay a stale offline body over fresher server state.
    func removeMatching(method: String, endpoint: String, ownerId: String?) {
        var current = load()
        let before = current.count
        current.removeAll { $0.method == method && $0.endpoint == endpoint && $0.belongs(to: ownerId) }
        if current.count != before {
            save(current)
        }
    }

    /// Removes a single mutation by stable id (flush success / permanent drop).
    /// No-ops when the id is already gone (e.g. concurrent `removeMatching`).
    /// Never rewrites the rest of the queue from a frozen snapshot.
    @discardableResult
    func remove(id: String) -> Bool {
        var current = load()
        let before = current.count
        current.removeAll { $0.id == id }
        guard current.count != before else { return false }
        save(current)
        return true
    }

    /// True when a mutation with this id is still pending.
    func contains(id: String) -> Bool {
        load().contains { $0.id == id }
    }

    /// Oldest change of the account, or nil when it has none. Re-read between flush steps.
    func peekFirst(ownerId: String) -> QueuedMutation? {
        load().first { $0.ownerId == ownerId }
    }

    /// Gives the changes saved without an account to this one, so no other account can send them.
    func claimUnowned(ownerId: String) {
        var current = load()
        guard current.contains(where: { $0.ownerId == nil }) else { return }
        for index in current.indices where current[index].ownerId == nil {
            current[index].ownerId = ownerId
        }
        save(current)
    }

    /// Discards everything the account has pending.
    func removeAll(ownerId: String) {
        save(load().filter { !$0.belongs(to: ownerId) })
    }

    func dequeueAll() -> [QueuedMutation] {
        let current = load()
        save([])
        return current
    }

    /// Returns all pending mutations without removing them from storage.
    func peekAll() -> [QueuedMutation] {
        load()
    }

    /// Full overwrite — avoid in flush paths after awaits (races concurrent
    /// enqueue / removeMatching). Prefer `remove(id:)` for incremental progress.
    func replace(with items: [QueuedMutation]) {
        save(items)
    }

    /// Idempotent full/partial replace and delete — safe to keep only latest body.
    /// POST creates are not coalesced (multiple creates to the same path are distinct).
    static func shouldCoalesce(method: String) -> Bool {
        method == "PUT" || method == "PATCH" || method == "DELETE"
    }

    private func load() -> [QueuedMutation] {
        guard let data = userDefaults.data(forKey: storageKey) else { return [] }
        return (try? decoder.decode([QueuedMutation].self, from: data)) ?? []
    }

    private func save(_ items: [QueuedMutation]) {
        guard let data = try? encoder.encode(items) else { return }
        userDefaults.set(data, forKey: storageKey)
    }
}
