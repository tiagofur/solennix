package com.creapolis.solennix.core.network

import java.util.Locale

/**
 * Language the app is showing, as the backend understands it. Spanish is the
 * app's default resource set, so any other language falls back to it.
 */
fun appLanguage(): String = if (Locale.getDefault().language == "en") "en" else "es"
