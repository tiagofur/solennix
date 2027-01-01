package com.creapolis.solennix.core.data.creation

import java.util.UUID

/** How long the server remembers a key (`IdempotencyKeyRetention` in the backend). */
internal const val KEY_LIFETIME_MS = 30L * 24 * 60 * 60 * 1000

/** A key names one creation. It is stored before the first send and repeated in all of them. */
internal fun newIdempotencyKey(): String = UUID.randomUUID().toString()
