package com.creapolis.solennix.core.network.di

import android.content.Context
import android.content.SharedPreferences
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.get
import com.creapolis.solennix.core.network.post
import com.creapolis.solennix.core.network.put
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.KtorClient
import com.creapolis.solennix.core.network.NetworkMonitor
import com.creapolis.solennix.core.network.log.AndroidSolennixLogger
import com.creapolis.solennix.core.network.log.SolennixLogger
import com.creapolis.solennix.core.network.security.SecurePrefs
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object NetworkModule {

    @Provides
    @Singleton
    fun provideEncryptedSharedPreferences(
        @ApplicationContext context: Context
    ): SharedPreferences {
        // Same cached instance as :core:data SecurePrefsProvider (widget reads it too).
        return SecurePrefs.get(context, SecurePrefs.FILE_AUTH)
    }

    @Provides
    @Singleton
    fun provideAuthManager(
        encryptedPrefs: SharedPreferences,
        @ApplicationContext context: Context
    ): AuthManager = AuthManager(encryptedPrefs, context)

    @Provides
    @Singleton
    fun provideKtorClient(authManager: AuthManager): KtorClient =
        KtorClient(authManager)

    @Provides
    @Singleton
    fun provideApiService(
        client: KtorClient,
        @ApplicationContext context: Context
    ): ApiService = ApiService(client, context)

    @Provides
    @Singleton
    fun provideNetworkMonitor(
        @ApplicationContext context: Context
    ): NetworkMonitor = NetworkMonitor(context)

    @Provides
    @Singleton
    fun provideSolennixLogger(): SolennixLogger = AndroidSolennixLogger()
}
