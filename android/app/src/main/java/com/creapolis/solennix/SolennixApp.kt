package com.creapolis.solennix

import android.app.Application
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.ProcessLifecycleOwner
import coil3.ImageLoader
import coil3.ImageLoader.Builder
import coil3.SingletonImageLoader
import coil3.network.ktor3.KtorNetworkFetcherFactory
import coil3.request.crossfade
import com.revenuecat.purchases.Purchases
import com.revenuecat.purchases.PurchasesConfiguration
import com.creapolis.solennix.feature.inventory.InventoryStrings
import com.creapolis.solennix.feature.products.ProductStrings
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.data.LocalAccountDataCleaner
import com.creapolis.solennix.core.data.push.PushDeviceRegistrar
import com.creapolis.solennix.core.data.unsent.UnsentChangesUploader
import com.creapolis.solennix.core.data.widget.WidgetSyncTrigger
import com.creapolis.solennix.feature.settings.billing.RevenueCatIdentitySync
import dagger.hilt.android.HiltAndroidApp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltAndroidApp
class SolennixApp : Application(), SingletonImageLoader.Factory {

    @Inject
    lateinit var authManager: AuthManager

    @Inject
    lateinit var widgetSyncTrigger: WidgetSyncTrigger

    @Inject
    lateinit var revenueCatIdentitySync: RevenueCatIdentitySync

    @Inject
    lateinit var pushDeviceRegistrar: PushDeviceRegistrar

    @Inject
    lateinit var localAccountDataCleaner: LocalAccountDataCleaner

    @Inject
    lateinit var unsentChangesUploader: UnsentChangesUploader

    private val appScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    override fun onCreate() {
        super.onCreate()

        InventoryStrings.init(this)
        ProductStrings.init(this)

        authManager.localData = localAccountDataCleaner

        val revenueCatKey = BuildConfig.REVENUECAT_API_KEY.takeIf { it.isNotBlank() }
        if (revenueCatKey != null) {
            Purchases.configure(
                PurchasesConfiguration.Builder(this, revenueCatKey).build()
            )
        }
        // After configure(): keeps the RevenueCat app user id equal to the backend
        // user id on every sign-in/sign-out path (#1303). No-op without an API key.
        revenueCatIdentitySync.start(appScope)
        pushDeviceRegistrar.start(appScope)

        unsentChangesUploader.start(appScope)

        observeAuthForWidgetSync()
        observeProcessForeground()
    }

    /**
     * Refresh home-screen widgets whenever the process comes to the foreground, so KPIs /
     * upcoming events reflect Room state after the user returns from another app. Mirrors
     * iOS `.solennixSceneActivated` (scenePhase == .active). Auth-gated inside the trigger.
     * Also retries a push registration that failed earlier and sends the changes saved offline.
     */
    private fun observeProcessForeground() {
        ProcessLifecycleOwner.get().lifecycle.addObserver(object : DefaultLifecycleObserver {
            override fun onStart(owner: LifecycleOwner) {
                widgetSyncTrigger.refreshAll()
                pushDeviceRegistrar.onAppForegrounded()
                unsentChangesUploader.onAppForegrounded()
            }
        })
    }

    /**
     * Refresh widgets on transition into `Authenticated`, covering every login path
     * (email, Google, Apple, team-invite accept) plus cold-launch session restore with one
     * observer instead of instrumenting each `AuthViewModel` entry point. Mirrors iOS
     * `SolennixApp.onChange(of: authManager.authState)` → `reloadAllWidgets()`.
     */
    private fun observeAuthForWidgetSync() {
        appScope.launch {
            authManager.authState
                .map { it == AuthManager.AuthState.Authenticated }
                .distinctUntilChanged()
                .collect { authenticated ->
                    if (authenticated) widgetSyncTrigger.refreshAll()
                }
        }
    }

    override fun newImageLoader(context: android.content.Context): ImageLoader {
        return ImageLoader.Builder(context)
            .components {
                add(KtorNetworkFetcherFactory())
            }
            .crossfade(true)
            .build()
    }
}
